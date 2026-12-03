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

func (b bridge) teaAPI(args []string) (string, []string, error) {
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
				return "", nil, errors.New("Tea API data must be inline JSON")
			}
		case strings.HasPrefix(arg, "/repos/") && endpoint == "":
			endpoint = arg
		default:
			return "", nil, fmt.Errorf("unsupported Tea API argument %q", arg)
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
		return "", nil, errors.New("unsupported Tea API method")
	}
	parsed, err := url.ParseRequestURI(endpoint)
	if err != nil || parsed.IsAbs() || parsed.Host != "" ||
		path.Clean(parsed.Path) != parsed.Path ||
		strings.ContainsAny(parsed.Path, "%\\{}?#") ||
		strings.IndexFunc(parsed.Path, unicode.IsControl) >= 0 ||
		strings.ContainsAny(parsed.RawQuery, "{}") {
		return "", nil, errors.New("Tea API requires a canonical /repos/owner/repo endpoint")
	}
	parts := strings.SplitN(parsed.Path, "/", 5)
	if len(parts) < 4 {
		return "", nil, errors.New("Tea API endpoint is missing the repository")
	}
	slug := parts[2] + "/" + parts[3]
	prefix := "/repos/" + slug
	if escaped := parsed.EscapedPath(); escaped != prefix && !strings.HasPrefix(escaped, prefix+"/") {
		return "", nil, errors.New("Tea API requires an unescaped repository prefix")
	}
	repository, err := b.selectRepository("gitea", slug)
	if err != nil {
		return "", nil, err
	}
	if err := repository.allows(RepoAPI); err != nil {
		return "", nil, err
	}
	command := []string{"api", "--login", repository.Host, "--method", method}
	if body != "" {
		command = append(command, "--data="+body)
	}
	return "tea", append(command, "https://"+repository.Host+"/api/v1"+endpoint), nil
}
