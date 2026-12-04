package hostsecret

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Read invokes the configured host executable with a secret name.
func Read(ctx context.Context, executable, name string) (string, error) {
	if executable == "" {
		executable = "~/bin/secret"
	}
	if strings.HasPrefix(executable, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		executable = filepath.Join(home, strings.TrimPrefix(executable, "~/"))
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, executable, name).Output()
	value := strings.TrimSpace(string(output))
	if err != nil || value == "" || strings.ContainsAny(value, " \t\r\n") {
		return "", errors.New("host secret unavailable")
	}
	return value, nil
}
