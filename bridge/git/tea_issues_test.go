package gitbridge

import (
	"slices"
	"testing"
)

func TestTeaIssueCommands(t *testing.T) {
	const repo = "owner/project"
	const host = "git.example.org"
	for _, test := range []struct {
		permission string
		args       []string
		want       []string
	}{
		{IssueRead, []string{"issues", "ls", "--limit", "1"}, []string{"issues", "list", "--limit=1", "--repo", repo, "--login", host}},
		{IssueRead, []string{"issues", "show", "2", "--comments"}, []string{"issues", "--comments", "--repo", repo, "--login", host, "2"}},
		{IssueWrite, []string{"issues", "create", "-t", "Title", "-d", "--login"}, []string{"issues", "create", "--title=Title", "--description=--login", "--repo", repo, "--login", host}},
		{IssueRead, []string{"comments", "ls", "2"}, []string{"comments", "list", "--repo", repo, "--login", host, "2"}},
		{IssueWrite, []string{"comments", "add", "2", "Body"}, []string{"comments", "add", "--description=Body", "--repo", repo, "--login", host, "2"}},
		{IssueRead, []string{"issues", "create", "--title", "Title"}, nil},
		{IssueWrite, []string{"issues", "ls"}, nil},
		{IssueRead, []string{"issues", "ls", "--owner", "other"}, nil},
		{IssueRead, []string{"issues", "ls", "--repo", "owner/other"}, nil},
		{IssueWrite, []string{"issues", "create", "--title", "Title", "--description-file", "/etc/passwd"}, nil},
		{IssueWrite, []string{"comments", "add", "2", "--login", "other"}, nil},
	} {
		b := bridge{repositories: []Repository{{Forge: "gitea", Host: host, Repo: repo, SSHPort: 443, Allow: []string{test.permission}}}}
		tool, args, err := b.command("tea", test.args)
		if test.want == nil {
			if err == nil {
				t.Errorf("accepted %q with %s", test.args, test.permission)
			}
			continue
		}
		if err != nil || tool != "tea" || !slices.Equal(args, test.want) {
			t.Errorf("%q: got %q %q, %v, want tea %q", test.args, tool, args, err, test.want)
		}
	}
}
