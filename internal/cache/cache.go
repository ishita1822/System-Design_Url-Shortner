package cache

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"
	"urlshortener/internal/models"

	"github.com/redis/go-redis/v9"
)

// Cache wraps the Redis client
// All cache operations go through this struct
type Cache struct {
	client *redis.Client
}

// TTL constants — different data types expire at different rates
// This is a key design decision — match TTL to how often data changes
const (
	urlTTL     = 24 * time.Hour // URLs rarely change — cache for 24 hours
	userTTL    = 15 * time.Minute
	defaultTTL = 10 * time.Minute
)

// New creates a Redis connection
// Call once at startup
func New(host, port, password string) (*Cache, error) {
	client := redis.NewClient(&redis.Options{
		Addr:     fmt.Sprintf("%s:%s", host, port),
		Password: password,
		DB:       0,

		// Connection pool — similar to DB pool settings
		PoolSize:    10,
		DialTimeout: 5 * time.Second,
		ReadTimeout: 3 * time.Second,
	})

	// Test connection
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := client.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("failed to connect to redis: %w", err)
	}

	log.Println("Connected to Redis successfully")
	return &Cache{client: client}, nil
}

// ============================================================
// URL Cache Operations
// ============================================================

// urlKey generates a consistent Redis key for a short code
// Pattern: "url:{short_code}" e.g. "url:x7k2pqr"
// Using a prefix avoids key collisions with other data types
func urlKey(shortCode string) string {
	return fmt.Sprintf("url:%s", shortCode)
}

// SetURL stores a URL in Redis with a 24-hour TTL
//
// Called in two places:
//  1. After creating a new URL (cache warming on write)
//  2. After a cache miss — so next request is a cache hit
//
// We serialize the URL struct to JSON for storage
func (c *Cache) SetURL(ctx context.Context, url *models.URL) error {
	data, err := json.Marshal(url)
	if err != nil {
		return err
	}

	return c.client.Set(ctx, urlKey(url.ShortCode), data, urlTTL).Err()
}

// GetURL retrieves a URL from Redis
//
// Returns:
//   - *models.URL, nil → cache hit, use this URL
//   - nil, nil         → cache miss, go to database
//   - nil, err         → Redis error, fail gracefully
//
// Notice the nil, nil pattern — cache miss is NOT an error.
// This is the cache-aside pattern we discussed.
func (c *Cache) GetURL(ctx context.Context, shortCode string) (*models.URL, error) {
	data, err := c.client.Get(ctx, urlKey(shortCode)).Bytes()

	if err == redis.Nil {
		// Cache miss — this is normal, not an error
		return nil, nil
	}
	if err != nil {
		// Real Redis error — log it but don't crash
		// We can still fall back to DB
		return nil, fmt.Errorf("redis get error: %w", err)
	}

	// Cache hit — deserialize and return
	var url models.URL
	if err := json.Unmarshal(data, &url); err != nil {
		return nil, err
	}

	return &url, nil
}

// DeleteURL removes a URL from cache
// Called when a URL is deleted by the user
func (c *Cache) DeleteURL(ctx context.Context, shortCode string) error {
	return c.client.Del(ctx, urlKey(shortCode)).Err()
}

// ============================================================
// Cache Warming
// ============================================================

// WarmCache pre-loads a list of URLs into Redis
//
// This is called at startup or after a Redis restart.
// We fetch the top N most-clicked URLs from DB and load them
// into Redis so the first requests are cache hits, not misses.
//
// This prevents the "cold cache stampede" problem — where
// Redis restarts and suddenly 10,000 requests all hit the DB
// simultaneously.
func (c *Cache) WarmCache(ctx context.Context, urls []*models.URL) error {
	log.Printf("Warming cache with %d URLs...", len(urls))

	for _, url := range urls {
		if err := c.SetURL(ctx, url); err != nil {
			log.Printf("Failed to warm cache for %s: %v", url.ShortCode, err)
			// Continue warming other URLs even if one fails
		}
	}

	log.Println("Cache warming complete")
	return nil
}

// ============================================================
// Rate Limiting
// ============================================================

// CheckRateLimit implements a sliding window rate limiter using Redis
//
// How it works:
//   - Each user gets a counter key that increments on each request
//   - Key expires after the window duration
//   - If counter > limit → rate limited, return false
//
// This is the simple fixed window approach.
// For production, use a sorted set for true sliding window.
//
// Key: "ratelimit:{userID}" expires every minute
func (c *Cache) CheckRateLimit(ctx context.Context, userID string, limit int64) (bool, error) {
	key := fmt.Sprintf("ratelimit:%s", userID)

	// Increment counter atomically
	count, err := c.client.Incr(ctx, key).Result()
	if err != nil {
		return true, err // fail open — allow request if Redis is down
	}

	// Set expiry only on first request (when count == 1)
	if count == 1 {
		c.client.Expire(ctx, key, time.Minute)
	}

	// Return whether request is allowed
	return count <= limit, nil
}
