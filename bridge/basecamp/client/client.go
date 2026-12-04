package basecampclient

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"time"
)

func Run(args []string) error {
	address, token := os.Getenv("KPLR_BASECAMP_URL"), os.Getenv("KPLR_BASECAMP_TOKEN")
	upstream, err := bridgeURL(address, token)
	if err != nil {
		return err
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

	executable := os.Getenv("KPLR_BASECAMP_EXECUTABLE")
	if executable == "" {
		executable = "/usr/local/libexec/basecamp"
	}
	cmd := exec.Command(executable, args...)
	cmd.Env = append(os.Environ(),
		"BASECAMP_BASE_URL=http://"+listener.Addr().String(),
		"BASECAMP_TOKEN=bc_at_"+token,
		"BASECAMP_NONINTERACTIVE=1",
	)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

func bridgeURL(address, token string) (*url.URL, error) {
	unavailable := errors.New("Basecamp bridge is unavailable; start it with kplr run")
	upstream, err := url.Parse(address)
	if err != nil || upstream.Scheme != "http" || upstream.Port() == "" || len(token) != 64 ||
		upstream.User != nil || upstream.Path != "" || upstream.RawQuery != "" || upstream.ForceQuery || upstream.Fragment != "" {
		return nil, unavailable
	}
	ip, err := netip.ParseAddr(upstream.Hostname())
	if err != nil || !ip.Is4() || !ip.IsPrivate() {
		return nil, unavailable
	}
	return upstream, nil
}

// RunCommand adapts the Basecamp CLI to the shared guest command contract.
func RunCommand(_ string, args []string) error {
	return Run(args)
}
