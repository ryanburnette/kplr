package gitbridge

import (
	"slices"
	"testing"
)

func TestGitTransport(t *testing.T) {
	b := bridge{repositories: []Repository{{Forge: "gitea", Host: "git.example.org", Repo: "owner/project", SSHPort: 443, Allow: []string{Fetch}}}}
	remote := "git@git.example.org"
	_, args, err := b.gitTransport([]string{remote, "git-upload-pack '/owner/project.git'"})
	if err != nil || !slices.Contains(args, "443") {
		t.Fatalf("expected configured Gitea transport on port 443, got %v, %v", args, err)
	}
	for _, args := range [][]string{
		{remote, "git-upload-pack '/owner/other.git'"},
		{remote, "git-receive-pack '/owner/project.git'"},
		{remote, "git-upload-pack '/owner/project.git'; id"},
		{"-o", "ProxyCommand=id", remote, "git-upload-pack '/owner/project.git'"},
	} {
		if _, _, err := b.gitTransport(args); err == nil {
			t.Fatalf("accepted unauthorized SSH arguments %q", args)
		}
	}
}

func TestPullRequest(t *testing.T) {
	b := bridge{repositories: []Repository{{Forge: "github", Host: "github.com", Repo: "owner/repo", SSHPort: 22, Allow: []string{PRRead, PRWrite}}}}
	_, args, err := b.pullRequest("gh", []string{"pr", "create", "--body", "--repo=other/repo"})
	if err != nil || !slices.Contains(args, "--body=--repo=other/repo") {
		t.Fatalf("expected argument kept as body text, got %v, %v", args, err)
	}
	for _, args := range [][]string{
		{"pr", "list", "--repo", "other/repo"},
		{"pr", "create", "--body-file", "/etc/passwd"},
		{"pr", "view", "1", "--web"},
		{"pr", "merge", "1"},
	} {
		if _, _, err := b.pullRequest("gh", args); err == nil {
			t.Fatalf("accepted unauthorized forge arguments %q", args)
		}
	}
}

func TestSelectRepositoryAndEnforcePerRepoAccess(t *testing.T) {
	b := bridge{repositories: []Repository{
		{Forge: "github", Host: "github.com", Repo: "owner/read", SSHPort: 22, Allow: []string{Fetch, PRRead}},
		{Forge: "github", Host: "github.com", Repo: "owner/write", SSHPort: 22, Allow: []string{Push, PRWrite}},
	}}
	if err := ValidateRepositories(b.repositories); err != nil {
		t.Fatal(err)
	}
	_, args, err := b.pullRequest("gh", []string{"pr", "list", "--repo", "github.com/owner/read"})
	if err != nil || !slices.Contains(args, "github.com/owner/read") {
		t.Fatalf("expected explicit repository selection, got %v, %v", args, err)
	}
	for _, args := range [][]string{
		{"pr", "list"},
		{"pr", "list", "--repo", "owner/write"},
		{"pr", "create", "--repo", "owner/read"},
		{"pr", "list", "--repo", "other.example/owner/read"},
	} {
		if _, _, err := b.pullRequest("gh", args); err == nil {
			t.Fatalf("accepted unauthorized forge arguments %q", args)
		}
	}
}

func TestWorkerAuthorization(t *testing.T) {
	github := Repository{Forge: "github", Host: "github.com", Repo: "owner/project", Allow: []string{PRRead, RepoAPI}}
	gitea := Repository{Forge: "gitea", Host: "git.example.org", Repo: "owner/project", Allow: []string{IssueRead, RepoAPI}}
	transport := github
	transport.SSHPort = 22
	transport.Allow = []string{Fetch}
	gh := bridge{service: GH, repositories: []Repository{github}}
	tea := bridge{service: Tea, repositories: []Repository{gitea}}
	git := bridge{service: Git, repositories: []Repository{transport}}
	ssh := request{Tool: "ssh", Args: []string{"git@github.com", "git-upload-pack 'owner/project.git'"}}
	pr := request{Tool: "gh", Args: []string{"pr", "list"}}
	issues := request{Tool: "tea", Args: []string{"issues", "list"}}
	for _, tc := range []struct {
		worker bridge
		req    request
		ok     bool
	}{
		{gh, pr, true}, {tea, issues, true}, {git, ssh, true},
		{gh, ssh, false}, {tea, ssh, false}, {git, pr, false}, {gh, issues, false}, {tea, pr, false},
		{gh, request{Tool: "gh", Args: []string{"pr", "merge", "1"}}, false},
		{gh, request{Tool: "gh", Args: []string{"pr", "list", "--repo", "owner/other"}}, false},
	} {
		if err := tc.worker.service.Validate(tc.worker.repositories); err != nil {
			t.Fatal(err)
		}
		if _, _, _, err := tc.worker.authorize(tc.req); (err == nil) != tc.ok {
			t.Errorf("%s %v: %v", tc.worker.service, tc.req, err)
		}
	}
	// Give both parsers a matching repository to exercise the worker gate itself.
	for _, worker := range []bridge{gh, tea} {
		worker.repositories = []Repository{github, gitea}
		for _, tool := range []string{"gh", "tea"} {
			_, _, _, err := worker.authorize(request{Tool: tool, Args: []string{"api", "/repos/owner/project"}})
			if (err == nil) != (tool == string(worker.service)) {
				t.Errorf("%s accepted wrong API scope for %s: %v", worker.service, tool, err)
			}
		}
	}
	git.repositories[0].Allow = []string{Fetch, PRRead}
	for _, req := range []request{ssh, pr} {
		if _, _, _, err := git.authorize(req); err != nil {
			t.Fatal(err)
		}
	}
}
