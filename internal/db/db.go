package db

import (
	"database/sql"
	"fmt"
	"log"
	"time"
	"urlshortener/internal/models"

	_ "github.com/lib/pq" // PostgreSQL driver
)

// DB wraps sql.DB and holds all our database operations
// We pass this around instead of using a global variable
type DB struct {
	conn *sql.DB
}

// New connects to PostgreSQL and returns a DB instance
// Call this once at startup in main.go
func New(host, port, user, password, dbname string) (*DB, error) {
	dsn := fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=disable",
		host, port, user, password, dbname,
	)

	conn, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to open db: %w", err)
	}

	// Test the connection
	if err := conn.Ping(); err != nil {
		return nil, fmt.Errorf("failed to ping db: %w", err)
	}

	// Connection pool settings
	// This is important for production — don't leave at defaults
	conn.SetMaxOpenConns(25) // max 25 concurrent DB connections
	conn.SetMaxIdleConns(10) // keep 10 connections warm
	conn.SetConnMaxLifetime(5 * time.Minute)

	log.Println("Connected to PostgreSQL successfully")
	return &DB{conn: conn}, nil
}

// ============================================================
// URL Operations
// ============================================================

// CreateURL inserts a new URL record and returns the auto-increment ID
//
// Notice: we insert WITHOUT the short_code first to get the ID,
// then we'll encode that ID to Base62 and update the row.
// This is the Base62 pattern — DB gives us the unique ID.
func (d *DB) CreateURL(longURL string, userID int64) (int64, error) {
	var id int64

	query := `
		INSERT INTO urls (long_url, user_id, short_code)
		VALUES ($1, $2, $3)
		RETURNING id
	`

	// We insert a temporary placeholder for short_code
	// The API handler will update it with the real Base62 code
	err := d.conn.QueryRow(query, longURL, userID, "tmp").Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("failed to create url: %w", err)
	}

	return id, nil
}

// UpdateShortCode sets the Base62 short code after we've computed it
// Called immediately after CreateURL in the API handler
func (d *DB) UpdateShortCode(id int64, shortCode string) error {
	query := `UPDATE urls SET short_code = $1 WHERE id = $2`
	_, err := d.conn.Exec(query, shortCode, id)
	return err
}

// GetByShortCode looks up a URL by its short code
//
// This is called on EVERY redirect — our most frequent query.
// The index on short_code makes this O(log n) instead of O(n).
// We check cache first (in the API handler) before calling this.
func (d *DB) GetByShortCode(shortCode string) (*models.URL, error) {
	query := `
		SELECT id, short_code, long_url, user_id, click_count, expires_at, created_at
		FROM urls
		WHERE short_code = $1
	`

	url := &models.URL{}
	err := d.conn.QueryRow(query, shortCode).Scan(
		&url.ID,
		&url.ShortCode,
		&url.LongURL,
		&url.UserID,
		&url.ClickCount,
		&url.ExpiresAt,
		&url.CreatedAt,
	)

	if err == sql.ErrNoRows {
		return nil, nil // not found — return nil, not an error
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get url: %w", err)
	}

	return url, nil
}

// GetURLsByUserID returns all URLs created by a specific user
// Used by GET /api/v1/users/:id/urls
func (d *DB) GetURLsByUserID(userID int64) ([]*models.URL, error) {
	query := `
		SELECT id, short_code, long_url, user_id, click_count, expires_at, created_at
		FROM urls
		WHERE user_id = $1
		ORDER BY created_at DESC
		LIMIT 100
	`

	rows, err := d.conn.Query(query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var urls []*models.URL
	for rows.Next() {
		url := &models.URL{}
		err := rows.Scan(
			&url.ID, &url.ShortCode, &url.LongURL,
			&url.UserID, &url.ClickCount, &url.ExpiresAt, &url.CreatedAt,
		)
		if err != nil {
			return nil, err
		}
		urls = append(urls, url)
	}

	return urls, nil
}

// IncrementClickCount bumps the click counter for a URL
// Called by the Kafka consumer — NOT on the hot redirect path
// This is why we can afford to do a DB write here
func (d *DB) IncrementClickCount(urlID int64) error {
	query := `UPDATE urls SET click_count = click_count + 1 WHERE id = $1`
	result, err := d.conn.Exec(query, urlID)
	if err != nil {
		return fmt.Errorf("update failed: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("couldn't get rows affected: %w", err)
	}

	if rowsAffected == 0 {
		return fmt.Errorf("no rows updated for URL ID %d — URL might not exist", urlID)
	}

	return nil
}

// RecordClickEvent stores detailed click data in the click_events table
// Called by the Kafka consumer for analytics and historical tracking
func (d *DB) RecordClickEvent(urlID int64, clickedAt time.Time, deviceType string) error {
	query := `
		INSERT INTO click_events (url_id, clicked_at, device_type)
		VALUES ($1, $2, $3)
	`
	_, err := d.conn.Exec(query, urlID, clickedAt, deviceType)
	if err != nil {
		return fmt.Errorf("failed to record click event: %w", err)
	}
	log.Printf("✓ Recorded click event for URL ID %d (device: %s)", urlID, deviceType)
	return nil
}

// GetClickEvents returns recent click events for a URL
// Formatted for human-readable output
type ClickEventRecord struct {
	ID         int64
	URLId      int64
	ClickedAt  string // formatted as human-readable time
	DeviceType string
}

func (d *DB) GetClickEvents(urlID int64, limit int) ([]ClickEventRecord, error) {
	query := `
		SELECT id, url_id, clicked_at, device_type
		FROM click_events
		WHERE url_id = $1
		ORDER BY clicked_at DESC
		LIMIT $2
	`

	rows, err := d.conn.Query(query, urlID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var events []ClickEventRecord
	for rows.Next() {
		var e ClickEventRecord
		var clickedAt time.Time
		err := rows.Scan(&e.ID, &e.URLId, &clickedAt, &e.DeviceType)
		if err != nil {
			return nil, err
		}
		// Format timestamp as human-readable
		e.ClickedAt = clickedAt.Format("02 Jan 2006 at 3:04 PM IST")
		events = append(events, e)
	}

	return events, nil
}

// DeleteURL removes a URL — only the owner can do this (checked in handler)
func (d *DB) DeleteURL(shortCode string, userID int64) error {
	query := `DELETE FROM urls WHERE short_code = $1 AND user_id = $2`
	_, err := d.conn.Exec(query, shortCode, userID)
	return err
}

// ============================================================
// User Operations
// ============================================================

// CreateUser inserts a new user (password should be bcrypt hashed before calling)
func (d *DB) CreateUser(email, hashedPassword string) (int64, error) {
	var id int64
	query := `INSERT INTO users (email, password) VALUES ($1, $2) RETURNING id`
	err := d.conn.QueryRow(query, email, hashedPassword).Scan(&id)
	return id, err
}

// GetUserByEmail looks up a user by email — used during login
func (d *DB) GetUserByEmail(email string) (*models.User, error) {
	query := `SELECT id, email, password, created_at FROM users WHERE email = $1`
	user := &models.User{}
	err := d.conn.QueryRow(query, email).Scan(
		&user.ID, &user.Email, &user.Password, &user.CreatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return user, err
}
