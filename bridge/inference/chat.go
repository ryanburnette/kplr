package inference

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/ryanburnette/kplr/bridge/httpbridge"
)

// ChatRoute forwards one model on an OpenAI-compatible chat completions API.
type ChatRoute struct {
	Endpoint string `json:"endpoint"`
	Model    string `json:"model"`
	Secret   string `json:"secret"`
}

var secretName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)

func (c ChatRoute) endpoint() (*url.URL, error) {
	u, err := url.Parse(c.Endpoint)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawPath != "" ||
		!strings.HasSuffix(u.Path, "/chat/completions") {
		return nil, errors.New("chat inference requires a fixed HTTPS chat completions endpoint")
	}
	if strings.TrimSpace(c.Model) == "" || !secretName.MatchString(c.Secret) {
		return nil, errors.New("chat inference requires a model and a host secret name")
	}
	return u, nil
}

func (c ChatRoute) Validate() error {
	_, err := c.endpoint()
	return err
}

func (c ChatRoute) Serve(capability string) error {
	upstream, err := c.endpoint()
	if err != nil {
		return err
	}
	if len(capability) != 64 {
		return errors.New("chat inference requires a launch capability")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("locate host secret helper: %w", err)
	}
	helper := filepath.Join(home, "bin", "secret")
	load := func(ctx context.Context) (string, error) {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		output, err := exec.CommandContext(ctx, helper, c.Secret).Output()
		token := strings.TrimSpace(string(output))
		if err != nil || token == "" || strings.ContainsAny(token, " \t\r\n") {
			return "", errors.New("host inference secret unavailable")
		}
		return token, nil
	}
	return httpbridge.Serve(newChatHandler(c.Model, capability, upstream, load))
}

func newChatHandler(model, capability string, upstream *url.URL, load func(context.Context) (string, error)) http.Handler {
	proxy := &httputil.ReverseProxy{
		Rewrite: func(p *httputil.ProxyRequest) {
			p.Out.URL = upstream
			p.Out.Host = upstream.Host
		},
		ModifyResponse: func(response *http.Response) error {
			response.Header.Del("Set-Cookie")
			response.Header.Del("Location")
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			http.Error(w, "cannot reach chat inference upstream", http.StatusBadGateway)
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+capability)) != 1 {
			http.Error(w, "invalid sandbox inference capability", http.StatusUnauthorized)
			return
		}
		if r.Method != http.MethodPost || r.URL.EscapedPath() != "/v1/chat/completions" ||
			r.URL.RawQuery != "" || r.URL.IsAbs() || r.Header.Get("Upgrade") != "" {
			http.NotFound(w, r)
			return
		}
		defer r.Body.Close()
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequestBytes))
		var request map[string]json.RawMessage
		if err != nil || json.Unmarshal(body, &request) != nil {
			http.Error(w, "invalid chat inference request", http.StatusBadRequest)
			return
		}
		var selected string
		if json.Unmarshal(request["model"], &selected) != nil || selected != model {
			http.Error(w, "model is outside the inference bridge allowlist", http.StatusForbidden)
			return
		}
		request["model"], _ = json.Marshal(model)
		body, err = json.Marshal(request)
		if err != nil {
			http.Error(w, "invalid chat inference request", http.StatusBadRequest)
			return
		}
		token, err := load(r.Context())
		if err != nil {
			http.Error(w, "host inference secret unavailable", http.StatusServiceUnavailable)
			return
		}
		out := r.Clone(r.Context())
		out.Body = io.NopCloser(bytes.NewReader(body))
		out.ContentLength = int64(len(body))
		out.Header = make(http.Header)
		out.Header.Set("Content-Type", "application/json")
		out.Header.Set("Authorization", "Bearer "+token)
		proxy.ServeHTTP(w, out)
	})
}
