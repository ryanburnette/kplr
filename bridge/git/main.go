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
	service      Service
	token        string
	repositories []Repository
	dir          string
}

func Run(tool string, args []string) error {
	return Git.run(tool, args)
}
func RunGH(_ string, args []string) error  { return GH.run("gh", args) }
func RunTea(_ string, args []string) error { return Tea.run("tea", args) }
func (s Service) run(tool string, args []string) error {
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
		if isRepoAPI(tool, args) {
			return s.call(tool, args)
		}
		args, err := localCommandBody(args)
		if err != nil {
			return err
		}
		return s.call(tool, args)
	}
	if len(args) == 0 {
		return errors.New("expected serve or ssh")
	}
	switch args[0] {
	case "serve":
		return s.Serve()
	case "ssh":
		return s.call("ssh", args[1:])
	default:
		return errors.New("expected serve or ssh")
	}
}

func (s Service) Serve() error {
	dir, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("resolve bridge working directory: %w", err)
	}
	b := bridge{service: s, token: os.Getenv(s.EndpointEnv() + "_TOKEN"), dir: dir}
	if err := json.Unmarshal([]byte(os.Getenv(s.PolicyEnv())), &b.repositories); err != nil {
		return fmt.Errorf("read bridge/%s repository policy: %w", s, err)
	}
	if len(b.token) != 64 {
		return errors.New("bridge requires a launch token")
	}
	if err := s.Validate(b.repositories); err != nil {
		return err
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("listen for sandbox repository requests: %w", err)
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
			return fmt.Errorf("accept sandbox repository request: %w", err)
		}
		go b.handle(ctx, conn)
	}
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
	executable, args, body, err := b.authorize(req)
	if err != nil {
		fmt.Fprintln(conn, err)
		return
	}
	cmd := exec.CommandContext(ctx, executable, args...)
	cmd.Dir = b.dir
	cmd.Env = append(os.Environ(), "GH_DEBUG=", "GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1", "GIT_TERMINAL_PROMPT=0")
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
	if body != "" {
		cmd.Stdin = strings.NewReader(body)
	}
	output, err := cmd.CombinedOutput()
	if err != nil {
		fmt.Fprintf(conn, "error: %v\n", err)
	} else {
		io.WriteString(conn, "ok\n")
	}
	conn.Write(output)
}

func isRepoAPI(tool string, args []string) bool {
	return (tool == "tea" || tool == "gh") && len(args) != 0 && args[0] == "api"
}

func (b bridge) command(tool string, args []string) (string, []string, error) {
	switch tool {
	case "ssh":
		return b.gitTransport(args)
	case "tea", "gh":
		if tool == "tea" && len(args) > 0 {
			switch args[0] {
			case "issues", "issue", "i":
				return b.teaIssue(args[1:])
			case "comments", "comment":
				if len(args) > 1 && (args[1] == "list" || args[1] == "ls" || args[1] == "add") {
					return b.teaComment(args[1], args[2:])
				}
			}
		}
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

	operation := Fetch
	if match[1] == "git-receive-pack" {
		operation = Push
	}
	for _, repository := range b.repositories {
		allowedPort := strconv.Itoa(repository.SSHPort)
		if host != "git@"+repository.Host || match[2] != repository.Repo || (port != "22" && port != allowedPort) {
			continue
		}
		if err := repository.allows(operation); err != nil {
			return "", nil, err
		}
		return "/usr/bin/ssh", []string{"-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=yes", "-p", allowedPort, host, command}, nil
	}
	return "", nil, errors.New("Git remote is outside the bridge allowlist")
}

func (b bridge) pullRequest(tool string, args []string) (string, []string, error) {
	forge, noun := "github", "pr"
	if tool == "tea" {
		forge, noun = "gitea", "pulls"
		if len(args) >= 2 && args[0] == "comments" && args[1] == "add" {
			noun = "comments"
		}
	}
	if len(args) < 2 || args[0] != noun {
		return "", nil, errors.New("bridge supports PR commands for the configured repo")
	}
	verb := args[1]
	operation := PRRead
	switch verb {
	case "list", "view", "diff", "checks":
	case "create", "comment", "edit", "ready", "review", "approve", "reject", "close", "reopen":
		operation = PRWrite
	case "merge":
		operation = PRMerge
	case "add":
		operation = PRWrite
	default:
		if tool != "tea" || !prNumber.MatchString(verb) {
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
	var target string
	for remaining := args[2:]; len(remaining) != 0; {
		arg := remaining[0]
		remaining = remaining[1:]
		switch {
		case (arg == "--repo" || (tool == "gh" && arg == "-R")) && len(remaining) != 0 && target == "" && remaining[0] != "":
			target, remaining = remaining[0], remaining[1:]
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
	repository, err := b.selectRepository(forge, target)
	if err != nil {
		return "", nil, err
	}
	if err := repository.allows(operation); err != nil {
		return "", nil, err
	}
	if tool == "tea" {
		command = append(command, "--repo", repository.Repo, "--login", repository.Host)
	} else {
		command = append(command, "--repo", repository.Host+"/"+repository.Repo)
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

func localCommandBody(args []string) ([]string, error) {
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
			if (prValues[arg] || arg == "--repo" || arg == "-R" || arg == "-t" || arg == "-d" || arg == "-r") && i+1 < len(args) {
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
				return nil, fmt.Errorf("open sandbox body: %w", err)
			}
			defer file.Close()
			info, err := file.Stat()
			if err != nil || !info.Mode().IsRegular() {
				return nil, errors.New("body must be a regular file")
			}
			input = file
		}
		const maxBodySize = 16 * 1024
		body, err := io.ReadAll(io.LimitReader(input, maxBodySize+1))
		if err != nil {
			return nil, fmt.Errorf("read sandbox body: %w", err)
		}
		if len(body) > maxBodySize {
			return nil, errors.New("body exceeds 16 KiB")
		}
		converted = append(converted, valueFlag, string(body))
	}
	return converted, nil
}

func (s Service) call(tool string, args []string) error {
	address, token := os.Getenv(s.EndpointEnv()), os.Getenv(s.EndpointEnv()+"_TOKEN")
	if address == "" || token == "" {
		return fmt.Errorf("bridge/%s is unavailable, check the recipe and start with kplr run", s)
	}
	conn, err := net.DialTimeout("tcp4", address, 5*time.Second)
	if err != nil {
		return fmt.Errorf("connect to repository bridge: %w", err)
	}
	defer conn.Close()
	if err := json.NewEncoder(conn).Encode(request{Token: token, Tool: tool, Args: args}); err != nil {
		return fmt.Errorf("send repository bridge request: %w", err)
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
		return fmt.Errorf("read repository bridge response: %w", err)
	}
	if status != "ok\n" {
		io.Copy(os.Stderr, input)
		return errors.New(strings.TrimSpace(status))
	}
	if _, err := io.Copy(os.Stdout, input); err != nil {
		return fmt.Errorf("read repository bridge output: %w", err)
	}
	return nil
}
