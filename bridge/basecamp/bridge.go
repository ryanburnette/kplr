package basecampbridge

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"
)

var accountPath = regexp.MustCompile(`^/[0-9]+/`)

func Serve(capability string) error {
	if len(capability) != 64 {
		return errors.New("Basecamp bridge requires a launch token")
	}
	executable, err := exec.LookPath("basecamp")
	if err != nil {
		return fmt.Errorf("find host Basecamp CLI: %w", err)
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("listen for sandbox Basecamp requests: %w", err)
	}
	defer listener.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var authMu sync.Mutex
	handler := proxyHandler(capability, func(ctx context.Context) (string, error) {
		authMu.Lock()
		defer authMu.Unlock()
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, executable, "auth", "token", "--stored")
		cmd.Env = append(os.Environ(), "BASECAMP_NONINTERACTIVE=1", "BASECAMP_FORMAT=")
		output, err := cmd.Output()
		return strings.TrimSpace(string(output)), err
	})
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		server.Close()
	}()
	fmt.Println(listener.Addr().(*net.TCPAddr).Port)
	if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve Basecamp bridge: %w", err)
	}
	return nil
}

func proxyHandler(capability string, token func(context.Context) (string, error)) http.Handler {
	api := &url.URL{Scheme: "https", Host: "3.basecampapi.com"}
	proxy := &httputil.ReverseProxy{
		Rewrite: func(req *httputil.ProxyRequest) {
			target := api
			if req.In.URL.Path == "/authorization.json" && !strings.HasPrefix(req.In.Header.Get("Authorization"), "Bearer bc_at_") {
				target = &url.URL{Scheme: "https", Host: "launchpad.37signals.com"}
			}
			req.SetURL(target)
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			http.Error(w, "Basecamp upstream request failed", http.StatusBadGateway)
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if subtle.ConstantTimeCompare([]byte(req.Header.Get("Authorization")), []byte("Bearer bc_at_"+capability)) != 1 {
			http.Error(w, "Basecamp bridge authorization required", http.StatusUnauthorized)
			return
		}
		cleanPath := strings.TrimSuffix(req.URL.Path, "/")
		isIdentity := req.Method == http.MethodGet && req.URL.EscapedPath() == "/authorization.json" && req.URL.RawQuery == ""
		if req.URL.IsAbs() || (!isIdentity && !accountPath.MatchString(req.URL.EscapedPath())) ||
			path.Clean(cleanPath) != cleanPath || strings.ContainsAny(req.URL.Path, "%\\") ||
			strings.Contains(strings.ToLower(req.URL.EscapedPath()), "%2f") {
			http.Error(w, "Basecamp bridge requires an account API path", http.StatusForbidden)
			return
		}
		switch req.Method {
		case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		default:
			http.Error(w, "unsupported Basecamp request method", http.StatusMethodNotAllowed)
			return
		}
		credential, err := token(req.Context())
		if err != nil || credential == "" || strings.ContainsAny(credential, " \t\r\n") {
			http.Error(w, "Mac Basecamp login unavailable; check basecamp auth status on the Mac", http.StatusBadGateway)
			return
		}
		out := req.Clone(req.Context())
		out.Header = make(http.Header)
		for _, key := range []string{"Accept", "Content-Type", "Content-Disposition", "If-Modified-Since", "If-None-Match", "Range", "User-Agent"} {
			if value := req.Header.Get(key); value != "" {
				out.Header.Set(key, value)
			}
		}
		out.Header.Set("Authorization", "Bearer "+credential)
		proxy.ServeHTTP(w, out)
	})
}
