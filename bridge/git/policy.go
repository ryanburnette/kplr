package gitbridge

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

const (
	Fetch      = "fetch"
	Push       = "push"
	PRRead     = "pr_read"
	PRWrite    = "pr_write"
	PRMerge    = "pr_merge"
	RepoAPI    = "repo_api"
	IssueRead  = "issue_read"
	IssueWrite = "issue_write"
)

var hostname = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]*[a-z0-9]$`)

type Repository struct {
	Forge   string   `json:"forge"`
	Host    string   `json:"host"`
	Repo    string   `json:"repo"`
	SSHPort int      `json:"ssh_port,omitempty"`
	Allow   []string `json:"allow"`
}

func ValidateRepositories(repositories []Repository) error {
	return Git.Validate(repositories)
}
func validateRepositories(repositories []Repository, transport bool) error {
	if len(repositories) == 0 {
		return fmt.Errorf("configure at least one repository")
	}
	seen := make(map[string]bool)
	for _, repository := range repositories {
		_, name, _ := strings.Cut(repository.Repo, "/")
		if !repoName.MatchString(repository.Repo) || name == "." || name == ".." {
			return fmt.Errorf("invalid repo slug %q", repository.Repo)
		}
		switch repository.Forge {
		case "github":
			if repository.Host != "github.com" || transport && repository.SSHPort != 22 {
				return fmt.Errorf("GitHub repo %q requires github.com and Git transport uses SSH port 22", repository.Repo)
			}
		case "gitea":
			if !hostname.MatchString(repository.Host) || transport && (repository.SSHPort < 1 || repository.SSHPort > 65535) {
				return fmt.Errorf("Gitea repo %q requires a hostname and Git transport requires a valid SSH port", repository.Repo)
			}
		default:
			return fmt.Errorf("unsupported forge %q", repository.Forge)
		}
		identity := strings.ToLower(repository.Host + "/" + repository.Repo)
		if seen[identity] {
			return fmt.Errorf("duplicate bridge repo %q", identity)
		}
		seen[identity] = true
		if len(repository.Allow) == 0 {
			return fmt.Errorf("repo %q requires an explicit allow list", identity)
		}
		for _, operation := range repository.Allow {
			switch operation {
			case Fetch, Push, PRRead, PRWrite, PRMerge, RepoAPI, IssueRead, IssueWrite:
			default:
				return fmt.Errorf("unsupported operation %q for repo %q", operation, identity)
			}
		}
	}
	return nil
}

func (r Repository) allows(operation string) error {
	if !slices.Contains(r.Allow, operation) {
		return fmt.Errorf("repository bridge denied %s for %s/%s", operation, r.Host, r.Repo)
	}
	return nil
}

func (b bridge) selectRepository(forge, target string) (Repository, error) {
	var selected Repository
	for _, repository := range b.repositories {
		if repository.Forge != forge {
			continue
		}
		if target != "" && target != repository.Repo && target != repository.Host+"/"+repository.Repo {
			continue
		}
		if selected.Repo != "" {
			return Repository{}, fmt.Errorf("multiple %s repositories match; select one using --repo host/owner/repo", forge)
		}
		selected = repository
	}
	if selected.Repo == "" {
		return Repository{}, fmt.Errorf("%s repository is outside the bridge allowlist", forge)
	}
	return selected, nil
}
