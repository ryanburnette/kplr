package cli

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/ryanburnette/kplr/internal/skills"
)

func TestSkillsSelectWritableAndRemove(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	catalog, err := skills.Catalog()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	manifest := filepath.Join(root, ".kplr", "config.json")
	for _, directory := range []string{filepath.Join(catalog, "example"), filepath.Dir(manifest)} {
		if err := os.MkdirAll(directory, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(catalog, "example", "SKILL.md"), []byte("# Example"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifest, []byte(`{"version":4,"shell":"zsh"}`), 0600); err != nil {
		t.Fatal(err)
	}
	var selected []skills.Selection
	for _, step := range []struct {
		args   []string
		count  int
		access string
	}{
		{[]string{"add", "example"}, 1, ""},
		{[]string{"add", "--access", "rw", "example"}, 1, "rw"},
		{[]string{"remove", "example"}, 0, ""},
	} {
		if err := skillsCommand(root, selected, step.args, io.Discard); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(manifest)
		if err != nil {
			t.Fatal(err)
		}
		var saved struct {
			Skills []skills.Selection
			Shell  string
		}
		if err := json.Unmarshal(data, &saved); err != nil {
			t.Fatal(err)
		}
		if saved.Shell != "zsh" || len(saved.Skills) != step.count || (step.count > 0 && saved.Skills[0].Access != step.access) {
			t.Fatalf("unexpected recipe after %v: %+v", step.args, saved)
		}
		selected = saved.Skills
	}
}
