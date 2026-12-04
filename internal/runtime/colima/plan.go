package colima

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/ryanburnette/kplr/internal/launch"
)

func shellPlan(p *launch.Plan) string {
	var script strings.Builder
	script.WriteString("unset BU_CDP_WS\n")
	for _, name := range p.ClearBridgeEnv {
		fmt.Fprintf(&script, "unset %s\n", name)
	}
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'" }
	for _, name := range slices.Sorted(maps.Keys(p.Environment)) {
		fmt.Fprintf(&script, "export %s=%s\n", name, quote(p.Environment[name]))
	}
	script.WriteString("fn_start_all_bridges() {\n:\n")
	for _, b := range p.Bridges {
		script.WriteString("fn_start_bridge")
		for _, arg := range []string{b.Worker, b.TokenEnv, b.EndpointEnv, b.Prefix, b.Suffix} {
			script.WriteString(" " + quote(arg))
		}
		script.WriteByte('\n')
	}
	script.WriteString("}\n")
	return script.String()
}
