package gitbridge

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path"
	"strings"
	"unicode"
)

func (b bridge) repoAPI(tool string, args []string) (string, []string, string, error) {
	var endpoint, method, body string
	for len(args) != 0 {
		arg := args[0]
		args = args[1:]
		switch {
		case (arg == "-X" || arg == "--method") && len(args) != 0 && method == "":
			method, args = args[0], args[1:]
		case (arg == "-d" || arg == "--data") && len(args) != 0 && body == "":
			body, args = args[0], args[1:]
			if !json.Valid([]byte(body)) {
				return "", nil, "", errors.New("Repository API data must be inline JSON")
			}
		case endpoint == "" && (strings.HasPrefix(arg, "/repos/") || tool == "gh" && strings.HasPrefix(arg, "repos/")):
			endpoint = "/" + strings.TrimPrefix(arg, "/")
		default:
			return "", nil, "", fmt.Errorf("unsupported Repository API argument %q", arg)
		}
	}
	if method == "" {
		method = "GET"
		if body != "" {
			method = "POST"
		}
	}
	switch method {
	case "GET", "POST", "PUT", "PATCH", "DELETE":
	default:
		return "", nil, "", errors.New("unsupported Repository API method")
	}
	parsed, err := url.ParseRequestURI(endpoint)
	if err != nil || parsed.IsAbs() || parsed.Host != "" ||
		path.Clean(parsed.Path) != parsed.Path ||
		strings.ContainsAny(parsed.Path, "%\\{}?#") ||
		strings.IndexFunc(parsed.Path, unicode.IsControl) >= 0 ||
		strings.ContainsAny(parsed.RawQuery, "{}") {
		return "", nil, "", errors.New("Repository API requires a canonical /repos/owner/repo endpoint")
	}
	parts := strings.SplitN(parsed.Path, "/", 5)
	if len(parts) < 4 {
		return "", nil, "", errors.New("Repository API endpoint is missing the repository")
	}
	slug := parts[2] + "/" + parts[3]
	prefix := "/repos/" + slug
	if escaped := parsed.EscapedPath(); escaped != prefix && !strings.HasPrefix(escaped, prefix+"/") {
		return "", nil, "", errors.New("Repository API requires an unescaped repository prefix")
	}
	forge := "gitea"
	if tool == "gh" {
		forge = "github"
	}
	repository, err := b.selectRepository(forge, slug)
	if err != nil {
		return "", nil, "", err
	}
	if err := repository.allows(RepoAPI); err != nil {
		if parsed.EscapedPath() != prefix+"/issues" {
			return "", nil, "", err
		}
		var operation string
		switch {
		case method == "GET" && body == "":
			operation = IssueRead
		case method == "POST" && body != "" && parsed.RawQuery == "" && !parsed.ForceQuery:
			operation = IssueWrite
		default:
			return "", nil, "", err
		}
		if err := repository.allows(operation); err != nil {
			return "", nil, "", err
		}
	}
	if tool == "gh" {
		if strings.Contains(strings.ToLower(parsed.EscapedPath()), "%2f") {
			return "", nil, "", errors.New("GitHub API path requires literal slash separators")
		}
		command := []string{"api", "--hostname", repository.Host, "--method", method}
		if body != "" {
			command = append(command, "--input", "-")
		}
		return tool, append(command, strings.TrimPrefix(endpoint, "/")), body, nil
	}
	command := []string{"api", "--login", repository.Host, "--method", method}
	if body != "" {
		command = append(command, "--data="+body)
	}
	return tool, append(command, "https://"+repository.Host+"/api/v1"+endpoint), "", nil
}
