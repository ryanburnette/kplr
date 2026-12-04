package bravesearch

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestSearchUsesFixedUpstreamAndHostKey(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != searchPath || r.URL.Query().Get("q") != "example" || r.URL.Query().Get("count") != "10" || r.Header.Get("X-Subscription-Token") != "host-key" || r.Header.Get("Authorization") != "" {
			t.Error("bridge did not construct the scoped upstream request")
		}
		_, _ = io.WriteString(w, `{"web":{"results":[]}}`)
	}))
	defer upstream.Close()
	target, err := url.Parse(upstream.URL + searchPath)
	if err != nil {
		t.Fatal(err)
	}
	var calls int
	handler := searchHandler("launch-token", *target, func(context.Context) (string, error) { calls++; return "host-key", nil })
	for _, step := range []struct {
		target, token string
		status        int
	}{
		{searchPath + "?q=example", "wrong", 401},
		{"/other?q=example", "launch-token", 404},
		{searchPath + "?q=example&count=100", "launch-token", 200},
	} {
		req := httptest.NewRequest(http.MethodGet, step.target, nil)
		req.Header.Set("Authorization", "Bearer "+step.token)
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if res.Code != step.status {
			t.Fatalf("status = %d, want %d", res.Code, step.status)
		}
	}
	if calls != 1 {
		t.Fatalf("host key loaded %d times, want 1", calls)
	}
}
