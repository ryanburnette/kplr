package inference

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestChatRouteHTTPRequiresOptIn(t *testing.T) {
	route := ChatRoute{
		Endpoint: "http://example.test:8000/v1/chat/completions",
		Model:    "model",
		Secret:   "model-key",
	}
	if err := route.Validate(); err == nil {
		t.Fatal("HTTP endpoint accepted without opt-in")
	}
	route.AllowHTTP = true
	if err := route.Validate(); err != nil {
		t.Fatal(err)
	}
	route.Endpoint += "?redirect=elsewhere"
	if err := route.Validate(); err == nil {
		t.Fatal("opt-in accepted an endpoint with a query")
	}
}

func TestChatRouteForwardsOnlyConfiguredModel(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/custom/chat/completions" || r.Header.Get("Authorization") != "Bearer host-only" {
			t.Error("request did not use the configured endpoint and host authentication")
		}
		var body struct {
			Model  string `json:"model"`
			Stream bool   `json:"stream"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Model != "vendor/model:variant" || !body.Stream {
			t.Errorf("unexpected request body: %+v, %v", body, err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Set-Cookie", "session=host-only")
		w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer upstream.Close()
	endpoint, err := url.Parse(upstream.URL + "/custom/chat/completions")
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	handler := newChatHandler("vendor/model:variant", "launch-only", endpoint, func(context.Context) (string, error) {
		calls++
		return "host-only", nil
	})
	for _, tc := range []struct {
		path, token, body string
		status            int
	}{
		{"/v1/chat/completions", "wrong", `{"model":"vendor/model:variant"}`, http.StatusUnauthorized},
		{"/v1/models", "launch-only", `{"model":"vendor/model:variant"}`, http.StatusNotFound},
		{"/v1/chat/completions", "launch-only", `{"model":"other"}`, http.StatusForbidden},
		{"/v1/chat/completions", "launch-only", `{"model":"other","model":"vendor/model:variant","stream":true}`, http.StatusOK},
	} {
		request := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
		request.Header.Set("Authorization", "Bearer "+tc.token)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != tc.status {
			t.Errorf("%s: got status %d, want %d", tc.path, response.Code, tc.status)
		}
		if tc.status == http.StatusOK && (response.Body.String() != "data: [DONE]\n\n" || response.Header().Get("Set-Cookie") != "") {
			t.Error("expected streamed output without upstream cookies")
		}
	}
	if calls != 1 {
		t.Fatalf("expected one host credential lookup, got %d", calls)
	}
}
