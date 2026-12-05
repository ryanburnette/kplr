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
var resourceID = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)
var methods = map[string][]string{
	"gmail users messages list": {"q", "maxResults", "pageToken", "labelIds", "includeSpamTrash", "fields"},
	"gmail users messages get":  {"id", "format", "metadataHeaders", "fields"},
	"gmail users threads list":  {"q", "maxResults", "pageToken", "labelIds", "includeSpamTrash", "fields"},
	"gmail users threads get":   {"id", "format", "metadataHeaders", "fields"},
}

func (c Config) Validate() error {
	if !containerName.MatchString(c.Container) || len(c.Allow) == 0 {
		return errors.New("GWS bridge requires a container name and allowed methods")
	}
	for _, method := range c.Allow {
		if _, ok := methods[method]; !ok {
			return errors.New("GWS bridge supports Gmail message and thread list and get")
		}
	}
	return nil
}

type Request struct {
	Method string                     `json:"method"`
	Params map[string]json.RawMessage `json:"params"`
}

func (c Config) arguments(req Request) ([]string, error) {
	if !slices.Contains(c.Allow, req.Method) {
		return nil, errors.New("GWS method is not allowed")
	}
	for key, value := range req.Params {
		if key == "userId" && string(value) == `"me"` {
			continue
		}
		if key == "id" {
			var id string
			if json.Unmarshal(value, &id) != nil || !resourceID.MatchString(id) {
				return nil, errors.New("Invalid Gmail resource ID")
			}
		}
		if !slices.Contains(methods[req.Method], key) {
			return nil, errors.New("GWS parameter is not allowed")
		}
	}
	if req.Params == nil {
		req.Params = make(map[string]json.RawMessage)
	}
	req.Params["userId"] = json.RawMessage(`"me"`)
	params, err := json.Marshal(req.Params)
	if err != nil {
		return nil, err
	}
	args := append([]string{"exec", c.Container, "/usr/local/bin/gws"}, strings.Fields(req.Method)...)
	return append(args, "--params", string(params)), nil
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
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(output)
	}))
}
