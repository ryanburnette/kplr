package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ryanburnette/kplr/bridge/git"
	"github.com/ryanburnette/kplr/bridge/inference"
	"github.com/ryanburnette/kplr/internal/launch"
	"github.com/ryanburnette/kplr/internal/terminal"
)

type gitBridgeConfig struct {
	Repositories []gitbridge.Repository `json:"repositories"`
}

func configureGit(c gitBridgeConfig) (component, error) {
	if err := gitbridge.ValidateRepositories(c.Repositories); err != nil {
		return nil, err
	}
	return c, nil
}
func (c gitBridgeConfig) Inspect(w *terminal.Table, _ string) {
	w.AddRow("Git bridge", "configured", "kplr, credentials stay on the host")
	for _, r := range c.Repositories {
		w.AddRow("Git bridge", r.Forge, fmt.Sprintf("%q (SSH port %d): %s", r.Host+"/"+r.Repo, r.SSHPort, strings.Join(r.Allow, ", ")))
	}
}
func (c gitBridgeConfig) Prepare(p *launch.Plan) error {
	// The server requires an array even for an empty repository allowlist.
	if c.Repositories == nil {
		c.Repositories = []gitbridge.Repository{}
	}
	data, err := json.Marshal(c.Repositories)
	if err != nil {
		return fmt.Errorf("encode Git repository policy: %w", err)
	}
	p.Environment["KPLR_GIT_REPOSITORIES"] = string(data)

	return nil
}

type inferenceConfig struct {
	Model string `json:"model"`
}

var modelName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

func configureCodex(c inferenceConfig) (component, error) {
	if !modelName.MatchString(c.Model) {
		return nil, errors.New("Codex inference requires a valid model name")
	}
	return c, nil
}
func (c inferenceConfig) Inspect(w *terminal.Table, _ string) {
	w.AddRow("Codex inference", "configured", fmt.Sprintf("%q via ChatGPT on the Mac; credentials stay on the host", c.Model))
}
func (c inferenceConfig) Prepare(p *launch.Plan) error {
	codexHome := os.Getenv("CODEX_HOME")
	if codexHome == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return fmt.Errorf("locate Codex credential directory: %w", err)
		}
		codexHome = filepath.Join(home, ".codex")
	}
	for _, policy := range []string{filepath.Join(codexHome, "cloud-requirements-cache.json"), "/Library/Application Support/OpenAI/Codex/requirements.toml", "/etc/codex/requirements.toml"} {
		if info, err := os.Stat(policy); err == nil && info.Size() > 0 {
			return errors.New("inference bridge is unavailable with managed Codex requirements")
		}
	}
	auth := filepath.Join(codexHome, "auth.json")
	file, err := os.Open(auth)
	if err != nil {
		return fmt.Errorf("open Codex credentials: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close Codex credentials: %w", err)
	}
	p.Environment["KPLR_CODEX_AUTH"] = auth
	p.Environment["KPLR_INFERENCE_MODEL"] = c.Model

	return nil
}

type chatBridge inference.ChatRoute

func configureChat(route inference.ChatRoute) (component, error) {
	if err := route.Validate(); err != nil {
		return nil, err
	}
	return chatBridge(route), nil
}
func (c chatBridge) Inspect(w *terminal.Table, _ string) {
	w.AddRow("Chat inference", "configured", fmt.Sprintf("%q via %q; credentials stay on the host", c.Model, c.Endpoint))
}
func (c chatBridge) Prepare(p *launch.Plan) error {
	data, err := json.Marshal(c)
	if err != nil {
		return fmt.Errorf("encode chat inference route: %w", err)
	}
	p.Environment["KPLR_CHAT_ROUTE"] = string(data)

	return nil
}

type basecampConfig struct{}

func configureBasecamp(c basecampConfig) (component, error) { return c, nil }
func (basecampConfig) Inspect(w *terminal.Table, _ string) {
	w.AddRow("Basecamp CLI bridge", "configured", "all account API operations allowed by the Mac Basecamp login")
}
func (basecampConfig) Prepare(*launch.Plan) error {

	return nil
}

type chromeConfig struct {
	Name        string `json:"name,omitempty"`
	Scope       string `json:"scope,omitempty"`
	EndpointEnv string `json:"endpoint_env,omitempty"`
	HostAddress string `json:"host_address,omitempty"`
}

func configureChrome(c chromeConfig) (component, error) {
	if c.EndpointEnv == "" {
		c.EndpointEnv = "BU_CDP_WS"
	}
	if !regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`).MatchString(c.EndpointEnv) {
		return nil, errors.New("Chrome endpoint_env must be an environment variable name")
	}
	if c.HostAddress != "" {
		ip, err := netip.ParseAddr(c.HostAddress)
		if err != nil || !ip.Is4() {
			return nil, errors.New("Chrome host_address must be an IPv4 address")
		}
	}

	if c.Name == "" {
		c.Name = "Chrome"
	}
	if c.Scope == "" {
		c.Scope = "regular Chrome on the Mac when debugging is enabled"
	}
	return c, nil
}
func (c chromeConfig) Inspect(w *terminal.Table, _ string) {
	w.AddRow("Bridge", "declared", fmt.Sprintf("%q — %q", c.Name, c.Scope))
}
func (c chromeConfig) Prepare(p *launch.Plan) error {
	p.ClearBridgeEnv = append(p.ClearBridgeEnv, c.EndpointEnv)
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("locate Chrome profile: %w", err)
	}
	data, err := os.ReadFile(filepath.Join(home, "Library", "Application Support", "Google", "Chrome", "DevToolsActivePort"))
	if os.IsNotExist(err) || os.IsPermission(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read Chrome debugging endpoint: %w", err)
	}
	lines := strings.SplitN(string(data), "\n", 3)
	port, err := strconv.ParseUint(lines[0], 10, 16)
	if err != nil || port == 0 {
		return errors.New("Chrome did not publish a valid debugging port")
	}
	if len(lines) < 2 || !strings.HasPrefix(lines[1], "/devtools/browser/") || lines[1] == "/devtools/browser/" {
		return errors.New("Chrome did not publish a browser WebSocket path")
	}
	for _, loopback := range []string{"127.0.0.1", "::1"} {
		conn, err := net.DialTimeout("tcp", net.JoinHostPort(loopback, lines[0]), time.Second)
		if err != nil {
			continue
		}
		_ = conn.Close()
		address := c.HostAddress
		if address == "" {
			address = os.Getenv("BROWSER_USE_CHROME_HOST")
		}
		if address == "" {
			address = "192.168.5.2"
		}
		if p.RelaysHostBridges {
			address = loopback
		}
		ip, err := netip.ParseAddr(address)
		if err != nil || !ip.Is4() {
			return errors.New("BROWSER_USE_CHROME_HOST must be an IPv4 address")
		}
		endpoint := launch.HostEndpoint{
			Address: ip.String(), Port: strconv.FormatUint(port, 10),
			Environment: c.EndpointEnv, Prefix: "ws://", Suffix: lines[1],
		}

		p.HostEndpoints = append(p.HostEndpoints, endpoint)
		break
	}
	return nil
}
