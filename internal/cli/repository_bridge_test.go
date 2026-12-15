package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ryanburnette/kplr/internal/launch"
)

func TestRepositoryComponents(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".kplr"), 0700); err != nil {
		t.Fatal(err)
	}
	const runtime = `"runtime":{"type":"runtime/colima-compose","config":{"firewall":{"firewall_table":"test","bridge_interface":"br-test"}}}`
	const git = `,"transport":{"type":"bridge/git","config":{"repositories":[{"forge":"github","host":"github.com","repo":"owner/project","ssh_port":22,"allow":["fetch"]}]}}`
	const gh = `,"github":{"type":"bridge/gh","config":{"repositories":[{"host":"github.com","repo":"owner/project","allow":["pr_read"]}]}}`
	const tea = `,"gitea":{"type":"bridge/tea","config":{"repositories":[{"host":"git.example.org","repo":"owner/other","allow":["issue_read"]}]}}`
	legacy := strings.Replace(git, `"fetch"`, `"fetch","pr_read"`, 1)
	for _, tc := range []struct {
		config, wantErr string
		services        []string
	}{
		{gh, "", []string{"GH"}}, {tea, "", []string{"TEA"}}, {git + gh + tea, "", []string{"GIT", "GH", "TEA"}},
		{legacy + tea, "", []string{"GIT", "TEA"}}, {legacy + gh, "move all github", nil},
		{strings.Replace(gh, "pr_read", "fetch", 1), "requires bridge/git", nil},
		{strings.Replace(tea, "issue_read", "push", 1), "requires bridge/git", nil},
		{strings.Replace(gh, "github.com", "other.org", 1), "requires github.com", nil},
		{strings.Replace(tea, "git.example.org", "github.com", 1), "requires a gitea", nil},
	} {
		data := `{"version":5,"components":{` + runtime + tc.config + `}}`
		if err := os.WriteFile(filepath.Join(root, ".kplr", "config.json"), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		var out strings.Builder
		err := run([]string{"-C", root, "inspect"}, &out)
		if tc.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("%s: want %s got %v", data, tc.wantErr, err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(tc.config, legacy) && !strings.Contains(out.String(), "legacy gh access") {
			t.Error(out.String())
		}
		project, err := readRecipe(root)
		if err != nil {
			t.Fatal(err)
		}
		plan := &launch.Plan{Environment: map[string]string{}}
		workers := map[string]string{}
		for _, c := range project.components {
			if worker, ok := c.component.(workerComponent); ok {
				if err := worker.Prepare(plan); err != nil {
					t.Fatal(err)
				}
			}
		}
		for _, w := range plan.Bridges {
			workers[w.EndpointEnv] = w.TokenEnv
		}
		if len(workers) != len(tc.services) {
			t.Fatalf("workers: %v", plan.Bridges)
		}
		for _, s := range tc.services {
			prefix := "KPLR_" + s
			if workers[prefix+"_BRIDGE"] != prefix+"_BRIDGE_TOKEN" || plan.Environment[prefix+"_REPOSITORIES"] == "" {
				t.Errorf("missing %s worker or policy", s)
			}
			if !strings.Contains(strings.ToLower(out.String()), strings.ToLower(s)+" bridge") {
				t.Error(out.String())
			}
		}
	}
}
