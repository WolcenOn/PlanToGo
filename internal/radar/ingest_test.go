package radar

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestConditionalFeedRequest(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") == "\"v1\"" {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", "\"v1\"")
		_, _ = w.Write([]byte(`<rss><channel><item><title>Teatro</title><link>https://example.org/teatro</link></item></channel></rss>`))
	}))
	defer server.Close()
	source := Source{FeedURL: server.URL}
	first, err := fetchFeed(context.Background(), server.Client(), source)
	if err != nil || len(first.items) != 1 || first.etag != "\"v1\"" {
		t.Fatalf("first response: %+v, %v", first, err)
	}
	source.ETag = first.etag
	second, err := fetchFeed(context.Background(), server.Client(), source)
	if err != nil || !second.unchanged {
		t.Fatalf("conditional response: %+v, %v", second, err)
	}
}
