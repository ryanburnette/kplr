package main

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

type codexVersionConfig struct{}

func configureCodexVersion(c codexVersionConfig) (component, error) { return c, nil }

func (codexVersionConfig) inspect(w *cliTable, _ string) {
	w.row("Build input", "configured", "host Codex CLI version")
}

func (codexVersionConfig) prepare(p *launchPlan) error {
	output, err := exec.Command("codex", "--version").Output()
	if err != nil {
		return fmt.Errorf("read host Codex version: %w", err)
	}
	p.environment["KPLR_CODEX_VERSION"] = strings.TrimPrefix(strings.TrimSpace(string(output)), "codex-cli ")
	return nil
}

type bridgeClientConfig struct{}

func configureBridgeClient(c bridgeClientConfig) (component, error) { return c, nil }

func (bridgeClientConfig) inspect(w *cliTable, _ string) {
	w.row("Build input", "configured", "bundled bridge client source")
}

func (bridgeClientConfig) prepare(p *launchPlan) error {
	context := filepath.Join(p.directory, "gitbridge")
	if err := writeBridgeContext(context); err != nil {
		return err
	}
	p.environment["KPLR_GIT_BRIDGE_CONTEXT"] = context
	return nil
}
