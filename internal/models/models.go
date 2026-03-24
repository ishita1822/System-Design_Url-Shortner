package models

import "time"

// URL represents a shortened URL in our system
type URL struct {
	ID         int64      `json:"id"`
	ShortCode  string     `json:"short_code"`
	LongURL    string     `json:"long_url"`
	UserID     int64      `json:"user_id"`
	ClickCount int64      `json:"click_count"`
	ExpiresAt  *time.Time `json:"expires_at"`
	CreatedAt  time.Time  `json:"created_at"`
}

// User represents a user account
type User struct {
	ID        int64     `json:"id"`
	Email     string    `json:"email"`
	Password  string    `json:"-"` // never return password to client
	CreatedAt time.Time `json:"created_at"`
}

// CreateURLRequest is the request body for POST /api/v1/urls
type CreateURLRequest struct {
	LongURL string `json:"long_url" binding:"required"`
}

// CreateURLResponse is the response for POST /api/v1/urls
type CreateURLResponse struct {
	ShortCode string `json:"short_code"`
	ShortURL  string `json:"short_url"`
	LongURL   string `json:"long_url"`
}

// ClickEvent is published to Kafka when a URL is clicked
type ClickEvent struct {
	URLID      int64     `json:"url_id"`
	ClickedAt  time.Time `json:"clicked_at"`
	DeviceType string    `json:"device_type"`
}
