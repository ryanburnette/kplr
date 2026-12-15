package colima

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/ryanburnette/kplr/internal/launch"
)

func TestLauncherStopsOnSetupFailure(t *testing.T) {
	bin := t.TempDir()
	for name, script := range map[string]string{
		"docker": `test "$1 $2 $3" = "--context colima compose"
echo "$4" >> "$LOG"
if test "$4" = build; then exit "$BUILD_EXIT"; fi
test "$4 $5 $6" = "run --rm sandbox"
test "$7" = "$EXPECTED"
exit 7`,
		"colima": `echo firewall >> "$LOG"
cat > /dev/null
exit "$FIREWALL_EXIT"`,
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\nset -eu\n"+script+"\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		build, firewall string
		exit            int
		log             string
	}{
		{"3", "0", 3, "build\n"},
		{"0", "4", 4, "build\nfirewall\n"},
		{"0", "0", 7, "build\nfirewall\nrun\n"},
	} {
		dir := t.TempDir()
		log := filepath.Join(t.TempDir(), "log")
		const arg = "project's command"
		plan := shellPlan(&launch.Plan{Environment: map[string]string{"EXPECTED": arg}})
		if err := os.WriteFile(filepath.Join(dir, "launch.sh"), []byte(plan), 0600); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("/bin/sh", "-c", colimaLauncher, "kplr run", "--build", arg)
		cmd.Env = []string{"PATH=" + bin + ":/usr/bin:/bin", "KPLR_RUNTIME_DIR=" + dir, "KPLR_BINARY=/usr/bin/true", "KPLR_FIREWALL_TABLE=test", "KPLR_BRIDGE_INTERFACE=br-test", "KPLR_HOST_ENDPOINT_RULES=", "LOG=" + log, "BUILD_EXIT=" + tc.build, "FIREWALL_EXIT=" + tc.firewall}
		out, err := cmd.CombinedOutput()
		if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != tc.exit {
			t.Fatalf("want exit %d: %v %s", tc.exit, err, out)
		}
		if got, err := os.ReadFile(log); err != nil || string(got) != tc.log {
			t.Fatalf("operations: %q, %v", got, err)
		}
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Fatalf("runtime directory remains: %v", err)
		}
	}
}
