package launch

// Legacy names keep existing recipes and guest images working during upgrades.
func LegacyEnvironmentName(name string) string {
	switch name {
	case "KPLR_BRIDGE_CLIENT_CONTEXT":
		return "KPLR_GIT_BRIDGE_CONTEXT"
	case "KPLR_BRAVE_SEARCH_URL":
		return "KPLR_BRAVE_URL"
	case "KPLR_BRAVE_SEARCH_TOKEN":
		return "KPLR_BRAVE_TOKEN"
	default:
		return ""
	}
}

func AddLegacyEnvironment(env map[string]string) {
	for name, value := range env {
		if legacy := LegacyEnvironmentName(name); legacy != "" {
			env[legacy] = value
		}
	}
}
