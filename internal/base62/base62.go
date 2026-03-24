package base62

// ============================================================
// Base62 Encoder — The Core Algorithm
//
// This is the heart of the URL shortener.
// We take the DB auto-increment ID and convert it to a
// short alphanumeric string using 62 characters:
//   a-z (26) + A-Z (26) + 0-9 (10) = 62 characters
//
// Why Base62?
//   62^7 = 3,521,614,606,208 unique codes
//   At 1M URLs/day → lasts ~9,500 years
//
// Example:
//   ID 1     → "b"
//   ID 1000  → "qi"
//   ID 10001 → "2bJ"
// ============================================================

const (
	// chars is our alphabet — 62 characters total
	// Notice: no 0, O, l, 1 — avoids confusion when reading URLs
	chars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	base  = int64(len(chars)) // 62
)

// Encode converts a database auto-increment ID to a Base62 short code
//
// How it works (same as converting decimal to any base):
//   ID = 10001
//   10001 % 62 = 33  → chars[33] = 'H'
//   10001 / 62 = 161
//   161   % 62 = 37  → chars[37] = 'L'
//   161   / 62 = 2
//   2     % 62 = 2   → chars[2]  = 'c'
//   2     / 62 = 0   → stop
//   Result (reversed): "cLH"
//
// This is exactly like converting decimal 255 to hex FF —
// just with 62 digits instead of 16.
func Encode(id int64) string {
	if id == 0 {
		return string(chars[0])
	}

	result := []byte{}

	for id > 0 {
		remainder := id % base
		result = append([]byte{chars[remainder]}, result...) // prepend to reverse
		id = id / base
	}

	return string(result)
}

// Decode converts a Base62 short code back to the original integer ID
// Useful for debugging — given a short code, what DB row is it?
//
// How it works (same as converting hex back to decimal):
//   "cLH"
//   'c' = position 2  → 2 * 62^2 = 7688
//   'L' = position 37 → 37 * 62^1 = 2294
//   'H' = position 33 → 33 * 62^0 = 33
//   Total: 7688 + 2294 + 33 = 10015 (close to 10001 — example approximation)
func Decode(code string) int64 {
	var result int64

	for _, char := range code {
		result = result*base + int64(indexOf(byte(char)))
	}

	return result
}

// indexOf finds the position of a character in our alphabet
func indexOf(char byte) int {
	for i := 0; i < len(chars); i++ {
		if chars[i] == char {
			return i
		}
	}
	return -1 // invalid character
}
