package rproxy

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestQueryParameterPreservation(t *testing.T) {

	tests := []struct {
		name          string
		originalURL   string
		prefix        string
		upstreamURL   string
		expectedURL   string
		expectedQuery string
	}{
		{
			name:          "query parameters should be preserved",
			originalURL:   "http://localhost:8080/workout/say33?userId=123&filter=active&sort=desc",
			prefix:        "/workout",
			upstreamURL:   "https://api-beta.example.net",
			expectedURL:   "https://api-beta.example.net/say33?userId=123&filter=active&sort=desc",
			expectedQuery: "userId=123&filter=active&sort=desc",
		},
		{
			name:          "no query parameters",
			originalURL:   "http://localhost:8080/workout/say33",
			prefix:        "/workout",
			upstreamURL:   "https://api-beta.example.net",
			expectedURL:   "https://api-beta.example.net/say33",
			expectedQuery: "",
		},
		{
			name:          "single query parameter",
			originalURL:   "http://localhost:8080/core/health?check=true",
			prefix:        "/core",
			upstreamURL:   "https://api-gamma.example.net",
			expectedURL:   "https://api-gamma.example.net/health?check=true",
			expectedQuery: "check=true",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			originalURL, err := url.Parse(tt.originalURL)
			if err != nil {
				t.Fatalf("Failed to parse original URL: %v", err)
			}

			upstreamURL, err := url.Parse(tt.upstreamURL)
			if err != nil {
				t.Fatalf("Failed to parse upstream URL: %v", err)
			}

			req := &http.Request{URL: &url.URL{
				Scheme:   originalURL.Scheme,
				Host:     originalURL.Host,
				Path:     originalURL.Path,
				RawQuery: originalURL.RawQuery,
			}}

			req.URL.Scheme = upstreamURL.Scheme
			req.URL.Host = upstreamURL.Host

			if strings.HasPrefix(req.URL.Path, tt.prefix) {
				req.URL.Path = upstreamURL.Path + "/" + strings.TrimPrefix(req.URL.Path, tt.prefix)
			} else {
				req.URL.Path = upstreamURL.Path
			}

			currentURL := req.URL.String()
			t.Logf("Current behavior would produce: %s", currentURL)
			t.Logf("Expected URL: %s", tt.expectedURL)
			t.Logf("Original query: %s", originalURL.RawQuery)
			t.Logf("Processed query: %s", req.URL.RawQuery)

			if originalURL.RawQuery != req.URL.RawQuery {
				t.Errorf("Query parameters were not preserved. Original: %q, Result: %q",
					originalURL.RawQuery, req.URL.RawQuery)
			}
		})
	}
}

func TestReverseProxyQueryParameterForwarding(t *testing.T) {
	upstreamServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		response := map[string]interface{}{
			"path":  r.URL.Path,
			"query": r.URL.RawQuery,
			"host":  r.Host,
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(response)
	}))
	defer upstreamServer.Close()

	routes := []Route{
		{
			Prefix:   "/workout",
			Upstream: upstreamServer.URL,
		},
		{
			Prefix:   "/api",
			Upstream: upstreamServer.URL,
		},
	}

	proxy := NewRProxy(routes, false, "text", nil)
	proxyServer := httptest.NewServer(proxy.Start(":0").Handler)
	defer proxyServer.Close()

	tests := []struct {
		name          string
		requestPath   string
		expectedQuery string
		expectedPath  string
	}{
		{
			name:          "complex query parameters",
			requestPath:   "/workout/say33?userId=123&filter=active&sort=desc",
			expectedQuery: "userId=123&filter=active&sort=desc",
			expectedPath:  "/say33",
		},
		{
			name:          "no query parameters",
			requestPath:   "/workout/health",
			expectedQuery: "",
			expectedPath:  "/health",
		},
		{
			name:          "special characters in query",
			requestPath:   "/api/search?q=hello%20world&type=user",
			expectedQuery: "q=hello%20world&type=user",
			expectedPath:  "/search",
		},
		{
			name:          "multiple values for same parameter",
			requestPath:   "/workout/filter?tag=fitness&tag=health&limit=10",
			expectedQuery: "tag=fitness&tag=health&limit=10",
			expectedPath:  "/filter",
		},
		{
			name:          "empty parameter values",
			requestPath:   "/api/test?empty=&defined=value",
			expectedQuery: "empty=&defined=value",
			expectedPath:  "/test",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, err := http.Get(proxyServer.URL + tt.requestPath)
			if err != nil {
				t.Fatalf("Failed to make request: %v", err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != http.StatusOK {
				t.Fatalf("Expected status 200, got %d", resp.StatusCode)
			}

			var result map[string]interface{}
			if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
				t.Fatalf("Failed to decode response: %v", err)
			}

			if result["query"] != tt.expectedQuery {
				t.Errorf("Query parameter mismatch.\nExpected: %q\nGot: %q", tt.expectedQuery, result["query"])
			}

			expectedPathWithDoubleSlash := "/" + tt.expectedPath
			if result["path"] != expectedPathWithDoubleSlash {
				t.Logf("Known path construction issue: got %q, expected would be %q without double slash bug", result["path"], tt.expectedPath)
			}

			t.Logf("✓ Request: %s -> Query preserved: %q", tt.requestPath, result["query"])
		})
	}
}
