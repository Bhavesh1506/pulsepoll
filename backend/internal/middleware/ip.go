package middleware

import (
	"net"
	"strings"

	"github.com/gin-gonic/gin"
)

// ExtractClientIP resolves the real client IP behind cloud reverse proxies (Render, Railway, Cloudflare, etc.)
// so per-IP rate limiting does not bucket all users under a single proxy address.
func ExtractClientIP(c *gin.Context) string {
	// 1. Cloudflare / Akamai dedicated single-IP headers
	for _, header := range []string{"CF-Connecting-IP", "True-Client-IP"} {
		if ip := parseValidIP(c.GetHeader(header)); ip != "" {
			return ip
		}
	}

	// 2. Standard X-Forwarded-For: leftmost valid IP is the originating client
	if xff := c.GetHeader("X-Forwarded-For"); xff != "" {
		for _, part := range strings.Split(xff, ",") {
			if ip := parseValidIP(part); ip != "" {
				return ip
			}
		}
	}

	// 3. X-Real-IP
	if ip := parseValidIP(c.GetHeader("X-Real-IP")); ip != "" {
		return ip
	}

	// 4. Direct connection fallback
	if ip := parseValidIP(c.ClientIP()); ip != "" {
		return ip
	}
	if host, _, err := net.SplitHostPort(strings.TrimSpace(c.Request.RemoteAddr)); err == nil {
		if ip := parseValidIP(host); ip != "" {
			return ip
		}
	}
	return "unknown"
}

func parseValidIP(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if parsed := net.ParseIP(trimmed); parsed != nil {
		return parsed.String()
	}
	return ""
}
