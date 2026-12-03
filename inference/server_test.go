package inference

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestInferenceProxy(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/codex/responses" || r.Header.Get("Authorization") != "Bearer upstream-test-token" {
			t.Error("request did not use the fixed upstream route and host credential")
		}
		if r.Header.Get("ChatGPT-Account-ID") != "test-account" || r.Header.Get("Cookie") != "" {
			t.Error("the account was not set from the host or a client cookie was forwarded")
		}
		var body struct {
			Store  bool
			Stream bool
			Input  string
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Store || !body.Stream || body.Input != "hello" {
			t.Errorf("unexpected forwarded request: %+v, %v", body, err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Set-Cookie", "upstream-cookie=test")
		fmt.Fprintln(w, "event: response.completed")
	}))
	defer upstream.Close()

	target, err := url.Parse(upstream.URL + "/codex/responses")
	if err != nil {
		t.Fatal(err)
	}
	handler := newHandler("test-model", "launch-capability", target, func() (credentials, error) {
		return credentials{AccessToken: "upstream-test-token", AccountID: "test-account"}, nil
	})
	request := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"test-model","store":true,"input":"hello"}`))
	request.Header.Set("Authorization", "Bearer launch-capability")
	request.Header.Set("Cookie", "sandbox-cookie=test")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "response.completed") || response.Header().Get("Set-Cookie") != "" {
		t.Fatalf("unexpected streamed response: %d %s", response.Code, response.Body.String())
	}
}

func TestInferenceRejectsOutOfScopeRequests(t *testing.T) {
	handler := newHandler("test-model", "launch-capability", nil, func() (credentials, error) {
		t.Error("rejected request attempted to load host credentials")
		return credentials{}, nil
	})
	for _, test := range []struct {
		path       string
		capability string
		body       string
		want       int
	}{
		{"/v1/responses", "bad", `{"model":"test-model"}`, http.StatusUnauthorized},
		{"/v1/models", "launch-capability", `{}`, http.StatusNotFound},
		{"/v1/responses", "launch-capability", `{"model":"other"}`, http.StatusForbidden},
	} {
		request := httptest.NewRequest(http.MethodPost, test.path, strings.NewReader(test.body))
		request.Header.Set("Authorization", "Bearer "+test.capability)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != test.want {
			t.Errorf("%s returned %d, want %d", test.path, response.Code, test.want)
		}
	}
}
