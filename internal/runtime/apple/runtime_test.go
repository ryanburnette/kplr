package apple

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ryanburnette/kplr/internal/launch"
)

func TestProjectMounts(t *testing.T) {
	p := &launch.Plan{Root: t.TempDir()}
	c := Config{Mounts: []Mount{{Source: ".", Target: "/workspace", Access: "rw"}}, LocalMounts: "local.json"}
	local := filepath.Join(p.Root, c.LocalMounts)
	if err := os.WriteFile(local, []byte(`[{"source":".","target":"/inputs","access":"ro"}]`), 0600); err != nil {
		t.Fatal(err)
	}
	args, err := c.mountArgs(t.Context(), "", p)
	if err != nil {
		t.Fatal(err)
	}
	base := "type=bind,source=" + p.Root + ",target="
	if !slices.Equal(args, []string{"--mount", base + "/workspace", "--mount", base + "/inputs,readonly"}) {
		t.Fatalf("mount args: %q", args)
	}
	for _, target := range []string{"/", "/run", "/run/kplr", "/run/kplr/ready", "/other/../inputs"} {
		c.Mounts[0].Target = target
		if _, err := c.mountArgs(t.Context(), "", p); err == nil || !strings.Contains(err.Error(), "duplicate or reserved") {
			t.Errorf("target %q: %v", target, err)
		}
	}
}

func TestBuildContext(t *testing.T) {
	root, input := t.TempDir(), t.TempDir()
	for path, contents := range map[string]string{
		filepath.Join(root, "Dockerfile"): "FROM scratch\n",
		filepath.Join(root, "selected"):   "included",
		filepath.Join(root, "other"):      "excluded",
		filepath.Join(input, "launcher"):  "agent",
	} {
		if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	c := Config{Image: "example", Dockerfile: "Dockerfile", BuildFiles: []string{"selected"}, BuildInputs: map[string]string{"agent": "CONTEXT"}}
	p := &launch.Plan{Root: root, Directory: t.TempDir()}
	if err := c.build(t.Context(), "/usr/bin/true", p); err == nil || !strings.Contains(err.Error(), "CONTEXT") {
		t.Fatalf("missing build input: %v", err)
	}
	p.Directory = t.TempDir()
	p.Environment = map[string]string{"CONTEXT": input}
	if err := c.build(t.Context(), "/usr/bin/true", p); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(p.Directory, "build")
	for name, want := range map[string]string{"selected": "included", ".kplr-build/agent/launcher": "agent", "Dockerfile": "FROM scratch AS agent\nCOPY .kplr-build/agent/ /\nFROM scratch\n"} {
		if got, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(got) != want {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "other")); !os.IsNotExist(err) {
		t.Fatalf("unexpected build input: %v", err)
	}
}

func TestLaunchLifecycle(t *testing.T) {
	const stub = `#!/bin/sh
set -eu
echo "$1 $2" >> "$LOG"
case "$1 $2" in
   "system status") ;;
   "network create") ;;
   "network inspect") echo "$NETWORK" ;;
   "run --name") exit 7 ;;
   "delete --force" | "network delete") ;;
   *) exit 99 ;;
esac
`
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "container"), []byte(stub), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Setenv("KPLR_APPLE_INSTANCE", "test")
	c := Config{Image: "example", Command: []string{"test"}}
	for _, valid := range []bool{false, true} {
		p := &launch.Plan{Root: t.TempDir(), Directory: t.TempDir()}
		log := filepath.Join(p.Root, "log")
		t.Setenv("LOG", log)
		t.Setenv("NETWORK", "[]")
		want := "system status\nnetwork create\nnetwork inspect\n"
		if valid {
			t.Setenv("NETWORK", `[{"status":{"ipv4Gateway":"192.168.1.1"}}]`)
			want += "run --name\ndelete --force\n"
		}
		err := c.Launch(p, nil)
		if valid {
			var exit launch.WorkloadExit
			if !errors.As(err, &exit) || exit.Code != 7 {
				t.Fatalf("workload exit: %v", err)
			}
		} else if err == nil || !strings.Contains(err.Error(), "single launch network") {
			t.Fatalf("invalid network: %v", err)
		}
		if got, err := os.ReadFile(log); err != nil || string(got) != want+"network delete\n" {
			t.Fatalf("lifecycle: %q, %v", got, err)
		}
	}
}

func TestFirewallScopesBridgeException(t *testing.T) {
	const gateway = "192.168.1.1"
	const exception = "ip daddr " + gateway + " tcp dport 4321 accept"
	if strings.Contains(appleFirewall(gateway, nil), exception) {
		t.Fatal("unrequested bridge exception")
	}
	rules := appleFirewall(gateway, []appleRelay{{port: "4321"}})
	_, after, found := strings.Cut(rules, exception)
	if !found || !strings.Contains(after, "192.168.0.0/16") || !strings.Contains(after, "counter drop") {
		t.Fatalf("missing scoped exception before private network block:\n%s", rules)
	}
}
