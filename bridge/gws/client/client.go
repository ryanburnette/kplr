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
	if len(args) != 4 && (len(args) != 6 || args[4] != "--params") {
		return errors.New("usage: gws gmail users messages|threads list|get [--params JSON]")
	}
	var params map[string]json.RawMessage
	if len(args) == 6 {
		if err := json.Unmarshal([]byte(args[5]), &params); err != nil {
			return errors.New("GWS --params requires a JSON object")
		}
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
		Method string                     `json:"method"`
		Params map[string]json.RawMessage `json:"params"`
	}{strings.Join(args[:4], " "), params})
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
	_, err = io.Copy(os.Stdout, res.Body)
	return err
}
