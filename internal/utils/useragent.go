package utils

import (
	"strings"
)

// ParseDeviceType extracts device type from User-Agent string
// Returns: "mobile", "tablet", or "desktop"
func ParseDeviceType(userAgent string) string {
	ua := strings.ToLower(userAgent)

	// Check for mobile devices
	if strings.Contains(ua, "mobile") || strings.Contains(ua, "android") {
		return "mobile"
	}

	// Check for tablets
	if strings.Contains(ua, "tablet") || strings.Contains(ua, "ipad") {
		return "tablet"
	}

	// Default to desktop
	return "desktop"
}

// ParseBrowser extracts browser name from User-Agent
// Returns: "chrome", "firefox", "safari", "edge", etc.
func ParseBrowser(userAgent string) string {
	ua := strings.ToLower(userAgent)

	if strings.Contains(ua, "edge") {
		return "edge"
	}
	if strings.Contains(ua, "firefox") {
		return "firefox"
	}
	if strings.Contains(ua, "chrome") {
		return "chrome"
	}
	if strings.Contains(ua, "safari") {
		return "safari"
	}
	if strings.Contains(ua, "opera") {
		return "opera"
	}

	return "unknown"
}

// ParseOS extracts operating system from User-Agent
// Returns: "windows", "mac", "linux", "android", "ios", etc.
func ParseOS(userAgent string) string {
	ua := strings.ToLower(userAgent)

	if strings.Contains(ua, "windows") {
		return "windows"
	}
	if strings.Contains(ua, "mac") {
		return "mac"
	}
	if strings.Contains(ua, "linux") && !strings.Contains(ua, "android") {
		return "linux"
	}
	if strings.Contains(ua, "android") {
		return "android"
	}
	if strings.Contains(ua, "iphone") || strings.Contains(ua, "ipad") {
		return "ios"
	}

	return "unknown"
}
