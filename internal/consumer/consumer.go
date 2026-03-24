package consumer

import (
	"context"
	"encoding/json"
	"log"

	"github.com/segmentio/kafka-go"

	"urlshortener/internal/db"
	"urlshortener/internal/models"
)

// Consumer reads click events from Kafka and updates the database
type Consumer struct {
	reader *kafka.Reader
	db     *db.DB
}

// New creates a new Kafka consumer
func New(brokerAddr, topic string, database *db.DB) *Consumer {
	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers:        []string{brokerAddr},
		Topic:          topic,
		GroupID:        "url-shortener-analytics", // consumer group for tracking offset
		StartOffset:    kafka.FirstOffset,         // start from beginning to process all messages
		CommitInterval: 1,                         // commit offset after each message
		MaxBytes:       10e6,                      // 10MB
	})

	return &Consumer{
		reader: reader,
		db:     database,
	}
}

// Start begins consuming click events from Kafka
// This runs in a background goroutine and blocks until context is cancelled
func (c *Consumer) Start(ctx context.Context) {
	go func() {
		for {
			// Read next message from Kafka
			message, err := c.reader.ReadMessage(ctx)
			if err != nil {
				if err == context.Canceled {
					log.Println("Consumer stopped")
					return
				}
				log.Printf("Error reading message from Kafka: %v", err)
				continue
			}

			// Parse the click event
			var event models.ClickEvent
			if err := json.Unmarshal(message.Value, &event); err != nil {
				log.Printf("Failed to parse click event: %v", err)
				continue
			}

			// Update database with the click
			if err := c.db.IncrementClickCount(event.URLID); err != nil {
				log.Printf("ERROR: Failed to increment click count for URL %d: %v", event.URLID, err)
				continue
			}

			// Also record detailed click event for analytics
			if err := c.db.RecordClickEvent(event.URLID, event.ClickedAt, event.DeviceType); err != nil {
				log.Printf("ERROR: Failed to record click event for URL %d: %v", event.URLID, err)
				continue
			}

			log.Printf("✓ Successfully processed click for URL ID %d (incremented count + recorded event)", event.URLID)
		}
	}()
}

// Close closes the Kafka reader
func (c *Consumer) Close() error {
	return c.reader.Close()
}
