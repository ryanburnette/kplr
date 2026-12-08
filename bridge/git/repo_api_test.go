package gitbridge

import (
	"slices"
	"testing"
)

func TestTeaAPIRepoScope(t *testing.T) {
	b := bridge{repositories: []Repository{{Forge: "gitea", Host: "git.example.org", Repo: "owner/project", SSHPort: 443, Allow: []string{RepoAPI}}}}
	_, args, _, err := b.repoAPI("tea", []string{"-X", "PATCH", "/repos/owner/project", "--data", `{"description":"example"}`})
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
		if _, _, _, err := b.repoAPI("tea", args); err == nil {
			t.Fatalf("accepted out-of-scope API request %q", args)
		}
	}
	b.repositories[0].Allow = []string{PRRead}
	if _, _, _, err := b.repoAPI("tea", []string{"/repos/owner/project"}); err == nil {
		t.Fatal("PR read permission allowed raw API access")
	}
}

func TestIssueAPIAccess(t *testing.T) {
	const endpoint = "/repos/owner/project/issues"
	const payload = `{"title":"Example"}`
	for _, test := range []struct {
		operation string
		args      []string
		allowed   bool
	}{
		{IssueRead, []string{endpoint + "?limit=1"}, true},
		{IssueWrite, []string{endpoint, "-d", payload}, true},
		{IssueRead, []string{endpoint, "-d", payload}, false},
		{IssueWrite, []string{endpoint}, false},
		{IssueWrite, []string{endpoint, "-X", "PATCH", "-d", payload}, false},
		{IssueRead, []string{endpoint, "-X", "GET", "-d", payload}, false},
		{IssueRead, []string{"/repos/owner/project/%69ssues"}, false},
		{IssueRead, []string{endpoint + "/1"}, false},
		{IssueRead, []string{"/repos/owner/project"}, false},
		{IssueRead, []string{"/repos/owner/other/issues"}, false},
	} {
		b := bridge{repositories: []Repository{{Forge: "gitea", Host: "git.example.org", Repo: "owner/project", SSHPort: 443, Allow: []string{test.operation}}}}
		if err := ValidateRepositories(b.repositories); err != nil {
			t.Fatal(err)
		}
		_, _, _, err := b.repoAPI("tea", test.args)
		if (err == nil) != test.allowed {
			t.Errorf("%s with args %q: allowed = %v, want %v (%v)", test.operation, test.args, err == nil, test.allowed, err)
		}
	}
}

func TestGitHubAPIRepoScope(t *testing.T) {
	b := bridge{repositories: []Repository{
		{Forge: "github", Host: "github.com", Repo: "owner/project", SSHPort: 22, Allow: []string{RepoAPI}},
		{Forge: "github", Host: "github.com", Repo: "owner/read-only", SSHPort: 22, Allow: []string{PRRead}},
	}}
	if err := ValidateRepositories(b.repositories); err != nil {
		t.Fatal(err)
	}
	const payload = `{"description":"example"}`
	tool, args, body, err := b.repoAPI("gh", []string{"repos/owner/project", "-X", "PATCH", "-d", payload})
	want := []string{"api", "--hostname", "github.com", "--method", "PATCH", "--input", "-", "repos/owner/project"}
	if err != nil || tool != "gh" || !slices.Equal(args, want) || body != payload {
		t.Fatalf("expected a scoped PATCH with JSON on stdin, got %q %v %q, %v", tool, args, body, err)
	}
	_, args, body, err = b.repoAPI("gh", []string{"/repos/owner/project/issues?per_page=10"})
	want = []string{"api", "--hostname", "github.com", "--method", "GET", "repos/owner/project/issues?per_page=10"}
	if err != nil || !slices.Equal(args, want) || body != "" {
		t.Fatalf("expected a scoped GET, got %v %q, %v", args, body, err)
	}
	for _, args := range [][]string{
		{"graphql"},
		{"user"},
		{"repos/owner/other"},
		{"repos/owner/read-only"},
		{"https://api.github.com/repos/owner/project"},
		{"repos/owner/project/%2e%2e/other"},
		{"repos/owner/project/issues%2f1"},
		{"repos/owner/project", "--hostname", "other.example.com"},
		{"repos/owner/project", "--input", "/etc/passwd"},
		{"repos/owner/project", "-F", "body=@/etc/passwd"},
		{"repos/owner/project", "-H", "Authorization: something"},
		{"repos/owner/project", "--paginate"},
	} {
		if _, _, _, err := b.repoAPI("gh", args); err == nil {
			t.Fatalf("accepted out-of-scope API request %q", args)
		}
	}
}
