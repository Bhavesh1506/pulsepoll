package config

import (
	"testing"
)

func TestIsOriginAllowed_NormalizesTrailingSlashesAndMultiOrigin(t *testing.T) {
	cfg := &Config{
		AllowedOrigins: parseOrigins("https://app.vercel.app/, http://localhost:5173/ , https://preview.example.com"),
	}

	cases := []struct {
		origin string
		want   bool
	}{
		{"https://app.vercel.app", true},
		{"https://app.vercel.app/", true},
		{"HTTPS://APP.VERCEL.APP/", true},
		{"http://localhost:5173", true},
		{"http://localhost:5173/", true},
		{"https://preview.example.com", true},
		{"https://evil.example.com", false},
		{"", false},
	}

	for _, tc := range cases {
		if got := cfg.IsOriginAllowed(tc.origin); got != tc.want {
			t.Fatalf("IsOriginAllowed(%q) = %v, want %v", tc.origin, got, tc.want)
		}
	}
}

func TestLoad_MongoURIFallback(t *testing.T) {
	t.Setenv("MONGODB_URI", "")
	t.Setenv("MONGO_URI", "mongodb+srv://fallback-cluster.example.net")
	t.Setenv("GIN_MODE", "debug")
	t.Setenv("JWT_SECRET", "test-secret")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}
	if cfg.MongoURI != "mongodb+srv://fallback-cluster.example.net" {
		t.Fatalf("MongoURI = %q, want fallback MONGO_URI", cfg.MongoURI)
	}
}
