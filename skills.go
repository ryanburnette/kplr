package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"text/tabwriter"
)

const skillTarget = "/home/sandbox/.agents/skills/"

var skillName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

type skillSelection struct {
	Name   string `json:"name"`
	Access string `json:"access,omitempty"`
}

type skillsConfig struct {
	Selections []skillSelection `json:"selections"`
}

func configureSkills(c skillsConfig) (component, error) {
	return c, validateSkills(c.Selections)
}

func (c skillsConfig) inspect(w io.Writer, _ string) {
	catalog, catalogErr := skillCatalog()
	for _, skill := range c.Selections {
		status := "selected rw"
		if skill.readOnly() {
			status = "selected ro"
		}
		source, err := skillSource(catalog, skill.Name)
		if catalogErr != nil || err != nil {
			fmt.Fprintf(w, "Skill\tmissing\t%q\n", skill.Name)
			continue
		}
		fmt.Fprintf(w, "Skill\t%s\t%q → %q\n", status, source, skillTarget+skill.Name)
	}
}

func (c skillsConfig) prepare(p *launchPlan) error {
	p.skills = c.Selections
	return nil
}

func (s skillSelection) readOnly() bool { return s.Access != "rw" }

func validateSkills(skills []skillSelection) error {
	seen := make(map[string]bool)
	for _, skill := range skills {
		if !skillName.MatchString(skill.Name) || seen[skill.Name] {
			return fmt.Errorf("invalid or duplicate skill name %q", skill.Name)
		}
		if skill.Access != "" && skill.Access != "ro" && skill.Access != "rw" {
			return fmt.Errorf("skill %q requires ro or rw access", skill.Name)
		}
		seen[skill.Name] = true
	}
	return nil
}

func skillSource(catalog, name string) (string, error) {
	source, err := filepath.EvalSymlinks(filepath.Join(catalog, name))
	if err != nil {
		return "", err
	}
	info, err := os.Stat(filepath.Join(source, "SKILL.md"))
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("SKILL.md is not a regular file")
	}
	return source, nil
}

func skillCatalog() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("locate host skill catalog: %w", err)
	}
	return filepath.Join(home, ".agents", "skills"), nil
}

func listSkills(output io.Writer, catalog string, selected []skillSelection, filter string) error {
	entries, err := os.ReadDir(catalog)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read host skill catalog: %w", err)
	}
	states := make(map[string]string)
	for _, entry := range entries {
		if name := entry.Name(); skillName.MatchString(name) {
			if _, err := skillSource(catalog, name); err == nil {
				states[name] = "available"
			}
		}
	}
	for _, skill := range selected {
		switch {
		case states[skill.Name] == "":
			states[skill.Name] = "missing"
		case skill.readOnly():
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
	w := tabwriter.NewWriter(output, 0, 0, 3, ' ', 0)
	fmt.Fprintf(w, "Host skills in %s\nSKILL\tSTATUS\n", catalog)
	for _, name := range names {
		fmt.Fprintf(w, "%s\t%s\n", name, states[name])
	}
	return w.Flush()
}

func skillsCommand(root string, selected []skillSelection, args []string, output io.Writer) error {
	catalog, err := skillCatalog()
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
		entry := skillSelection{Name: name, Access: access}
		if err := validateSkills([]skillSelection{entry}); err != nil {
			return err
		}
		index := slices.IndexFunc(updated, func(s skillSelection) bool { return s.Name == name })
		if args[0] == "remove" {
			if index >= 0 {
				updated = slices.Delete(updated, index, index+1)
			}
			continue
		}
		if _, err := skillSource(catalog, name); err != nil {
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

func saveSkills(root string, selected []skillSelection) error {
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

func writeSkillOverlay(location, catalog string, selected []skillSelection) error {
	type volume struct {
		Type     string          `json:"type"`
		Source   string          `json:"source"`
		Target   string          `json:"target"`
		ReadOnly bool            `json:"read_only"`
		Bind     map[string]bool `json:"bind"`
	}
	volumes := make([]volume, 0, len(selected))
	for _, skill := range selected {
		source, err := skillSource(catalog, skill.Name)
		if err != nil {
			return fmt.Errorf("selected skill %q is unavailable: %w", skill.Name, err)
		}
		volumes = append(volumes, volume{
			Type: "bind", Source: strings.ReplaceAll(source, "$", "$$"),
			Target: skillTarget + skill.Name, ReadOnly: skill.readOnly(),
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
func skillComposeFiles(root, runtimeDir string, dockerFiles []string, selected []skillSelection) (string, error) {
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
	catalog, err := skillCatalog()
	if err != nil {
		return "", err
	}
	overlay := filepath.Join(runtimeDir, "skills.compose.json")
	if err := writeSkillOverlay(overlay, catalog, selected); err != nil {
		return "", err
	}
	return strings.Join(append(files, overlay), "|"), nil
}

func updateSkillSelections(manifest map[string]json.RawMessage, selected []skillSelection) error {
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
