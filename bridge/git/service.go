package gitbridge

import (
	"fmt"
	"strings"
)

// Service is selected by the host at registration, never by a guest request.
type Service string

const (
	Git Service = "git"
	GH  Service = "gh"
	Tea Service = "tea"
)

func (s Service) EndpointEnv() string { return "KPLR_" + strings.ToUpper(string(s)) + "_BRIDGE" }
func (s Service) PolicyEnv() string   { return "KPLR_" + strings.ToUpper(string(s)) + "_REPOSITORIES" }

func (s Service) Forge() string {
	switch s {
	case GH:
		return "github"
	case Tea:
		return "gitea"
	}
	return ""
}

// LegacyService identifies grants made through the original combined bridge.
func (r Repository) LegacyService() Service {
	for _, op := range r.Allow {
		if op != Fetch && op != Push {
			if r.Forge == "github" {
				return GH
			}
			return Tea
		}
	}
	return ""
}

func (s Service) Validate(repos []Repository) error {
	if s != Git && s != GH && s != Tea {
		return fmt.Errorf("unknown repository service %q", s)
	}
	for _, r := range repos {
		if s == Git {
			continue
		}
		if r.Forge != s.Forge() || r.SSHPort != 0 || s == Tea && r.Host == "github.com" {
			return fmt.Errorf("bridge/%s requires a %s repository without an SSH port", s, s.Forge())
		}
		for _, op := range r.Allow {
			if op == Fetch || op == Push {
				return fmt.Errorf("%s requires bridge/git", op)
			}
		}
	}
	return validateRepositories(repos, s == Git)
}

func (b bridge) authorize(req request) (string, []string, string, error) {
	allowed := false
	switch b.service {
	case Git:
		allowed = req.Tool == "ssh"
		for _, r := range b.repositories {
			if legacy := r.LegacyService(); legacy != "" && string(legacy) == req.Tool {
				allowed = true
			}
		}
	case GH, Tea:
		allowed = req.Tool == string(b.service)
	}
	if !allowed {
		return "", nil, "", fmt.Errorf("bridge/%s denied tool %q", b.service, req.Tool)
	}
	if isRepoAPI(req.Tool, req.Args) {
		return b.repoAPI(req.Tool, req.Args[1:])
	}
	executable, args, err := b.command(req.Tool, req.Args)
	return executable, args, "", err
}
