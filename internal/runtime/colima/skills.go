package colima

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ryanburnette/kplr/internal/skills"
)

func writeSkillOverlay(location, catalog string, selected []skills.Selection) error {
	type volume struct {
		Type     string          `json:"type"`
		Source   string          `json:"source"`
		Target   string          `json:"target"`
		ReadOnly bool            `json:"read_only"`
		Bind     map[string]bool `json:"bind"`
	}
	volumes := make([]volume, 0, len(selected))
	for _, skill := range selected {
		source, err := skills.Source(catalog, skill.Name)
		if err != nil {
			return fmt.Errorf("selected skill %q is unavailable: %w", skill.Name, err)
		}
		volumes = append(volumes, volume{
			Type: "bind", Source: strings.ReplaceAll(source, "$", "$$"),
			Target: skills.Target + skill.Name, ReadOnly: skill.ReadOnly(),
			Bind: map[string]bool{"create_host_path": false},
		})
	}
	config := map[string]any{"services": map[string]any{"sandbox": map[string]any{"volumes": volumes}}}
	data, err := json.Marshal(config)
	if err != nil {
		return err
	}
	return os.WriteFile(location, data, 0600)
}

// skillComposeFiles appends the kplr-generated mounts to the recipe's Compose files.
func skillComposeFiles(root, runtimeDir string, dockerFiles []string, selected []skills.Selection) (string, error) {
	if len(selected) == 0 {
		return "", nil
	}
	var files []string
	for _, name := range dockerFiles {
		if ext := filepath.Ext(name); ext != ".yaml" && ext != ".yml" && ext != ".json" {
			continue
		}
		file := filepath.Join(root, name)
		if strings.Contains(file, "|") {
			return "", fmt.Errorf("unsupported Compose filename %q", file)
		}
		if _, err := os.Stat(file); err != nil {
			optional := strings.HasSuffix(name, ".override.yaml") || strings.HasSuffix(name, ".override.yml")
			if optional && errors.Is(err, os.ErrNotExist) {
				continue
			}
			return "", fmt.Errorf("read Compose file: %w", err)
		}
		files = append(files, file)
	}
	if len(files) == 0 {
		return "", errors.New("selecting skills requires a Compose file in docker_files")
	}
	catalog, err := skills.Catalog()
	if err != nil {
		return "", err
	}
	overlay := filepath.Join(runtimeDir, "skills.compose.json")
	if err := writeSkillOverlay(overlay, catalog, selected); err != nil {
		return "", err
	}
	return strings.Join(append(files, overlay), "|"), nil
}
