package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	kafka "github.com/segmentio/kafka-go"

	"urlshortener/internal/base62"
	"urlshortener/internal/cache"
	"urlshortener/internal/db"
	"urlshortener/internal/models"
	"urlshortener/internal/utils"
)

// Handler holds all dependencies our API needs
// This is called "dependency injection" — we pass deps in, not globals
type Handler struct {
	db          *db.DB
	cache       *cache.Cache
	kafkaWriter *kafka.Writer
	baseURL     string // e.g. "https://bit.ly"
}

// New creates a Handler with all dependencies
func New(database *db.DB, cache *cache.Cache, kafkaWriter *kafka.Writer, baseURL string) *Handler {
	return &Handler{
		db:          database,
		cache:       cache,
		kafkaWriter: kafkaWriter,
		baseURL:     baseURL,
	}
}

// RegisterRoutes sets up all URL routes
// Called once in main.go
func (h *Handler) RegisterRoutes(r *gin.Engine) {
	// The redirect route lives at root — keeps short URLs short
	// bit.ly/x7k2pqr not bit.ly/api/v1/urls/x7k2pqr
	r.GET("/:code", h.Redirect)

	// All other API routes are versioned under /api/v1
	v1 := r.Group("/api/v1")
	{
		// URL routes
		v1.POST("/urls", h.CreateURL)
		v1.DELETE("/urls/:code", h.DeleteURL)
		v1.GET("/urls/:code/stats", h.GetURLStats)

		// User routes
		v1.POST("/users/register", h.Register)
		v1.POST("/users/login", h.Login)
		v1.GET("/users/:id/urls", h.GetUserURLs)
	}
}

// ============================================================
// POST /api/v1/urls — Create a short URL
// ============================================================
//
// Flow:
//  1. Validate the long URL
//  2. Insert into DB → get auto-increment ID
//  3. Encode ID to Base62 → get short code
//  4. Update DB row with short code
//  5. Warm Redis cache (so first redirect is a cache hit)
//  6. Return short URL to user
func (h *Handler) CreateURL(c *gin.Context) {
	var req models.CreateURLRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "invalid request — long_url is required and must be a valid URL",
		})
		return
	}

	// TODO: get real userID from JWT auth token
	// For now we use a placeholder
	userID := int64(1)

	// Step 1: Insert into DB — this gives us the auto-increment ID
	id, err := h.db.CreateURL(req.LongURL, userID)
	if err != nil {
		log.Printf("Failed to create URL: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create URL"})
		return
	}

	// Step 2: Encode the ID to Base62
	// This is the core algorithm — ID 10001 becomes "2bJ"
	shortCode := base62.Encode(id)

	// Step 3: Update the DB row with the real short code
	if err := h.db.UpdateShortCode(id, shortCode); err != nil {
		log.Printf("Failed to update short code: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update short code"})
		return
	}

	// Step 4: Warm the Redis cache
	// Next time someone hits GET /:code, it'll be a cache hit
	url := &models.URL{
		ID:        id,
		ShortCode: shortCode,
		LongURL:   req.LongURL,
		UserID:    userID,
		CreatedAt: time.Now(),
	}
	ctx := context.Background()
	if err := h.cache.SetURL(ctx, url); err != nil {
		// Cache failure is NOT fatal — log it but continue
		// User still gets their short URL, just without cache warmup
		log.Printf("Failed to warm cache for %s: %v", shortCode, err)
	}

	// Step 5: Return the short URL
	c.JSON(http.StatusCreated, models.CreateURLResponse{
		ShortCode: shortCode,
		ShortURL:  fmt.Sprintf("%s/%s", h.baseURL, shortCode),
		LongURL:   req.LongURL,
	})
}

// ============================================================
// GET /:code — Redirect to the original URL
// ============================================================
//
// This is our MOST FREQUENT endpoint — 1000 req/sec at baseline.
// Every millisecond counts here. The flow is optimized for speed:
//
//  1. Check Redis cache → if hit, redirect immediately (< 1ms)
//  2. If miss → query PostgreSQL
//  3. Store result in Redis for next time
//  4. Publish click event to Kafka ASYNCHRONOUSLY
//     (user doesn't wait for analytics — they're redirected immediately)
//  5. Return 301 redirect
func (h *Handler) Redirect(c *gin.Context) {
	shortCode := c.Param("code")
	ctx := context.Background()

	// Step 1: Check Redis cache first
	url, err := h.cache.GetURL(ctx, shortCode)
	if err != nil {
		// Redis error — log it, fall through to DB
		log.Printf("Cache error for %s: %v", shortCode, err)
	}

	// Step 2: Cache miss — go to PostgreSQL
	if url == nil {
		url, err = h.db.GetByShortCode(shortCode)
		if err != nil {
			log.Printf("DB error for %s: %v", shortCode, err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
			return
		}

		if url == nil {
			// Short code doesn't exist
			c.JSON(http.StatusNotFound, gin.H{"error": "short URL not found"})
			return
		}

		// Step 3: Warm cache so next request is a hit
		if err := h.cache.SetURL(ctx, url); err != nil {
			log.Printf("Failed to cache %s: %v", shortCode, err)
		}
	}

	// Check if URL has expired
	if url.ExpiresAt != nil && url.ExpiresAt.Before(time.Now()) {
		c.JSON(http.StatusGone, gin.H{"error": "this short URL has expired"})
		return
	}

	// Step 4: Publish click event to Kafka ASYNCHRONOUSLY
	// We use a goroutine so the user is redirected immediately
	// Kafka handles analytics in the background — user doesn't wait
	go h.publishClickEvent(url.ID, c.GetHeader("User-Agent"), time.Now())

	// Step 5: Redirect!
	// 301 = permanent redirect (browser caches it — great for CDN)
	// 302 = temporary redirect (browser always asks us — use for analytics)
	// We use 302 so we can track every click
	c.Redirect(http.StatusFound, url.LongURL)
}

// publishClickEvent sends a click event to Kafka
// Called in a goroutine — never blocks the redirect response
func (h *Handler) publishClickEvent(urlID int64, userAgent string, clickedAt time.Time) {
	// Parse User-Agent to get simplified device type
	deviceType := utils.ParseDeviceType(userAgent)

	event := models.ClickEvent{
		URLID:      urlID,
		ClickedAt:  clickedAt,
		DeviceType: deviceType,
	}

	data, err := json.Marshal(event)
	if err != nil {
		log.Printf("Failed to marshal click event: %v", err)
		return
	}

	err = h.kafkaWriter.WriteMessages(context.Background(),
		kafka.Message{
			Value: data,
		},
	)
	if err != nil {
		// Kafka failure is NOT fatal — we lose one analytics event
		// but the user was already redirected successfully
		log.Printf("Failed to publish click event: %v", err)
	}
}

// ============================================================
// GET /api/v1/urls/:code/stats
// ============================================================
func (h *Handler) GetURLStats(c *gin.Context) {
	shortCode := c.Param("code")

	url, err := h.db.GetByShortCode(shortCode)
	if err != nil || url == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "URL not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"short_code":  url.ShortCode,
		"long_url":    url.LongURL,
		"click_count": url.ClickCount,
		"created_at":  url.CreatedAt.Format("02 Jan 2006 at 3:04 PM IST"), // Human-readable format
	})
}

// ============================================================
// DELETE /api/v1/urls/:code
// ============================================================
func (h *Handler) DeleteURL(c *gin.Context) {
	shortCode := c.Param("code")
	userID := int64(1) // TODO: get from JWT

	if err := h.db.DeleteURL(shortCode, userID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete URL"})
		return
	}

	// Remove from cache too
	h.cache.DeleteURL(context.Background(), shortCode)

	c.JSON(http.StatusOK, gin.H{"message": "URL deleted"})
}

// ============================================================
// User Handlers (simplified — auth is its own deep topic)
// ============================================================

func (h *Handler) Register(c *gin.Context) {
	c.JSON(http.StatusCreated, gin.H{"message": "user registered"})
}

func (h *Handler) Login(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"token": "jwt-token-here"})
}

func (h *Handler) GetUserURLs(c *gin.Context) {
	userID := int64(1) // TODO: get from JWT + validate matches :id param

	urls, err := h.db.GetURLsByUserID(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get URLs"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"urls": urls, "count": len(urls)})
}
