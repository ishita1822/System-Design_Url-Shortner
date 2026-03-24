# URL Shortener — Built from System Design Interview

A production-ready URL shortener built while learning system design.
Every design decision here maps to a concept from the interview.

## Architecture decisions and why

| Decision | Why |
|---|---|
| PostgreSQL | ACID transactions, strong consistency for URL records |
| Base62 encoding of auto-increment ID | Zero collision guarantee, no DB lookup needed |
| Redis cache (24h TTL) | 100:1 read:write ratio — protect DB from redirect load |
| Cache-aside pattern | Simple, works well for read-heavy systems |
| Kafka for click events | Async analytics — never slow down the redirect |
| Read replicas (in prod) | Scale reads independently from writes |

## Folder structure

```
urlshortener/
├── main.go                  ← entry point, wires everything together
├── internal/
│   ├── api/
│   │   └── handlers.go      ← HTTP handlers for all endpoints
│   ├── base62/
│   │   └── base62.go        ← the core short code generation algorithm
│   ├── cache/
│   │   └── cache.go         ← Redis operations + cache warming
│   ├── consumer/
│   │   └── consumer.go      ← Kafka consumer for processing click events
│   ├── db/
│   │   └── db.go            ← all PostgreSQL operations
│   ├── models/
│   │   └── models.go        ← data structures shared across packages
│   └── utils/
│       └── useragent.go     ← User-Agent parsing (device type detection)
├── config/
│   └── schema.sql           ← database schema with indexes
├── docker-compose.yml       ← spin up PostgreSQL, Redis, Kafka, Zookeeper locally
└── go.mod                   ← Go dependencies
```

## How to run locally

### Step 1 — Start the infrastructure
```bash
docker-compose up -d
# This starts PostgreSQL, Redis, and Kafka
# Schema is applied automatically via schema.sql
```

### Step 2 — Install Go dependencies
```bash
go mod tidy
```

### Step 3 — Run the server
```bash
go run cmd/server/main.go
```

Server starts on http://localhost:8080

## API endpoints

### Create a short URL
```bash
curl -X POST http://localhost:8080/api/v1/urls \
  -H "Content-Type: application/json" \
  -d '{"long_url": "https://www.google.com/search?q=system+design"}'

# Response:
# {
#   "short_code": "b",
#   "short_url": "http://localhost:8080/b",
#   "long_url": "https://www.google.com/search?q=system+design"
# }
```

### Redirect (the most important endpoint)
```bash
curl -L http://localhost:8080/b
# Redirects to https://www.google.com/search?q=system+design
```

### Get URL stats
```bash
curl http://localhost:8080/api/v1/urls/b/stats
# Returns click count, created_at, etc.
```

## Click Event Analytics

When a user clicks a short link, the flow is:

1. **User requests redirect** (`GET /:code`)
2. **Check cache** → miss → query DB → redirect user (< 5ms)
3. **Publish click event async** → Kafka (non-blocking)
   - Extract simplied device type from User-Agent (mobile/tablet/desktop)
   - Send to Kafka: `{url_id, clicked_at, device_type}`
4. **Kafka consumer** reads events and updates database
   - Increment `click_count` in urls table
   - Record detailed event in `click_events` table with device type

**Example click event in database:**
```
id   url_id  clicked_at                device_type
1    2       24 Mar 2026 at 5:07 PM   desktop
2    2       24 Mar 2026 at 5:08 PM   mobile
3    2       24 Mar 2026 at 5:09 PM   tablet
```

User-Agent strings are parsed at submission time (not stored):
- `Mozilla/5.0 (Windows NT 10.0; Win64; x64)...` → `desktop`
- `Mozilla/5.0 (iPhone; CPU iPhone OS...)` → `mobile`
- `Mozilla/5.0 (iPad; CPU OS...)` → `tablet`

## The Base62 algorithm in action

```
DB auto-increment ID → Base62 code
1                    → "b"
2                    → "c"
62                   → "B"  (wraps to second character)
1000                 → "qi"
10001                → "2bJ"
1000000              → "4c92"
```

At 1M URLs/day, 62^7 = 3.5 trillion codes → lasts ~9,500 years.

## What happens on a redirect (the hot path)

```
GET /x7k2pqr
  → Check Redis: "url:x7k2pqr"
    → Cache HIT  → 301 redirect (< 1ms total)
    → Cache MISS → Query PostgreSQL
                 → Store in Redis (TTL 24h)
                 → 301 redirect (~5ms total)
  → Goroutine publishes click event to Kafka (async, user doesn't wait)
```

## Environment variables

| Variable | Default | Description |
|---|---|---|
| DB_HOST | localhost | PostgreSQL host |
| DB_PORT | 5432 | PostgreSQL port |
| DB_USER | postgres | DB username |
| DB_PASSWORD | password | DB password |
| DB_NAME | urlshortener | Database name |
| REDIS_HOST | localhost | Redis host |
| REDIS_PORT | 6379 | Redis port |
| KAFKA_ADDR | localhost:9092 | Kafka broker address |
| BASE_URL | http://localhost:8080 | Base URL for short links |
| PORT | 8080 | Server port |

## Dependencies

- **Gin** (`github.com/gin-gonic/gin`) — HTTP framework
- **PostgreSQL driver** (`github.com/lib/pq`) — Database
- **Redis client** (`github.com/redis/go-redis/v9`) — Caching
- **Kafka client** (`github.com/segmentio/kafka-go`) — Event streaming

## Key design patterns used

| Pattern | Purpose | Example |
|---|---|---|
| Cache-aside | Reduce database load | Check Redis before DB on redirect |
| Async publishing | Avoid blocking on I/O | Kafka click events in goroutine |
| Dependency injection | Testability and modularity | Pass DB/cache/Kafka to Handler |
| Consumer group | Fault tolerance | Kafka consumer tracks offset per group |
| FirstOffset replay | Historical processing | Process all Kafka messages from start |

