package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/ryanburnette/kplr/bridge/gws"
	"github.com/ryanburnette/kplr/internal/launch"
	"github.com/ryanburnette/kplr/internal/terminal"
)

type gwsConfig gws.Config

func configureGWS(c gwsConfig) (component, error) {
	if err := gws.Config(c).Validate(); err != nil {
		return nil, err
	}
	return c, nil
}

func (c gwsConfig) Inspect(w *terminal.Table, _ string) {
	methods := strings.Join(c.Allow, ", ")
	if methods == "*" {
		methods = "all Workspace API methods"
	}
	w.AddRow("GWS bridge", "configured", fmt.Sprintf("%q: %s", c.Container, methods))
}

func (c gwsConfig) Prepare(p *launch.Plan) error {
	data, err := json.Marshal(c)
	if err != nil {
		return fmt.Errorf("encode GWS bridge configuration: %w", err)
	}
	p.Environment["KPLR_GWS_CONFIG"] = string(data)
	return nil
}

func serveGWS() error {
	var config gws.Config
	if err := json.Unmarshal([]byte(os.Getenv("KPLR_GWS_CONFIG")), &config); err != nil {
		return fmt.Errorf("read GWS bridge configuration: %w", err)
	}
	return config.Serve(os.Getenv("KPLR_GWS_TOKEN"))
}
