package gitbridge

import (
	"slices"
	"testing"
)

func TestTeaAPIRepoScope(t *testing.T) {
	b := bridge{repositories: []Repository{{Forge: "gitea", Host: "git.example.org", Repo: "owner/project", SSHPort: 443, Allow: []string{RepoAPI}}}}
	_, args, err := b.teaAPI([]string{"-X", "PATCH", "/repos/owner/project", "--data", `{"description":"example"}`})
	if err != nil || !slices.Contains(args, "PATCH") || !slices.Contains(args, "https://git.example.org/api/v1/repos/owner/project") {
		t.Fatalf("expected a scoped admin operation, got %v, %v", args, err)
	}
	for _, args := range [][]string{
		{"/user"},
		{"/repos/owner/other"},
		{"/repos/owner/project/%2e%2e/other"},
		{"/repos/owner/project/%252e%252e/other"},
		{"/repos/owner/project/../../other"},
		{"/repos/owner/project", "--data", "@/etc/passwd"},
		{"/repos/owner/project", "--login", "another-host"},
		{"/repos/owner/project", "--output", "/tmp/host-file"},
		{"/repos/owner/project", "-H", "Authorization: something"},
		{"/repos/owner/project", "/repos/owner/other"},
		{"/repos/owner/project", "-X", "TRACE"},
	} {
		if _, _, err := b.teaAPI(args); err == nil {
			t.Fatalf("accepted out-of-scope API request %q", args)
		}
	}
	b.repositories[0].Allow = []string{PRRead}
	if _, _, err := b.teaAPI([]string{"/repos/owner/project"}); err == nil {
		t.Fatal("PR read permission allowed raw API access")
	}
}
