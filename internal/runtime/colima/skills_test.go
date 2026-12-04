package colima

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/ryanburnette/kplr/internal/skills"
)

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
	if err := writeSkillOverlay(location, root, []skills.Selection{{Name: "default-access"}, {Name: "editable", Access: "rw"}}); err != nil {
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
