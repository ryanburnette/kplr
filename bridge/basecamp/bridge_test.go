package basecampbridge

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRejectsRequestsBeforeLoadingHostLogin(t *testing.T) {
	handler := proxyHandler("launch-capability", func(context.Context) (string, error) {
		t.Fatal("rejected request reached the credential provider")
		return "", nil
	})
	for _, tc := range []struct {
		method, target, authorization string
		status                        int
	}{
		{"GET", "/42/projects.json", "", http.StatusUnauthorized},
		{"GET", "/42/projects.json", "Bearer wrong", http.StatusUnauthorized},
		{"GET", "https://example.org/42/projects.json", "Bearer bc_at_launch-capability", http.StatusForbidden},
		{"POST", "/oauth/token", "Bearer bc_at_launch-capability", http.StatusForbidden},
		{"POST", "/42/%2e%2e/oauth/token", "Bearer bc_at_launch-capability", http.StatusForbidden},
		{"POST", "/42/../oauth/token", "Bearer bc_at_launch-capability", http.StatusForbidden},
		{"TRACE", "/42/projects.json", "Bearer bc_at_launch-capability", http.StatusMethodNotAllowed},
	} {
		request := httptest.NewRequest(tc.method, tc.target, nil)
		request.Header.Set("Authorization", tc.authorization)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != tc.status {
			t.Errorf("%s %s: got status %d, want %d", tc.method, tc.target, response.Code, tc.status)
		}
	}
}
