package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"os/signal"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

//go:embed apple-bootstrap.sh
var appleBootstrap []byte

type appleMount struct {
	Source string `json:"source"`
	Target string `json:"target"`
	Access string `json:"access"`
	Volume bool   `json:"volume,omitempty"`
}

type appleConfig struct {
	Image       string            `json:"image"`
	Dockerfile  string            `json:"dockerfile"`
	BuildFiles  []string          `json:"build_files"`
	BuildArgs   map[string]string `json:"build_args"`
	BuildInputs map[string]string `json:"build_inputs"`
	Mounts      []appleMount      `json:"mounts"`
	LocalMounts string            `json:"local_mounts,omitempty"`
	Environment map[string]string `json:"environment"`
	PassEnv     []string          `json:"pass_env"`
	Command     []string          `json:"command"`
}

func configureApple(c appleConfig) (component, error) {
	if c.Image == "" || strings.HasPrefix(c.Image, "-") || !filepath.IsLocal(c.Dockerfile) || len(c.Command) == 0 {
		return nil, errors.New("Apple Container requires an image, a project-relative Dockerfile, and a default command")
	}
	for _, file := range c.BuildFiles {
		if !filepath.IsLocal(file) || file == "." {
			return nil, fmt.Errorf("invalid Apple Container build input %q", file)
		}
	}
	for name, input := range c.BuildInputs {
		if !skillName.MatchString(name) || !skillName.MatchString(input) {
			return nil, fmt.Errorf("invalid named build input %q", name)
		}
	}
	if c.LocalMounts != "" && !filepath.IsLocal(c.LocalMounts) {
		return nil, errors.New("local mounts file must be project-relative")
	}
	return c, validateAppleMounts(c.Mounts)
}

func validateAppleMounts(mounts []appleMount) error {
	for _, m := range mounts {
		if m.Source == "" || !path.IsAbs(m.Target) || (m.Access != "ro" && m.Access != "rw") ||
			strings.ContainsAny(m.Source+m.Target, ",\n\r") {
			return fmt.Errorf("invalid Apple Container mount for %q", m.Target)
		}
	}
	return nil
}

func (c appleConfig) inspect(w *cliTable, root string) {
	w.row("Runtime", "declared", "Apple Container with guest firewall")
	w.row("Image", "declared", c.Image)
	w.row("Dockerfile", fileStatus(root, c.Dockerfile), c.Dockerfile)
	binary, err := exec.LookPath("container")
	if err != nil {
		w.row("Host tool", "missing", "container")
	} else {
		w.row("Host tool", "found", binary)
	}
	mounts, err := c.mounts(root)
	if err != nil {
		w.row("Mount", "invalid", err.Error())
	}
	for _, m := range mounts {
		w.row("Mount", "declared "+m.Access, fmt.Sprintf("%q → %q", m.Source, m.Target))
	}
}

func (c appleConfig) mounts(root string) ([]appleMount, error) {
	mounts := slices.Clone(c.Mounts)
	if c.LocalMounts == "" {
		return mounts, nil
	}
	data, err := os.ReadFile(filepath.Join(root, c.LocalMounts))
	if errors.Is(err, os.ErrNotExist) {
		return mounts, nil
	}
	if err != nil {
		return mounts, fmt.Errorf("read local mounts: %w", err)
	}
	var local []appleMount
	if err := json.Unmarshal(data, &local); err != nil {
		return mounts, fmt.Errorf("decode local mounts: %w", err)
	}
	if err := validateAppleMounts(local); err != nil {
		return mounts, err
	}
	return append(mounts, local...), nil
}

func (appleConfig) prepare(p *launchPlan) error {
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		return errors.New("Apple Container requires macOS on Apple silicon")
	}
	p.environment["KPLR_SANDBOX_UID"] = strconv.Itoa(os.Getuid())
	p.environment["KPLR_SANDBOX_GID"] = strconv.Itoa(os.Getgid())

	return nil
}

func (c appleConfig) build(ctx context.Context, cli string, p *launchPlan) error {
	dir := filepath.Join(p.directory, "build")
	if err := os.Mkdir(dir, 0700); err != nil {
		return err
	}
	for _, file := range c.BuildFiles {
		source, target := filepath.Join(p.root, file), filepath.Join(dir, file)
		info, err := os.Lstat(source)
		if err != nil {
			return fmt.Errorf("read build input %q: %w", file, err)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			return err
		}
		if info.IsDir() {
			err = os.CopyFS(target, os.DirFS(source))
		} else if info.Mode().IsRegular() {
			err = copyAppleFile(target, source)
		} else {
			return fmt.Errorf("build input %q must be a file or directory", file)
		}
		if err != nil {
			return fmt.Errorf("stage build input %q: %w", file, err)
		}
	}
	var dockerfile strings.Builder
	for _, name := range slices.Sorted(maps.Keys(c.BuildInputs)) {
		source := p.environment[c.BuildInputs[name]]
		if source == "" {
			return fmt.Errorf("component did not provide context %q", c.BuildInputs[name])
		}
		input := ".kplr-build/" + name
		if err := os.CopyFS(filepath.Join(dir, input), os.DirFS(source)); err != nil {
			return fmt.Errorf("stage named build input %q: %w", name, err)
		}
		fmt.Fprintf(&dockerfile, "FROM scratch AS %s\nCOPY %s/ /\n", name, input)
	}
	original, err := os.ReadFile(filepath.Join(p.root, c.Dockerfile))
	if err != nil {
		return fmt.Errorf("read Dockerfile: %w", err)
	}
	dockerfile.Write(original)
	if err := os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte(dockerfile.String()), 0600); err != nil {
		return err
	}
	args := []string{"build", "--tag", c.Image}
	for _, name := range slices.Sorted(maps.Keys(c.BuildArgs)) {
		args = append(args, "--build-arg", name+"="+p.environment[c.BuildArgs[name]])
	}
	args = append(args, dir)
	_ = writeStatus(os.Stderr, "run", "building Apple Container image")
	cmd := exec.CommandContext(ctx, cli, args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("build Apple Container image: %w", err)
	}
	return nil
}

func copyAppleFile(target, source string) (err error) {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	output, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, output.Close()) }()
	_, err = io.Copy(output, input)
	return err
}

func (c appleConfig) launch(p *launchPlan, args []string) error {
	cli, err := exec.LookPath("container")
	if err != nil {
		return errors.New("Apple Container CLI is required")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if len(args) > 0 && args[0] == "--build" {
		if err := c.build(ctx, cli, p); err != nil {
			return err
		}
		args = args[1:]
	}
	if len(args) == 0 {
		args = c.Command
	}
	return c.runContainer(ctx, cli, p, args)
}

func (c appleConfig) runContainer(ctx context.Context, cli string, p *launchPlan, command []string) error {
	name := filepath.Base(p.directory)
	cleanup := func(args ...string) {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = exec.CommandContext(cleanupCtx, cli, args...).Run()
	}
	if output, err := exec.CommandContext(ctx, cli, "network", "create", name).CombinedOutput(); err != nil {
		return fmt.Errorf("create Apple Container network: %w: %s", err, output)
	}
	defer cleanup("network", "delete", name)
	data, err := exec.CommandContext(ctx, cli, "network", "inspect", name).Output()
	if err != nil {
		return fmt.Errorf("inspect Apple Container network: %w", err)
	}
	var networks []struct {
		Status struct {
			Gateway string `json:"ipv4Gateway"`
		} `json:"status"`
	}
	if err := json.Unmarshal(data, &networks); err != nil || len(networks) != 1 {
		return errors.New("Apple Container did not report a single launch network")
	}
	gateway := networks[0].Status.Gateway
	ip, err := netip.ParseAddr(gateway)
	if err != nil || !ip.Is4() || !ip.IsPrivate() {
		return errors.New("Apple Container did not report a private IPv4 gateway")
	}

	mountArgs, err := c.mountArgs(ctx, cli, p)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	guestEnv := maps.Clone(c.Environment)
	if guestEnv == nil {
		guestEnv = make(map[string]string)
	}
	for _, name := range c.PassEnv {
		if value, ok := p.environment[name]; ok {
			guestEnv[name] = value
		} else if value, ok := os.LookupEnv(name); ok {
			guestEnv[name] = value
		}
	}
	var relays []appleRelay
	for _, worker := range p.bridges {
		relay, err := startAppleWorker(ctx, p, worker)
		if err != nil {
			return fmt.Errorf("start %s: %w", worker.worker, err)
		}
		relays = append(relays, relay)
		guestEnv[worker.endpoint] = worker.prefix + net.JoinHostPort(gateway, relay.port) + worker.suffix
		guestEnv[worker.token] = p.environment[worker.token]
	}
	if chrome := p.environment["BU_CDP_WS"]; chrome != "" && len(p.hostEndpoints) == 1 {
		endpoint := p.hostEndpoints[0]
		relays = append(relays, appleRelay{host: endpoint.address, port: endpoint.port})
		guestEnv["BU_CDP_WS"] = strings.Replace(chrome, net.JoinHostPort(endpoint.address, endpoint.port), net.JoinHostPort(gateway, endpoint.port), 1)
	}

	bootstrap := filepath.Join(p.directory, "bootstrap")
	if err := os.Mkdir(bootstrap, 0700); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(bootstrap, "bootstrap.sh"), appleBootstrap, 0644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(bootstrap, "firewall.nft"), []byte(appleFirewall(gateway, relays)), 0644); err != nil {
		return err
	}
	args := []string{"run", "--name", name, "--rm", "--init", "--network", name, "--dns", "1.1.1.1", "--dns", "9.9.9.9",
		"--user", "0:0", "--cap-drop", "ALL", "--cap-add", "NET_ADMIN", "--cap-add", "SETUID", "--cap-add", "SETGID", "--cap-add", "SETPCAP",
		"--entrypoint", "/bin/sh", "--mount", "type=bind,source=" + bootstrap + ",target=/run/kplr,readonly"}
	if _, err := unix.IoctlGetTermios(int(os.Stdin.Fd()), appleTermiosRequest()); err == nil {
		args = append(args, "--interactive", "--tty")
	} else {
		args = append(args, "--interactive")
	}
	args = append(args, mountArgs...)
	for _, key := range slices.Sorted(maps.Keys(guestEnv)) {
		args = append(args, "--env", key)
	}
	args = append(args, c.Image, "/run/kplr/bootstrap.sh", strconv.Itoa(os.Getuid()), strconv.Itoa(os.Getgid()))
	args = append(args, command...)
	_ = writeStatus(os.Stderr, "run", "starting Apple Container sandbox")
	cmd := exec.CommandContext(ctx, cli, args...)
	cmd.Env = appleEnv(guestEnv)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start Apple Container: %w", err)
	}
	defer cleanup("delete", "--force", name)
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	ready := make(chan error, 1)
	go func() {
		startup, stop := context.WithTimeout(ctx, 25*time.Second)
		defer stop()
		for _, relay := range relays {
			if err := relay.start(startup, ctx, gateway); err != nil {
				ready <- err
				return
			}
		}
		ready <- os.WriteFile(filepath.Join(bootstrap, "ready"), nil, 0644)
	}()
	select {
	case err := <-done:
		return appleExitResult(err)
	case err := <-ready:
		if err != nil {
			cancel()
			<-done
			return fmt.Errorf("prepare Apple Container guest: %w", err)
		}
		return appleExitResult(<-done)
	}
}

func (c appleConfig) mountArgs(ctx context.Context, cli string, p *launchPlan) ([]string, error) {
	mounts, err := c.mounts(p.root)
	if err != nil {
		return nil, err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	if len(p.skills) > 0 {
		catalog, err := skillCatalog()
		if err != nil {
			return nil, err
		}
		for _, skill := range p.skills {
			source, err := skillSource(catalog, skill.Name)
			if err != nil {
				return nil, fmt.Errorf("locate skill %q: %w", skill.Name, err)
			}
			access := "rw"
			if skill.readOnly() {
				access = "ro"
			}
			mounts = append(mounts, appleMount{Source: source, Target: skillTarget + skill.Name, Access: access})
		}
	}
	var args []string
	seen := make(map[string]bool)
	for _, m := range mounts {
		target := path.Clean(m.Target)
		if seen[target] || target == "/run/kplr" || strings.HasPrefix(target, "/run/kplr/") || strings.HasPrefix("/run/kplr", target+"/") || target == "/" {
			return nil, fmt.Errorf("duplicate or reserved sandbox mount target %q", target)
		}
		seen[target] = true
		kind, source := "bind", m.Source
		if m.Volume {
			kind = "volume"
			if !skillName.MatchString(source) {
				return nil, fmt.Errorf("invalid volume name %q", source)
			}
			if err := exec.CommandContext(ctx, cli, "volume", "inspect", source).Run(); err != nil {
				if output, err := exec.CommandContext(ctx, cli, "volume", "create", source).CombinedOutput(); err != nil {
					return nil, fmt.Errorf("create volume %q: %w: %s", source, err, output)
				}
			}
		} else {
			if strings.HasPrefix(source, "~/") {
				source = filepath.Join(home, strings.TrimPrefix(source, "~/"))
			}
			if !filepath.IsAbs(source) {
				source = filepath.Join(p.root, source)
			}
			info, err := os.Stat(source)
			if err != nil || !info.IsDir() {
				return nil, fmt.Errorf("mount %q requires an existing source directory", target)
			}
		}
		if strings.ContainsAny(source, ",\n\r") {
			return nil, fmt.Errorf("invalid mount source for %q", target)
		}
		spec := "type=" + kind + ",source=" + source + ",target=" + target
		if m.Access == "ro" {
			spec += ",readonly"
		}
		args = append(args, "--mount", spec)
	}
	return args, nil
}

func appleFirewall(gateway string, relays []appleRelay) string {
	var rules strings.Builder
	rules.WriteString(`table inet kplr {
	chain input {
		type filter hook input priority filter; policy drop;
		iifname "lo" accept
		ct state established,related accept
	}
	chain forward {
		type filter hook forward priority filter; policy drop;
	}
	chain output {
		type filter hook output priority filter; policy accept;
		oifname "lo" accept
		meta nfproto ipv6 counter drop
`)
	for _, relay := range relays {
		fmt.Fprintf(&rules, "\t\tip daddr %s tcp dport %s accept\n", gateway, relay.port)
	}
	rules.WriteString(`		ip daddr { 0.0.0.0/8, 10.0.0.0/8, 100.64.0.0/10, 127.0.0.0/8, 169.254.0.0/16, 172.16.0.0/12, 192.168.0.0/16, 198.18.0.0/15, 224.0.0.0/4, 240.0.0.0/4 } counter drop
	}
}
`)
	return rules.String()
}

func isAppleGatewayUnavailable(err error) bool {
	return errors.Is(err, syscall.EADDRNOTAVAIL)
}

type appleWorkloadExit struct{ code int }

func (e appleWorkloadExit) Error() string {
	return fmt.Sprintf("Apple Container workload exited with status %d", e.code)
}

func appleExitResult(err error) error {
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() > 0 {
		return appleWorkloadExit{code: exit.ExitCode()}
	}
	return err
}
