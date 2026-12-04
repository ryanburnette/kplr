package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ryanburnette/kplr/internal/launch"
	"github.com/ryanburnette/kplr/internal/skills"
	"github.com/ryanburnette/kplr/internal/terminal"
)

type skillsConfig struct {
	Selections []skills.Selection `json:"selections"`
}

func configureSkills(c skillsConfig) (component, error) {
	return c, skills.Validate(c.Selections)
}

func (c skillsConfig) Inspect(w *terminal.Table, _ string) {
	catalog, catalogErr := skills.Catalog()
	for _, skill := range c.Selections {
		status := "selected rw"
		if skill.ReadOnly() {
			status = "selected ro"
		}
		source, err := skills.Source(catalog, skill.Name)
		if catalogErr != nil || err != nil {
			w.AddRow("Skill", "missing", fmt.Sprintf("%q", skill.Name))
			continue
		}
		w.AddRow("Skill", status, fmt.Sprintf("%q → %q", source, skills.Target+skill.Name))
	}
}

func (c skillsConfig) Prepare(p *launch.Plan) error {
	p.Skills = c.Selections
	return nil
}

func listSkills(output io.Writer, catalog string, selected []skills.Selection, filter string) error {
	entries, err := os.ReadDir(catalog)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read host skill catalog: %w", err)
	}
	states := make(map[string]string)
	for _, entry := range entries {
		if name := entry.Name(); skills.ValidName(name) {
			if _, err := skills.Source(catalog, name); err == nil {
				states[name] = "available"
			}
		}
	}
	for _, skill := range selected {
		switch {
		case states[skill.Name] == "":
			states[skill.Name] = "missing"
		case skill.ReadOnly():
			states[skill.Name] = "selected ro"
		default:
			states[skill.Name] = "selected rw"
		}
	}
	var names []string
	for name := range states {
		if strings.Contains(strings.ToLower(name), strings.ToLower(filter)) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	w := new(terminal.Table)
	for _, name := range names {
		w.AddRow(name, states[name])
	}
	return w.Write(output, "skills", catalog, "SKILL", "STATUS")
}

func skillsCommand(root string, selected []skills.Selection, args []string, output io.Writer) error {
	catalog, err := skills.Catalog()
	if err != nil {
		return err
	}
	if len(args) == 0 {
		return listSkills(output, catalog, selected, "")
	}
	switch args[0] {
	case "list":
		if len(args) > 2 {
			return errors.New("usage: kplr skills list [filter]")
		}
		filter := ""
		if len(args) == 2 {
			filter = args[1]
		}
		return listSkills(output, catalog, selected, filter)
	case "add", "remove":
	default:
		return errors.New("usage: kplr skills [list [filter] | add [--access ro|rw] name... | remove name...]")
	}

	flags := flag.NewFlagSet("kplr skills "+args[0], flag.ContinueOnError)
	flags.SetOutput(output)
	access := ""
	if args[0] == "add" {
		flags.StringVar(&access, "access", "ro", "mount access: ro or rw")
	}
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() == 0 {
		return errors.New("provide at least one skill name")
	}
	updated := slices.Clone(selected)
	for _, name := range flags.Args() {
		entry := skills.Selection{Name: name, Access: access}
		if err := skills.Validate([]skills.Selection{entry}); err != nil {
			return err
		}
		index := slices.IndexFunc(updated, func(s skills.Selection) bool { return s.Name == name })
		if args[0] == "remove" {
			if index >= 0 {
				updated = slices.Delete(updated, index, index+1)
			}
			continue
		}
		if _, err := skills.Source(catalog, name); err != nil {
			return fmt.Errorf("skill %q is unavailable: %w", name, err)
		}
		if access == "ro" {
			entry.Access = ""
		}
		if index >= 0 {
			updated[index] = entry
		} else {
			updated = append(updated, entry)
		}
	}
	if slices.Equal(updated, selected) {
		return nil
	}
	if err := saveSkills(root, updated); err != nil {
		return err
	}
	return listSkills(output, catalog, updated, "")
}

func saveSkills(root string, selected []skills.Selection) error {
	path := filepath.Join(root, ".kplr", "config.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var manifest map[string]json.RawMessage
	if err := json.Unmarshal(data, &manifest); err != nil {
		return err
	}
	if err := updateSkillSelections(manifest, selected); err != nil {
		return err
	}
	data, err = json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".skills-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	info, err := os.Stat(path)
	if err == nil {
		err = file.Chmod(info.Mode().Perm())
	}
	if err == nil {
		_, err = file.Write(append(data, '\n'))
	}
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(file.Name(), path)
}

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

func updateSkillSelections(manifest map[string]json.RawMessage, selected []skills.Selection) error {
	var version int
	if err := json.Unmarshal(manifest["version"], &version); err != nil {
		return fmt.Errorf("read manifest version: %w", err)
	}
	if version == 4 {
		data, err := json.Marshal(selected)
		if err != nil {
			return err
		}
		manifest["skills"] = data
		return nil
	}
	var components map[string]json.RawMessage
	if err := json.Unmarshal(manifest["components"], &components); err != nil {
		return fmt.Errorf("read manifest components: %w", err)
	}
	if components == nil {
		return errors.New("manifest requires components")
	}
	name := "skills"
	found := false
	for instance, raw := range components {
		var spec componentSpec
		if err := json.Unmarshal(raw, &spec); err != nil {
			return err
		}
		if spec.Type == "mount/host-skills" {
			name, found = instance, true
			break
		}
	}
	if !found {
		for suffix := 2; components[name] != nil; suffix++ {
			name = fmt.Sprintf("skills-%d", suffix)
		}
	}
	settings, err := json.Marshal(skillsConfig{Selections: selected})
	if err != nil {
		return err
	}
	components[name], err = json.Marshal(componentSpec{Type: "mount/host-skills", Config: settings})
	if err != nil {
		return err
	}
	manifest["components"], err = json.Marshal(components)
	return err
}
