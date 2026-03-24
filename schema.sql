-- ============================================================
-- URL Shortener — Database Schema
-- Run this file once to set up your PostgreSQL database
-- ============================================================

-- Users table
-- Stores registered users who create short URLs
CREATE TABLE IF NOT EXISTS users (
    id         BIGSERIAL    PRIMARY KEY,
    email      VARCHAR(255) NOT NULL UNIQUE,
    password   VARCHAR(255) NOT NULL,          -- bcrypt hashed
    created_at TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

-- Index on email — we look up users by email on login
-- This is a frequent query so we always index it
CREATE INDEX IF NOT EXISTS idx_users_email ON users(email);


-- URLs table
-- Core table — stores every short URL ever created
CREATE TABLE IF NOT EXISTS urls (
    id          BIGSERIAL    PRIMARY KEY,       -- auto-increment, used for Base62 encoding
    short_code  VARCHAR(10)  NOT NULL UNIQUE,   -- the 7-char code e.g. "x7k2pqr"
    long_url    TEXT         NOT NULL,          -- the original full URL
    user_id     BIGINT       REFERENCES users(id) ON DELETE CASCADE,
    click_count BIGINT       NOT NULL DEFAULT 0,
    expires_at  TIMESTAMPTZ,                    -- NULL means never expires
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

-- Index on short_code — this is our most frequent query
-- Every single redirect does: WHERE short_code = ?
-- Without this index: full table scan on every click (disaster at 1M rows)
CREATE INDEX IF NOT EXISTS idx_urls_short_code ON urls(short_code);

-- Index on user_id — for GET /users/:id/urls
-- "Show me all URLs created by this user"
CREATE INDEX IF NOT EXISTS idx_urls_user_id ON urls(user_id);


-- Click events table
-- Stores raw click data for analytics
-- We write here via Kafka consumer — never on the hot redirect path
CREATE TABLE IF NOT EXISTS click_events (
    id         BIGSERIAL   PRIMARY KEY,
    url_id     BIGINT      NOT NULL REFERENCES urls(id),
    clicked_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    country    VARCHAR(10),                     -- derived from IP, optional
    device_type VARCHAR(20)                     -- device type: mobile, tablet, desktop
);

-- Index on url_id — for analytics queries: "how many clicks for URL X?"
CREATE INDEX IF NOT EXISTS idx_clicks_url_id ON click_events(url_id);
-- Index on clicked_at — for time-range analytics queries
CREATE INDEX IF NOT EXISTS idx_clicks_time ON click_events(clicked_at);
