package gws

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/ryanburnette/kplr/bridge/httpbridge"
)

type Config struct {
	Container string   `json:"container"`
	Allow     []string `json:"allow"`
}

var containerName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)
var apiMethod = regexp.MustCompile(`^[a-z][a-z0-9-]*( [a-zA-Z][a-zA-Z0-9-]*){2,}$`)
var resourceID = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)
var gmailReads = map[string][]string{
	"gmail users messages list": {"q", "maxResults", "pageToken", "labelIds", "includeSpamTrash", "fields"},
	"gmail users messages get":  {"id", "format", "metadataHeaders", "fields"},
	"gmail users threads list":  {"q", "maxResults", "pageToken", "labelIds", "includeSpamTrash", "fields"},
	"gmail users threads get":   {"id", "format", "metadataHeaders", "fields"},
}

func (c Config) Validate() error {
	if !containerName.MatchString(c.Container) || len(c.Allow) == 0 {
		return errors.New("GWS bridge requires a container name and allowed methods")
	}
	if c.allowAll() {
		return nil
	}
	for _, method := range c.Allow {
		if !validMethod(method) {
			return errors.New("GWS allow requires API method paths or a single *")
		}
	}
	return nil
}

func (c Config) allowAll() bool {
	return len(c.Allow) == 1 && c.Allow[0] == "*"
}

func validMethod(method string) bool {
	if !apiMethod.MatchString(method) {
		return false
	}
	service, _, _ := strings.Cut(method, " ")
	return !slices.Contains([]string{"auth", "config", "mcp", "schema", "help", "generate-skills", "workflow", "wf", "completion", "completions"}, service)
}

const downloadScript = `set -eu
umask 077
g_dir=$(mktemp -d "$HOME/.kplr-gws.XXXXXXXX")
trap 'rm -rf "$g_dir"' EXIT
/usr/local/bin/gws "$@" --output "$g_dir/download" >&2
cat "$g_dir/download"`

type Request struct {
	Method   string                     `json:"method"`
	Params   map[string]json.RawMessage `json:"params"`
	Body     map[string]json.RawMessage `json:"body,omitempty"`
	Download bool                       `json:"download,omitempty"`
}

func (c Config) arguments(req Request) ([]string, error) {
	if !validMethod(req.Method) || (!c.allowAll() && !slices.Contains(c.Allow, req.Method)) {
		return nil, errors.New("GWS method is not allowed")
	}
	args := append([]string{"exec", c.Container, "/usr/local/bin/gws"}, strings.Fields(req.Method)...)
	if allowed, legacy := gmailReads[req.Method]; legacy && !c.allowAll() {
		if req.Body != nil || req.Download {
			return nil, errors.New("GWS Gmail reads do not accept a request body or download option")
		}
		params, err := gmailReadParams(req.Params, allowed)
		if err != nil {
			return nil, err
		}
		req.Params = params
	}
	if req.Params != nil {
		params, err := json.Marshal(req.Params)
		if err != nil {
			return nil, err
		}
		args = append(args, "--params", string(params))
	}
	if req.Body != nil {
		body, err := json.Marshal(req.Body)
		if err != nil {
			return nil, err
		}
		args = append(args, "--json", string(body))
	}
	if req.Download {
		args = append([]string{"exec", c.Container, "/bin/sh", "-c", downloadScript, "gws-download"}, args[3:]...)
	}
	return args, nil
}

func gmailReadParams(params map[string]json.RawMessage, allowed []string) (map[string]json.RawMessage, error) {
	for key, value := range params {
		if key == "userId" && string(value) == `"me"` {
			continue
		}
		if key == "id" {
			var id string
			if json.Unmarshal(value, &id) != nil || !resourceID.MatchString(id) {
				return nil, errors.New("Invalid Gmail resource ID")
			}
		}
		if !slices.Contains(allowed, key) {
			return nil, errors.New("GWS parameter is not allowed")
		}
	}
	if params == nil {
		params = make(map[string]json.RawMessage)
	}
	params["userId"] = json.RawMessage(`"me"`)
	return params, nil
}

func (c Config) Serve(token string) error {
	if err := c.Validate(); err != nil {
		return err
	}
	if len(token) != 64 {
		return errors.New("GWS bridge requires a launch token")
	}
	executable, err := exec.LookPath("container")
	if err != nil {
		return err
	}
	return httpbridge.Serve(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			http.Error(w, "GWS bridge authorization required", http.StatusUnauthorized)
			return
		}
		if r.Method != http.MethodPost || r.URL.Path != "/run" {
			http.NotFound(w, r)
			return
		}
		var req Request
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&req) != nil || decoder.Decode(new(any)) != io.EOF {
			http.Error(w, "Invalid GWS request", http.StatusBadRequest)
			return
		}
		args, err := c.arguments(req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusForbidden)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), time.Minute)
		defer cancel()
		output, err := exec.CommandContext(ctx, executable, args...).Output()
		if err != nil {
			http.Error(w, "GWS command failed. Check the CLI and credential status in the Workspace container.", http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", http.DetectContentType(output))
		_, _ = w.Write(output)
	}))
}
