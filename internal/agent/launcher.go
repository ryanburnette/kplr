package agent

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
)

//go:embed codex.sh
var codexScript []byte

// WriteLauncher creates the build context consumed by the runtime.
func WriteLauncher(runtimeDir, slot string, script []byte, legacyName string) (string, error) {
	directory := filepath.Join(runtimeDir, "agent-"+slot)
	if err := os.Mkdir(directory, 0700); err != nil {
		return "", fmt.Errorf("create agent launcher context: %w", err)
	}
	if err := os.WriteFile(filepath.Join(directory, "launcher"), script, 0600); err != nil {
		return "", fmt.Errorf("write agent launcher: %w", err)
	}
	if legacyName != "" {
		if err := os.WriteFile(filepath.Join(directory, legacyName), script, 0600); err != nil {
			return "", fmt.Errorf("write compatibility launcher: %w", err)
		}
	}
	return directory, nil
}

func WriteCodexLauncher(runtimeDir string) (string, error) {
	return WriteLauncher(runtimeDir, "default", codexScript, "codex")
}

//go:embed opencode.sh
var openCodeScript []byte

func WriteOpenCodeLauncher(runtimeDir string) (string, error) {
	return WriteLauncher(runtimeDir, "opencode", openCodeScript, "")
}

//go:embed pi.sh
var piScript []byte

func WritePiLauncher(runtimeDir string) (string, error) {
	return WriteLauncher(runtimeDir, "pi", piScript, "")
}
