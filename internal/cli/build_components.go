package cli

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/ryanburnette/kplr/bridge"
	"github.com/ryanburnette/kplr/internal/launch"
	"github.com/ryanburnette/kplr/internal/terminal"
)

type codexVersionConfig struct{}

func configureCodexVersion(c codexVersionConfig) (component, error) { return c, nil }

func (codexVersionConfig) Inspect(w *terminal.Table, _ string) {
	w.AddRow("Build input", "configured", "host Codex CLI version")
}

func (codexVersionConfig) Prepare(p *launch.Plan) error {
	output, err := exec.Command("codex", "--version").Output()
	if err != nil {
		return fmt.Errorf("read host Codex version: %w", err)
	}
	p.Environment["KPLR_CODEX_VERSION"] = strings.TrimPrefix(strings.TrimSpace(string(output)), "codex-cli ")
	return nil
}

type bridgeClientConfig struct{ bridge.ClientConfig }

func configureBridgeClient(c bridgeClientConfig) (component, error) { return c, c.Validate() }

func (c bridgeClientConfig) Inspect(w *terminal.Table, _ string) {
	w.AddRow("Build input", "configured", "bridge commands: "+strings.Join(c.CommandNames(), ", "))
}

func (c bridgeClientConfig) Prepare(p *launch.Plan) error {
	context := filepath.Join(p.Directory, "bridge-client")
	if err := c.WriteBuildContext(context, p.Root); err != nil {
		return err
	}
	p.Environment["KPLR_BRIDGE_CLIENT_CONTEXT"] = context
	return nil
}
