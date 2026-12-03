package inference

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

const maxRequestBytes = 32 << 20

type credentials struct {
	AccessToken string `json:"access_token"`
	AccountID   string `json:"account_id"`
	IDToken     string `json:"id_token"`
}

func readCredentials(path string) (credentials, error) {
	var auth struct {
		Mode   string      `json:"auth_mode"`
		Tokens credentials `json:"tokens"`
	}
	file, err := os.Open(path)
	if err != nil {
		return credentials{}, fmt.Errorf("open host Codex credentials: %w", err)
	}
	defer file.Close()
	if err := json.NewDecoder(io.LimitReader(file, 1<<20)).Decode(&auth); err != nil {
		return credentials{}, errors.New("cannot read host Codex credentials")
	}
	if auth.Mode != "chatgpt" || auth.Tokens.AccessToken == "" || auth.Tokens.AccountID == "" {
		return credentials{}, errors.New("sign into Codex with ChatGPT on the Mac first")
	}
	var claims struct {
		Auth struct {
			Plan string `json:"chatgpt_plan_type"`
		} `json:"https://api.openai.com/auth"`
	}
	parts := strings.Split(auth.Tokens.IDToken, ".")
	if len(parts) != 3 {
		return credentials{}, errors.New("cannot determine the host Codex account type")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || json.Unmarshal(payload, &claims) != nil {
		return credentials{}, errors.New("cannot determine the host Codex account type")
	}
	switch claims.Auth.Plan {
	case "free", "go", "plus", "pro", "prolite", "pro_lite":
		return auth.Tokens, nil
	default:
		return credentials{}, errors.New("the inference bridge supports personal ChatGPT accounts only")
	}
}

// Serve starts the host-only broker. The launcher reads its port from stdout.
func Serve(model, capability, authPath string) error {
	if len(capability) != 64 || model == "" {
		return errors.New("inference bridge requires a launch capability and a model")
	}
	load := func() (credentials, error) { return readCredentials(authPath) }
	if _, err := load(); err != nil {
		return err
	}
	upstream := &url.URL{Scheme: "https", Host: "chatgpt.com", Path: "/backend-api/codex/responses"}
	return serveHost(newHandler(model, capability, upstream, load))
}

func serveHost(handler http.Handler) error {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("listen for sandbox inference: %w", err)
	}
	defer listener.Close()
	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       30 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		server.Close()
	}()
	fmt.Println(listener.Addr().(*net.TCPAddr).Port)
	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve inference bridge: %w", err)
	}
	return nil
}

func newHandler(model, capability string, upstream *url.URL, load func() (credentials, error)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+capability)) != 1 {
			http.Error(w, "invalid sandbox inference capability", http.StatusUnauthorized)
			return
		}
		if r.Method != http.MethodPost || r.URL.Path != "/v1/responses" || r.URL.RawQuery != "" || r.URL.IsAbs() || r.Header.Get("Upgrade") != "" {
			http.NotFound(w, r)
			return
		}
		defer r.Body.Close()
		var body map[string]json.RawMessage
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBytes))
		if err := decoder.Decode(&body); err != nil || body == nil {
			http.Error(w, "invalid inference request", http.StatusBadRequest)
			return
		}
		if err := decoder.Decode(new(json.RawMessage)); err != io.EOF {
			http.Error(w, "expected one inference request", http.StatusBadRequest)
			return
		}
		var selected string
		if json.Unmarshal(body["model"], &selected) != nil || selected != model {
			http.Error(w, "model is outside the inference bridge allowlist", http.StatusForbidden)
			return
		}
		body["store"] = json.RawMessage("false")
		body["stream"] = json.RawMessage("true")
		encoded, err := json.Marshal(body)
		if err != nil {
			http.Error(w, "cannot encode inference request", http.StatusBadRequest)
			return
		}
		auth, err := load()
		if err != nil {
			http.Error(w, "host Codex credentials unavailable; sign in on the Mac", http.StatusServiceUnavailable)
			return
		}
		proxy := &httputil.ReverseProxy{
			Rewrite: func(p *httputil.ProxyRequest) {
				p.Out.URL = upstream
				p.Out.Host = upstream.Host
				p.Out.Body = io.NopCloser(bytes.NewReader(encoded))
				p.Out.ContentLength = int64(len(encoded))
				p.Out.Header = make(http.Header)
				p.Out.Header.Set("Content-Type", "application/json")
				p.Out.Header.Set("Accept", "text/event-stream")
				p.Out.Header.Set("Authorization", "Bearer "+auth.AccessToken)
				p.Out.Header.Set("ChatGPT-Account-ID", auth.AccountID)
				p.Out.Header.Set("Originator", "codex_cli_rs")
				p.Out.Header.Set("User-Agent", r.UserAgent())
			},
			ModifyResponse: func(response *http.Response) error {
				response.Header.Del("Set-Cookie")
				response.Header.Del("Location")
				return nil
			},
			ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
				http.Error(w, "cannot reach OpenAI Codex inference", http.StatusBadGateway)
			},
		}
		proxy.ServeHTTP(w, r)
	})
}
