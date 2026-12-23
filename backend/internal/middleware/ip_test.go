package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestExtractClientIP(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name       string
		headers    map[string]string
		remoteAddr string
		want       string
	}{
		{
			name:       "prefers CF-Connecting-IP",
			headers:    map[string]string{"CF-Connecting-IP": "203.0.113.5", "X-Forwarded-For": "198.51.100.1, 10.0.0.1"},
			remoteAddr: "127.0.0.1:12345",
			want:       "203.0.113.5",
		},
		{
			name:       "uses leftmost valid IP from X-Forwarded-For",
			headers:    map[string]string{"X-Forwarded-For": "198.51.100.42, 10.0.0.2"},
			remoteAddr: "127.0.0.1:12345",
			want:       "198.51.100.42",
		},
		{
			name:       "uses X-Real-IP when XFF missing",
			headers:    map[string]string{"X-Real-IP": "192.0.2.99"},
			remoteAddr: "127.0.0.1:12345",
			want:       "192.0.2.99",
		},
		{
			name:       "falls back to RemoteAddr",
			headers:    map[string]string{},
			remoteAddr: "198.51.100.77:54321",
			want:       "198.51.100.77",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = tc.remoteAddr
			for k, v := range tc.headers {
				req.Header.Set(k, v)
			}
			c.Request = req

			got := ExtractClientIP(c)
			if got != tc.want {
				t.Fatalf("ExtractClientIP() = %q, want %q", got, tc.want)
			}
		})
	}
}
