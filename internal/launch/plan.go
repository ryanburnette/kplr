package launch

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/ryanburnette/kplr/internal/skills"
)

type Plan struct {
	Root, Directory, Binary string
	Environment             map[string]string
	Skills                  []skills.Selection
	Bridges                 []BridgeWorker
	HostEndpoints           []HostEndpoint
	ClearBridgeEnv          []string
	RelaysHostBridges       bool
}

type BridgeWorker struct {
	Worker, TokenEnv, EndpointEnv, Prefix, Suffix string
}

type HostEndpoint struct {
	Address, Port               string
	Environment, Prefix, Suffix string
}

func FileStatus(root, file string) string {
	info, err := os.Stat(filepath.Join(root, file))
	if err == nil && info.Mode().IsRegular() {
		return "present"
	}
	if errors.Is(err, os.ErrNotExist) {
		return "missing"
	}
	return "unavailable"
}

type WorkloadExit struct{ Code int }

func (e WorkloadExit) Error() string {
	return fmt.Sprintf("workload exited with status %d", e.Code)
}
