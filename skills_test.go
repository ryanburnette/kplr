package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestSkillsSelectWritableAndRemove(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	catalog, err := skillCatalog()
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
	var selected []skillSelection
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
			Skills []skillSelection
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

func TestSkillOverlayResolvesSourceAndAccess(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "installed skill")
	if err := os.Mkdir(source, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "SKILL.md"), []byte("# Example"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"default-access", "editable"} {
		if err := os.Symlink(source, filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	location := filepath.Join(root, "overlay.json")
	if err := writeSkillOverlay(location, root, []skillSelection{{Name: "default-access"}, {Name: "editable", Access: "rw"}}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(location)
	if err != nil {
		t.Fatal(err)
	}
	var overlay struct {
		Services map[string]struct {
			Volumes []struct {
				Source   string
				ReadOnly bool `json:"read_only"`
			}
		}
	}
	if err := json.Unmarshal(data, &overlay); err != nil {
		t.Fatal(err)
	}
	volumes := overlay.Services["sandbox"].Volumes
	canonical, err := filepath.EvalSymlinks(source)
	if err != nil {
		t.Fatal(err)
	}
	if len(volumes) != 2 || volumes[0].Source != canonical || !volumes[0].ReadOnly || volumes[1].ReadOnly {
		t.Fatalf("unexpected skill mounts: %+v", volumes)
	}
}
