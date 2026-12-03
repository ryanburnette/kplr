package gitbridge

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"time"
)

func runBasecamp(args []string) error {
	address, token := os.Getenv("KPLR_BASECAMP_URL"), os.Getenv("KPLR_BASECAMP_TOKEN")
	upstream, err := url.Parse(address)
	if err != nil || upstream.Scheme != "http" || upstream.Hostname() != "192.168.5.2" || upstream.Port() == "" || len(token) != 64 {
		return errors.New("Basecamp bridge is unavailable; start it with kplr run")
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("start local Basecamp endpoint: %w", err)
	}
	proxy := &httputil.ReverseProxy{
		Rewrite: func(req *httputil.ProxyRequest) {
			req.SetURL(upstream)
		},
	}
	server := &http.Server{Handler: proxy, ReadHeaderTimeout: 10 * time.Second}
	defer server.Close()
	go server.Serve(listener)

	cmd := exec.Command("/usr/local/libexec/basecamp", args...)
	cmd.Env = append(os.Environ(),
		"BASECAMP_BASE_URL=http://"+listener.Addr().String(),
		"BASECAMP_TOKEN=bc_at_"+token,
		"BASECAMP_NONINTERACTIVE=1",
	)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}
