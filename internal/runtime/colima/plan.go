package colima

import (
	"fmt"
	"maps"
	"net"
	"slices"
	"strings"

	"github.com/ryanburnette/kplr/internal/launch"
)

func shellPlan(p *launch.Plan) string {
	var script strings.Builder
	for _, name := range p.ClearBridgeEnv {
		fmt.Fprintf(&script, "unset %s\n", name)
		if legacy := launch.LegacyEnvironmentName(name); legacy != "" {
			fmt.Fprintf(&script, "unset %s\n", legacy)
		}
	}
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'" }
	for _, name := range slices.Sorted(maps.Keys(p.Environment)) {
		fmt.Fprintf(&script, "export %s=%s\n", name, quote(p.Environment[name]))
	}
	for _, endpoint := range p.HostEndpoints {
		value := endpoint.Prefix + net.JoinHostPort(endpoint.Address, endpoint.Port) + endpoint.Suffix
		fmt.Fprintf(&script, "export %s=%s\n", endpoint.Environment, quote(value))
	}
	script.WriteString("fn_start_all_bridges() {\n:\n")
	for _, b := range p.Bridges {
		script.WriteString("fn_start_bridge")
		for _, arg := range []string{b.Worker, b.TokenEnv, b.EndpointEnv, b.Prefix, b.Suffix} {
			script.WriteString(" " + quote(arg))
		}
		script.WriteByte('\n')
		for _, name := range []string{b.TokenEnv, b.EndpointEnv} {
			if legacy := launch.LegacyEnvironmentName(name); legacy != "" {
				fmt.Fprintf(&script, "export %s=\"$%s\"\n", legacy, name)
			}
		}
	}
	script.WriteString("}\n")
	return script.String()
}
