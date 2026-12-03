package brave

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/ryanburnette/kplr/bridge/httpbridge"
)

const searchPath = "/res/v1/web/search"

func ServeFromEnvironment() error {
	capability := os.Getenv("KPLR_BRAVE_TOKEN")
	if len(capability) != 64 {
		return errors.New("Brave Search requires a launch capability")
	}
	name := os.Getenv("KPLR_BRAVE_SECRET")
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("locate Brave secret helper: %w", err)
	}
	helper := filepath.Join(home, "bin", "secret")
	load := func(ctx context.Context) (string, error) {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		output, err := exec.CommandContext(ctx, helper, name).Output()
		key := strings.TrimSpace(string(output))
		if err != nil || key == "" || strings.ContainsAny(key, " \t\r\n") {
			return "", errors.New("host Brave API key unavailable")
		}
		return key, nil
	}
	upstream := url.URL{Scheme: "https", Host: "api.search.brave.com", Path: searchPath}
	return httpbridge.Serve(searchHandler(capability, upstream, load))
}

func searchHandler(capability string, upstream url.URL, load func(context.Context) (string, error)) http.Handler {
	client := &http.Client{
		Timeout:       20 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+capability)) != 1 {
			http.Error(w, "invalid Brave Search capability", http.StatusUnauthorized)
			return
		}
		if r.Method != http.MethodGet || r.URL.EscapedPath() != searchPath || r.URL.IsAbs() || r.Header.Get("Upgrade") != "" {
			http.NotFound(w, r)
			return
		}
		query := strings.TrimSpace(r.URL.Query().Get("q"))
		if query == "" || len(query) > 1024 {
			http.Error(w, "invalid Brave Search query", http.StatusBadRequest)
			return
		}
		key, err := load(r.Context())
		if err != nil {
			http.Error(w, "host Brave API key unavailable", http.StatusServiceUnavailable)
			return
		}
		requestURL := upstream
		requestURL.RawQuery = url.Values{"q": {query}, "count": {"10"}, "text_decorations": {"false"}}.Encode()
		request, err := http.NewRequestWithContext(r.Context(), http.MethodGet, requestURL.String(), nil)
		if err != nil {
			http.Error(w, "cannot create Brave Search request", http.StatusBadGateway)
			return
		}
		request.Header.Set("Accept", "application/json")
		request.Header.Set("X-Subscription-Token", key)
		response, err := client.Do(request)
		if err != nil {
			http.Error(w, "cannot reach Brave Search", http.StatusBadGateway)
			return
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			http.Error(w, fmt.Sprintf("Brave Search upstream returned HTTP %d", response.StatusCode), http.StatusBadGateway)
			return
		}
		const limit = 2 << 20
		data, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
		if err != nil || len(data) > limit {
			http.Error(w, "cannot read Brave Search response", http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(data)
	})
}
