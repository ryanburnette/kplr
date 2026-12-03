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
