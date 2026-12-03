package gitbridge

import (
	"slices"
	"testing"
)

func TestGitTransport(t *testing.T) {
	b := bridge{gitea: "owner/project", giteaHost: "git.example.org", giteaPort: "443"}
	remote := "git@" + b.giteaHost
	_, args, err := b.gitTransport([]string{remote, "git-upload-pack '/owner/project.git'"})
	if err != nil || !slices.Contains(args, "443") {
		t.Fatalf("expected configured Gitea transport on port 443, got %v, %v", args, err)
	}
	for _, args := range [][]string{
		{remote, "git-upload-pack '/ryan/other.git'"},
		{remote, "git-upload-pack '/owner/project.git'; id"},
		{"-o", "ProxyCommand=id", remote, "git-upload-pack '/owner/project.git'"},
	} {
		if _, _, err := b.gitTransport(args); err == nil {
			t.Fatalf("accepted unauthorized SSH arguments %q", args)
		}
	}
}

func TestPullRequest(t *testing.T) {
	b := bridge{github: "owner/repo"}
	_, args, err := b.pullRequest("gh", []string{"pr", "create", "--body", "--repo=other/repo"})
	if err != nil || !slices.Contains(args, "--body=--repo=other/repo") {
		t.Fatalf("expected argument kept as body text, got %v, %v", args, err)
	}
	for _, args := range [][]string{
		{"pr", "list", "--repo", "other/repo"},
		{"pr", "create", "--body-file", "/etc/passwd"},
		{"pr", "view", "1", "--web"},
	} {
		if _, _, err := b.pullRequest("gh", args); err == nil {
			t.Fatalf("accepted unauthorized forge arguments %q", args)
		}
	}
}
