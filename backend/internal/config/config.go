package config

import (
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Config holds all runtime configuration loaded from environment variables.
type Config struct {
	Port               string
	GinMode            string
	AllowedOrigins     []string
	MongoURI           string
	MongoDB            string
	RedisURL           string
	JWTSecret          string
	JWTExpiry          time.Duration
	VoteRateLimitMin   int
	AuthRateLimitMin   int
}

// Load reads environment variables (loading .env if present) and validates required settings.
func Load() (*Config, error) {
	_ = godotenv.Load()

	port := getEnv("PORT", "8080")
	ginMode := getEnv("GIN_MODE", "debug")
	frontendURL := getEnv("FRONTEND_URL", "http://localhost:5173")
	mongoURI := getEnv("MONGODB_URI", getEnv("MONGO_URI", "mongodb://localhost:27017"))
	mongoDB := getEnv("MONGODB_DB", "pulsepoll")
	redisURL := getEnv("REDIS_URL", "redis://localhost:6379")
	jwtSecret := os.Getenv("JWT_SECRET")

	if jwtSecret == "" {
		if ginMode == "release" {
			return nil, fmt.Errorf("JWT_SECRET must be set in release mode")
		}
		jwtSecret = "dev-only-insecure-secret-change-in-production"
		log.Println("[WARN] JWT_SECRET not set; using insecure development default")
	}

	jwtHours := getEnvInt("JWT_EXPIRY_HOURS", 72)
	voteRateLimit := getEnvInt("VOTE_RATE_LIMIT_PER_MIN", 15)
	authRateLimit := getEnvInt("AUTH_RATE_LIMIT_PER_MIN", 20)

	origins := parseOrigins(frontendURL)
	if len(origins) == 0 {
		origins = []string{"http://localhost:5173"}
	}

	return &Config{
		Port:             port,
		GinMode:          ginMode,
		AllowedOrigins:   origins,
		MongoURI:         mongoURI,
		MongoDB:          mongoDB,
		RedisURL:         redisURL,
		JWTSecret:        jwtSecret,
		JWTExpiry:        time.Duration(jwtHours) * time.Hour,
		VoteRateLimitMin: voteRateLimit,
		AuthRateLimitMin: authRateLimit,
	}, nil
}

// IsOriginAllowed checks whether the given Origin header matches one of the configured AllowedOrigins.
func (c *Config) IsOriginAllowed(origin string) bool {
	if origin == "" {
		return false
	}
	normalized := strings.TrimRight(strings.TrimSpace(origin), "/")
	for _, allowed := range c.AllowedOrigins {
		if strings.EqualFold(normalized, allowed) {
			return true
		}
	}
	return false
}

func parseOrigins(raw string) []string {
	parts := strings.Split(raw, ",")
	origins := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimRight(strings.TrimSpace(part), "/")
		if trimmed != "" {
			origins = append(origins, trimmed)
		}
	}
	return origins
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return fallback
	}
	return n
}
