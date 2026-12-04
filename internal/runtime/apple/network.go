package apple

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strconv"
	"time"

	"github.com/ryanburnette/kplr/internal/launch"
)

type appleRelay struct {
	host string
	port string
}

func startAppleWorker(ctx context.Context, p *launch.Plan, worker launch.BridgeWorker) (appleRelay, error) {
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		return appleRelay{}, err
	}
	token := hex.EncodeToString(random[:])
	cmd := exec.CommandContext(ctx, p.Binary, worker.Worker)
	cmd.Dir = p.Directory
	cmd.Env = appleEnv(p.Environment)
	cmd.Env = append(cmd.Env, worker.TokenEnv+"="+token)
	cmd.Stderr = os.Stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return appleRelay{}, err
	}
	if err := cmd.Start(); err != nil {
		return appleRelay{}, err
	}
	published := make(chan string, 1)
	go func() {
		scanner := bufio.NewScanner(stdout)
		scanner.Scan()
		published <- scanner.Text()
		_, _ = io.Copy(io.Discard, stdout)
		_ = cmd.Wait()
	}()
	select {
	case port := <-published:
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 {
			return appleRelay{}, errors.New("bridge did not publish a valid port")
		}
		p.Environment[worker.TokenEnv] = token
		return appleRelay{host: "127.0.0.1", port: port}, nil
	case <-ctx.Done():
		return appleRelay{}, ctx.Err()
	case <-time.After(10 * time.Second):
		return appleRelay{}, errors.New("timed out waiting for bridge port")
	}
}

func (r appleRelay) start(ctx, lifetime context.Context, gateway string) error {
	address := net.JoinHostPort(gateway, r.port)
	var listener net.Listener
	for {
		var err error
		listener, err = net.Listen("tcp4", address)
		if err == nil {
			break
		}
		if !isAppleGatewayUnavailable(err) {
			return fmt.Errorf("bind guest bridge relay: %w", err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	context.AfterFunc(lifetime, func() { _ = listener.Close() })
	go func() {
		for {
			client, err := listener.Accept()
			if err != nil {
				return
			}
			go r.forward(lifetime, client.(*net.TCPConn))
		}
	}()
	return nil
}

func (r appleRelay) forward(ctx context.Context, client *net.TCPConn) {
	defer client.Close()
	dialer := net.Dialer{Timeout: 5 * time.Second}
	upstream, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(r.host, r.port))
	if err != nil {
		return
	}
	server := upstream.(*net.TCPConn)
	defer server.Close()
	stop := context.AfterFunc(ctx, func() {
		_ = client.Close()
		_ = server.Close()
	})
	defer stop()
	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(server, client)
		_ = server.CloseWrite()
		close(done)
	}()
	_, _ = io.Copy(client, server)
	_ = client.CloseWrite()
	<-done
}

func appleEnv(values map[string]string) []string {
	env := os.Environ()
	for name, value := range values {
		env = append(env, name+"="+value)
	}
	return env
}
