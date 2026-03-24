package main

import (
	"context"
	"log"
	"os"
	"urlshortener/internal/api"
	"urlshortener/internal/cache"
	"urlshortener/internal/consumer"
	"urlshortener/internal/db"

	"github.com/gin-gonic/gin"
	kafka "github.com/segmentio/kafka-go"
)

func main() {
	// ============================================================
	// 1. Connect to PostgreSQL
	// ============================================================
	// In production these come from environment variables, not hardcoded
	database, err := db.New(
		getEnv("DB_HOST", "localhost"),
		getEnv("DB_PORT", "5432"),
		getEnv("DB_USER", "postgres"),
		getEnv("DB_PASSWORD", "password"),
		getEnv("DB_NAME", "urlshortener"),
	)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}

	// ============================================================
	// 2. Connect to Redis
	// ============================================================
	redisCache, err := cache.New(
		getEnv("REDIS_HOST", "localhost"),
		getEnv("REDIS_PORT", "6379"),
		getEnv("REDIS_PASSWORD", ""),
	)
	if err != nil {
		log.Fatalf("Failed to connect to Redis: %v", err)
	}

	// ============================================================
	// 3. Cache warming — pre-load hot URLs into Redis
	//
	// This prevents the cold cache problem on startup.
	// We fetch the top 100 most-clicked URLs from DB and
	// load them into Redis before serving any traffic.
	// ============================================================
	log.Println("Warming Redis cache with hot URLs...")
	hotURLs, err := database.GetURLsByUserID(0) // simplified — in prod fetch top by click_count
	if err == nil && len(hotURLs) > 0 {
		redisCache.WarmCache(context.Background(), hotURLs)
	}

	// ============================================================
	// 4. Set up Kafka producer
	//
	// This writer publishes click events to the "url-clicked" topic.
	// The analytics consumer (a separate service) reads from this topic
	// and batch-writes click counts to the DB.
	//
	// Key design: Kafka is async — redirect happens immediately,
	// analytics processing happens in background.
	// ============================================================
	kafkaWriter := &kafka.Writer{
		Addr:                   kafka.TCP(getEnv("KAFKA_ADDR", "localhost:9092")),
		Topic:                  "url-clicked",
		Balancer:               &kafka.LeastBytes{},
		AllowAutoTopicCreation: true, // create topic if it doesn't exist
	}
	defer kafkaWriter.Close()

	// ============================================================
	// 4.5. Start Kafka consumer for click analytics
	//
	// This service reads click events from Kafka and updates the DB.
	// It runs in the background — doesn't block the API server.
	// ============================================================
	kafkaConsumer := consumer.New(
		getEnv("KAFKA_ADDR", "localhost:9092"),
		"url-clicked",
		database,
	)
	kafkaConsumer.Start(context.Background())
	defer kafkaConsumer.Close()

	// ============================================================
	// 5. Set up HTTP server with Gin
	// ============================================================
	r := gin.Default()

	// Add middleware
	r.Use(gin.Recovery()) // recover from panics
	r.Use(gin.Logger())   // log all requests

	// Register all API routes
	handler := api.New(database, redisCache, kafkaWriter,
		getEnv("BASE_URL", "http://localhost:8080"),
	)
	handler.RegisterRoutes(r)

	// Health check endpoint — used by load balancer to check if server is alive
	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok"})
	})

	// ============================================================
	// 6. Start the server
	// ============================================================
	port := getEnv("PORT", "8080")
	log.Printf("URL Shortener running on port %s", port)
	log.Printf("Try: POST http://localhost:%s/api/v1/urls", port)
	log.Printf("Try: GET  http://localhost:%s/{code}", port)

	if err := r.Run(":" + port); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}

// getEnv reads an environment variable with a fallback default
// Best practice: never hardcode credentials, always use env vars
func getEnv(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}
