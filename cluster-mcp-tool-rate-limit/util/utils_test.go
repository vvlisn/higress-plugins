package util

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPathWithoutQuery(t *testing.T) {
	tests := []struct {
		name     string
		path     string
		expected string
	}{
		{
			name:     "path with query",
			path:     "/mcp-server?tenant=a&foo=bar",
			expected: "/mcp-server",
		},
		{
			name:     "path without query",
			path:     "/mcp-server",
			expected: "/mcp-server",
		},
		{
			name:     "empty path",
			path:     "",
			expected: "",
		},
		{
			name:     "query only",
			path:     "?foo=bar",
			expected: "",
		},
		{
			name:     "multiple query params",
			path:     "/api/v1/users?id=123&name=test&active=true",
			expected: "/api/v1/users",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := PathWithoutQuery(tt.path)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestIsJSONArray(t *testing.T) {
	tests := []struct {
		name     string
		body     []byte
		expected bool
	}{
		{
			name:     "valid json array",
			body:     []byte(`[{"key": "value"}]`),
			expected: true,
		},
		{
			name:     "valid json array with spaces",
			body:     []byte(`   [{"key": "value"}]`),
			expected: true,
		},
		{
			name:     "json object",
			body:     []byte(`{"key": "value"}`),
			expected: false,
		},
		{
			name:     "empty body",
			body:     []byte{},
			expected: false,
		},
		{
			name:     "whitespace only",
			body:     []byte(`   `),
			expected: false,
		},
		{
			name:     "json number",
			body:     []byte(`123`),
			expected: false,
		},
		{
			name:     "json string",
			body:     []byte(`"string"`),
			expected: false,
		},
		{
			name:     "nested array in object",
			body:     []byte(`{"items": [{"key": "value"}]}`),
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := IsJSONArray(tt.body)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestReconvertHeaders(t *testing.T) {
	tests := []struct {
		name     string
		headers  map[string][]string
		expected [][2]string
	}{
		{
			name: "single header single value",
			headers: map[string][]string{
				"Content-Type": {"application/json"},
			},
			expected: [][2]string{
				{"Content-Type", "application/json"},
			},
		},
		{
			name: "single header multiple values",
			headers: map[string][]string{
				"Accept": {"application/json", "text/html"},
			},
			expected: [][2]string{
				{"Accept", "application/json"},
				{"Accept", "text/html"},
			},
		},
		{
			name: "multiple headers",
			headers: map[string][]string{
				"Content-Type": {"application/json"},
				"Accept":       {"*/*"},
			},
			expected: [][2]string{
				{"Accept", "*/*"},
				{"Content-Type", "application/json"},
			},
		},
		{
			name:     "empty headers",
			headers:  map[string][]string{},
			expected: nil,
		},
		{
			name: "nil headers",
			headers: map[string][]string{
				"X-Empty": nil,
			},
			expected: nil,
		},
		{
			name: "rate limit headers",
			headers: map[string][]string{
				"X-RateLimit-Reset":     {"60"},
				"X-RateLimit-Limit":     {"100"},
				"X-RateLimit-Remaining": {"99"},
			},
			expected: [][2]string{
				{"X-RateLimit-Limit", "100"},
				{"X-RateLimit-Remaining", "99"},
				{"X-RateLimit-Reset", "60"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ReconvertHeaders(tt.headers)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// Benchmark tests

func BenchmarkPathWithoutQuery(b *testing.B) {
	paths := []string{
		"/mcp-server?tenant=a&foo=bar",
		"/api/v1/users?id=123&name=test&active=true",
		"/mcp-server",
		"?foo=bar",
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, path := range paths {
			PathWithoutQuery(path)
		}
	}
}

func BenchmarkIsJSONArray(b *testing.B) {
	bodies := [][]byte{
		[]byte(`[{"key": "value"}]`),
		[]byte(`{"key": "value"}`),
		[]byte(`[{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"get_weather","arguments":{"location":"Hangzhou"}}}]`),
		[]byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"get_weather"}}`),
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, body := range bodies {
			IsJSONArray(body)
		}
	}
}

func BenchmarkReconvertHeaders(b *testing.B) {
	headers := map[string][]string{
		"Content-Type":          {"application/json"},
		"Accept":                {"application/json", "text/html"},
		"X-RateLimit-Limit":     {"100"},
		"X-RateLimit-Remaining": {"99"},
		"X-RateLimit-Reset":     {"60"},
		"Authorization":         {"Bearer token123"},
		"X-Request-ID":          {"uuid-123"},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ReconvertHeaders(headers)
	}
}
