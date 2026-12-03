package gitbridge

import (
	"bufio"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	repoName   = regexp.MustCompile(`^[A-Za-z0-9_-]+/[A-Za-z0-9_.-]+$`)
	prNumber   = regexp.MustCompile(`^[1-9][0-9]*$`)
	sshRequest = regexp.MustCompile(`^(git-upload-pack|git-receive-pack) '/?([A-Za-z0-9_-]+/[A-Za-z0-9_.-]+)\.git'$`)
	prValues   = map[string]bool{
		"--base": true, "--head": true, "--title": true, "--body": true,
		"--description": true, "--state": true, "--limit": true, "--output": true,
		"--json": true, "--style": true, "--message": true, "--match-head-commit": true,
		"--assignee": true, "--author": true, "--label": true, "--search": true,
		"--fields": true, "--page": true,
	}
)

type request struct {
	Token string
	Tool  string
	Args  []string
}

type bridge struct {
	token     string
	github    string
	gitea     string
	giteaHost string
	giteaPort string
	dir       string
}

func Run(tool string, args []string) error {
	switch tool {
	case "gh", "tea":
		if len(args) == 1 && args[0] == "--version" {
			cmd := exec.Command(tool+"-cli", "--version")
			cmd.Stdout = os.Stdout
			return cmd.Run()
		}
		if len(args) == 3 && (args[0] == "pr" || args[0] == "pulls") && args[1] == "checkout" && prNumber.MatchString(args[2]) {
			return checkoutPR(args[2])
		}
		args, err := localPRBody(args)
		if err != nil {
			return err
		}
		return call(tool, args)
	}
	if len(args) == 0 {
		return errors.New("expected serve or ssh")
	}
	switch args[0] {
	case "serve":
		return serve()
	case "ssh":
		return call("ssh", args[1:])
	default:
		return errors.New("expected serve or ssh")
	}
}

func serve() error {
	dir, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("resolve bridge working directory: %w", err)
	}
	b := bridge{
		token:     os.Getenv("KPLR_GIT_BRIDGE_TOKEN"),
		github:    os.Getenv("KPLR_GITHUB_REPO"),
		gitea:     os.Getenv("KPLR_GITEA_REPO"),
		giteaHost: os.Getenv("KPLR_GITEA_HOST"),
		giteaPort: os.Getenv("KPLR_GITEA_SSH_PORT"),
		dir:       dir,
	}
	if len(b.token) != 64 {
		return errors.New("bridge requires a launch token")
	}
	if err := ValidateRepositories(b.gitea, b.github, b.giteaHost, b.giteaPort); err != nil {
		return err
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("listen for sandbox Git requests: %w", err)
	}
	defer listener.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	go func() {
		<-ctx.Done()
		listener.Close()
	}()
	fmt.Println(listener.Addr().(*net.TCPAddr).Port)
	for {
		conn, err := listener.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("accept sandbox Git request: %w", err)
		}
		go b.handle(ctx, conn)
	}
}

func ValidateRepositories(gitea, github, host, port string) error {
	if gitea == "" && github == "" {
		return errors.New("configure at least one Git bridge repository")
	}
	if (gitea != "" && !repoName.MatchString(gitea)) || (github != "" && !repoName.MatchString(github)) {
		return errors.New("bridge repositories must be owner/repo slugs")
	}
	if gitea != "" {
		validHost := regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]*$`)
		number, err := strconv.Atoi(port)
		if !validHost.MatchString(host) || err != nil || number < 1 || number > 65535 {
			return errors.New("Gitea requires a hostname and a valid SSH port")
		}
	}
	return nil
}

func (b bridge) handle(ctx context.Context, conn net.Conn) {
	defer conn.Close()
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	input := bufio.NewReaderSize(conn, 128*1024)
	line, err := input.ReadSlice('\n')
	if err != nil {
		return
	}
	conn.SetReadDeadline(time.Time{})
	var req request
	if json.Unmarshal(line, &req) != nil || subtle.ConstantTimeCompare([]byte(req.Token), []byte(b.token)) != 1 {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	executable, args, err := b.command(req.Tool, req.Args)
	if err != nil {
		fmt.Fprintln(conn, err)
		return
	}
	cmd := exec.CommandContext(ctx, executable, args...)
	cmd.Dir = b.dir
	cmd.Env = append(os.Environ(), "GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1", "GIT_TERMINAL_PROMPT=0")
	if req.Tool == "ssh" {
		// The acknowledgment is outside the Git protocol. Host SSH sends Git
		// packets unchanged and never executes against a local checkout.
		io.WriteString(conn, "ok\n")
		cmd.Stdin, cmd.Stdout, cmd.Stderr = input, conn, os.Stderr
		if err := cmd.Run(); err != nil && ctx.Err() == nil {
			fmt.Fprintln(os.Stderr, err)
		}
		return
	}
	output, err := cmd.CombinedOutput()
	if err != nil {
		fmt.Fprintf(conn, "error: %v\n", err)
	} else {
		io.WriteString(conn, "ok\n")
	}
	conn.Write(output)
}

func (b bridge) command(tool string, args []string) (string, []string, error) {
	switch tool {
	case "ssh":
		return b.gitTransport(args)
	case "gh", "tea":
		return b.pullRequest(tool, args)
	default:
		return "", nil, errors.New("unsupported bridge command")
	}
}

func (b bridge) gitTransport(args []string) (string, []string, error) {
	// Git may add the protocol-v2 hint even though this relay uses v0.
	if len(args) >= 2 && args[0] == "-o" && args[1] == "SendEnv=GIT_PROTOCOL" {
		args = args[2:]
	}
	port := "22"
	if len(args) >= 2 && args[0] == "-p" {
		port, args = args[1], args[2:]
	}
	if len(args) != 2 {
		return "", nil, errors.New("bridge only supports Git SSH transport")
	}
	host, command := args[0], args[1]
	match := sshRequest.FindStringSubmatch(command)
	if match == nil {
		return "", nil, errors.New("bridge only supports Git upload-pack and receive-pack")
	}
	switch {
	case host == "git@"+b.giteaHost && (port == "22" || port == b.giteaPort) && match[2] == b.gitea:
		port = b.giteaPort
	case host == "git@github.com" && port == "22" && match[2] == b.github:
	default:
		return "", nil, errors.New("Git remote is outside the bridge allowlist")
	}
	return "/usr/bin/ssh", []string{"-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=yes", "-p", port, host, command}, nil
}

func (b bridge) pullRequest(tool string, args []string) (string, []string, error) {
	repo, noun := b.github, "pr"
	if tool == "tea" {
		repo, noun = b.gitea, "pulls"
		if len(args) >= 2 && args[0] == "comments" && args[1] == "add" {
			noun = "comments"
		}
	}
	if repo == "" {
		return "", nil, errors.New("set KPLR_GITHUB_REPO=owner/repo on the Mac before starting the sandbox")
	}
	if len(args) < 2 || args[0] != noun {
		return "", nil, errors.New("bridge supports PR commands for the configured repo")
	}
	verb := args[1]
	switch verb {
	case "list", "view", "diff", "checks", "create", "comment", "edit", "ready", "review", "approve", "reject", "merge", "close", "reopen":
	default:
		if !(noun == "comments" && verb == "add") && (tool != "tea" || !prNumber.MatchString(verb)) {
			return "", nil, errors.New("unsupported PR operation")
		}
	}
	// Only explicit values reach host tools. In particular, forbid flags
	// that read host files, invoke an editor or browser, or select a repo.
	flags := map[string]bool{
		"--draft": true, "--squash": true, "--rebase": true, "--approve": true,
		"--request-changes": true, "--comment": true, "--patch": true, "--comments": true,
	}
	command := []string{noun, verb}
	var positionals []string
	for remaining := args[2:]; len(remaining) != 0; {
		arg := remaining[0]
		remaining = remaining[1:]
		switch {
		case prValues[arg] && len(remaining) != 0:
			command = append(command, arg+"="+remaining[0])
			remaining = remaining[1:]
		case flags[arg]:
			command = append(command, arg)
		case prNumber.MatchString(arg):
			positionals = append(positionals, arg)
		default:
			return "", nil, fmt.Errorf("unsupported PR argument %q", arg)
		}
	}
	command = append(command, "--repo", repo)
	if tool == "tea" {
		command = append(command, "--login", b.giteaHost)
	}
	command = append(command, positionals...)
	return tool, command, nil
}

func checkoutPR(number string) error {
	fetch := exec.Command("git", "fetch", "origin", "refs/pull/"+number+"/head")
	fetch.Stdout, fetch.Stderr = os.Stdout, os.Stderr
	if err := fetch.Run(); err != nil {
		return fmt.Errorf("fetch pull request %s: %w", number, err)
	}
	checkout := exec.Command("git", "switch", "-c", "pr-"+number, "FETCH_HEAD")
	checkout.Stdout, checkout.Stderr = os.Stdout, os.Stderr
	if err := checkout.Run(); err != nil {
		return fmt.Errorf("check out pull request %s: %w", number, err)
	}
	return nil
}

func localPRBody(args []string) ([]string, error) {
	converted := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		arg := args[i]
		flag, path, hasValue := strings.Cut(arg, "=")
		valueFlag := "--body"
		switch flag {
		case "--description-file":
			valueFlag = "--description"
		case "--body-file":
		default:
			converted = append(converted, arg)
			if prValues[arg] && i+1 < len(args) {
				i++
				converted = append(converted, args[i])
			}
			continue
		}
		if !hasValue {
			i++
			if i == len(args) {
				return nil, fmt.Errorf("%s requires a sandbox file path", flag)
			}
			path = args[i]
		}
		var input io.Reader = os.Stdin
		if path != "-" {
			file, err := os.Open(path)
			if err != nil {
				return nil, fmt.Errorf("open sandbox PR body: %w", err)
			}
			defer file.Close()
			info, err := file.Stat()
			if err != nil || !info.Mode().IsRegular() {
				return nil, errors.New("PR body must be a regular file")
			}
			input = file
		}
		const maxBodySize = 16 * 1024
		body, err := io.ReadAll(io.LimitReader(input, maxBodySize+1))
		if err != nil {
			return nil, fmt.Errorf("read sandbox PR body: %w", err)
		}
		if len(body) > maxBodySize {
			return nil, errors.New("PR body exceeds 16 KiB")
		}
		converted = append(converted, valueFlag, string(body))
	}
	return converted, nil
}

func call(tool string, args []string) error {
	address, token := os.Getenv("KPLR_GIT_BRIDGE"), os.Getenv("KPLR_GIT_BRIDGE_TOKEN")
	if address == "" || token == "" {
		return errors.New("start the container through kplr run to use the Mac Git bridge")
	}
	conn, err := net.DialTimeout("tcp4", address, 5*time.Second)
	if err != nil {
		return fmt.Errorf("connect to Mac Git bridge: %w", err)
	}
	defer conn.Close()
	if err := json.NewEncoder(conn).Encode(request{Token: token, Tool: tool, Args: args}); err != nil {
		return fmt.Errorf("send Git bridge request: %w", err)
	}
	if tool == "ssh" {
		go func() {
			io.Copy(conn, os.Stdin)
			conn.(*net.TCPConn).CloseWrite()
		}()
	}
	input := bufio.NewReader(conn)
	status, err := input.ReadString('\n')
	if err != nil {
		return fmt.Errorf("read Git bridge response: %w", err)
	}
	if status != "ok\n" {
		io.Copy(os.Stderr, input)
		return errors.New(strings.TrimSpace(status))
	}
	if _, err := io.Copy(os.Stdout, input); err != nil {
		return fmt.Errorf("read Git bridge output: %w", err)
	}
	return nil
}
