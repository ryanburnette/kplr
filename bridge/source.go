package bridge

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// The client is a standalone build with only standard-library dependencies.
const clientModule = "module github.com/ryanburnette/kplr\n\ngo 1.27.1\n"

//go:embed git/*.go basecamp/client/*.go client/main.go
var bridgeSources embed.FS

func WriteBuildContext(contextDir string) error {
	if err := os.MkdirAll(contextDir, 0700); err != nil {
		return fmt.Errorf("create bridge build context: %w", err)
	}
	if err := os.WriteFile(filepath.Join(contextDir, "go.mod"), []byte(clientModule), 0600); err != nil {
		return fmt.Errorf("write bridge module: %w", err)
	}
	return fs.WalkDir(bridgeSources, ".", func(source string, entry fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("read bundled bridge source: %w", err)
		}
		if entry.IsDir() {
			return nil
		}
		target := filepath.Join("bridge", source)
		if source == "client/main.go" {
			target = "main.go"
		}
		file := filepath.Join(contextDir, target)
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			return fmt.Errorf("create bridge build context: %w", err)
		}
		data, err := bridgeSources.ReadFile(source)
		if err != nil {
			return fmt.Errorf("read bundled bridge source %s: %w", source, err)
		}
		if err := os.WriteFile(file, data, 0600); err != nil {
			return fmt.Errorf("write bridge build context %s: %w", target, err)
		}
		return nil
	})
}
