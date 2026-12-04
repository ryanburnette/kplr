package skills

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

const Target = "/home/sandbox/.agents/skills/"

var namePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

type Selection struct {
	Name   string `json:"name"`
	Access string `json:"access,omitempty"`
}

func (s Selection) ReadOnly() bool { return s.Access != "rw" }

func Validate(skills []Selection) error {
	seen := make(map[string]bool)
	for _, skill := range skills {
		if !ValidName(skill.Name) || seen[skill.Name] {
			return fmt.Errorf("invalid or duplicate skill name %q", skill.Name)
		}
		if skill.Access != "" && skill.Access != "ro" && skill.Access != "rw" {
			return fmt.Errorf("skill %q requires ro or rw access", skill.Name)
		}
		seen[skill.Name] = true
	}
	return nil
}

func Source(catalog, name string) (string, error) {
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

func Catalog() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("locate host skill catalog: %w", err)
	}
	return filepath.Join(home, ".agents", "skills"), nil
}

func ValidName(name string) bool { return namePattern.MatchString(name) }
