package gwsclient

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"time"
)

func Run(_ string, args []string) error {
	var params, requestBody map[string]json.RawMessage
	var method []string
	var outputPath string
	for len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		method = append(method, args[0])
		args = args[1:]
	}
	if len(method) < 3 {
		return errors.New("usage: gws SERVICE RESOURCE [SUBRESOURCE] METHOD [--params JSON] [--json JSON] [--output FILE]")
	}
	for len(args) > 0 {
		if len(args) < 2 {
			return fmt.Errorf("missing value for GWS option %q", args[0])
		}
		var target *map[string]json.RawMessage
		switch args[0] {
		case "--params":
			target = &params
		case "--json":
			target = &requestBody
		case "--output", "-o":
			if outputPath != "" || args[1] == "" {
				return errors.New("GWS --output requires one guest file path")
			}
			outputPath = args[1]
			args = args[2:]
			continue
		default:
			return fmt.Errorf("unsupported GWS bridge option %q", args[0])
		}
		if *target != nil || json.Unmarshal([]byte(args[1]), target) != nil || *target == nil {
			return fmt.Errorf("GWS %s requires one JSON object", args[0])
		}
		args = args[2:]
	}
	endpoint, err := url.Parse(os.Getenv("KPLR_GWS_URL"))
	token := os.Getenv("KPLR_GWS_TOKEN")
	if err != nil || endpoint.Scheme != "http" || endpoint.Port() == "" || endpoint.User != nil || endpoint.Path != "" || endpoint.RawQuery != "" || endpoint.ForceQuery || endpoint.Fragment != "" || len(token) != 64 {
		return errors.New("GWS bridge is unavailable; start it with kplr run")
	}
	ip, err := netip.ParseAddr(endpoint.Hostname())
	if err != nil || !ip.Is4() || !ip.IsPrivate() {
		return errors.New("GWS bridge requires a private endpoint")
	}
	body, err := json.Marshal(struct {
		Method   string                     `json:"method"`
		Params   map[string]json.RawMessage `json:"params"`
		Body     map[string]json.RawMessage `json:"body,omitempty"`
		Download bool                       `json:"download,omitempty"`
	}{strings.Join(method, " "), params, requestBody, outputPath != ""})
	if err != nil {
		return err
	}
	endpoint.Path = "/run"
	req, err := http.NewRequest(http.MethodPost, endpoint.String(), bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{
		Timeout:       70 * time.Second,
		Transport:     &http.Transport{},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("call GWS bridge: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		message, err := io.ReadAll(io.LimitReader(res.Body, 4096))
		if err != nil {
			return fmt.Errorf("read GWS bridge error: %w", err)
		}
		return fmt.Errorf("GWS bridge (%s): %s", res.Status, strings.TrimSpace(string(message)))
	}
	if outputPath != "" {
		out, err := os.OpenFile(outputPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return fmt.Errorf("open GWS download destination: %w", err)
		}
		_, copyErr := io.Copy(out, res.Body)
		if err := errors.Join(copyErr, out.Close()); err != nil {
			return fmt.Errorf("save GWS download: %w", errors.Join(err, os.Remove(outputPath)))
		}
		return nil
	}
	_, err = io.Copy(os.Stdout, res.Body)
	return err
}
