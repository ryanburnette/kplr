package gitbridge

import (
	"errors"
	"fmt"
	"strings"
)

func (b bridge) teaIssue(args []string) (string, []string, error) {
	command := []string{"issues"}
	operation := IssueRead
	options := map[string]string{"--state": "--state", "--limit": "--limit", "--page": "--page", "--fields": "--fields", "--output": "--output"}
	var index string
	switch {
	case len(args) == 0 || strings.HasPrefix(args[0], "-"):
		command = append(command, "list")
	case args[0] == "list" || args[0] == "ls":
		command = append(command, "list")
		args = args[1:]
	case args[0] == "create" || args[0] == "c":
		command = append(command, "create")
		operation = IssueWrite
		options = map[string]string{"--title": "--title", "-t": "--title", "--description": "--description", "-d": "--description"}
		args = args[1:]
	default:
		if args[0] == "show" || args[0] == "view" {
			args = args[1:]
		}
		if len(args) == 0 || !prNumber.MatchString(args[0]) {
			return "", nil, errors.New("expected an issue number or list or create")
		}
		index, args = args[0], args[1:]
		options = map[string]string{"--comments": "--comments", "--output": "--output"}
	}
	return b.teaIssueCommand(command, operation, options, args, index)
}

func (b bridge) teaComment(verb string, args []string) (string, []string, error) {
	if verb == "ls" {
		verb = "list"
	}
	operation := IssueRead
	options := map[string]string{"--page": "--page", "--limit": "--limit", "--output": "--output"}
	if verb == "add" {
		operation = IssueWrite
		options = map[string]string{"--description": "--description", "-d": "--description", "--output": "--output"}
	}
	return b.teaIssueCommand([]string{"comments", verb}, operation, options, args, "")
}

func (b bridge) teaIssueCommand(command []string, operation string, options map[string]string, args []string, index string) (string, []string, error) {
	var target string
	values := make(map[string]string)
	for len(args) > 0 {
		arg := args[0]
		args = args[1:]
		flag, value, hasValue := strings.Cut(arg, "=")
		canonical := options[flag]
		switch flag {
		case "--repo", "-r":
			canonical = "--repo"
		}
		switch {
		case command[0] == "comments" && index == "" && prNumber.MatchString(arg):
			index = arg
			continue
		case command[0] == "comments" && operation == IssueWrite && index != "" && canonical == "" && !strings.HasPrefix(arg, "-"):
			canonical, value, hasValue = "--description", arg, true
		case canonical == "--comments" && !hasValue:
			command = append(command, "--comments")
			continue
		case canonical == "" || canonical == "--comments":
			return "", nil, fmt.Errorf("unsupported issue argument %q", flag)
		}
		if _, exists := values[canonical]; exists {
			return "", nil, fmt.Errorf("duplicate issue option %q", canonical)
		}
		if !hasValue {
			if len(args) == 0 {
				return "", nil, fmt.Errorf("%s requires a value", flag)
			}
			value, args = args[0], args[1:]
		}
		values[canonical] = value
		if canonical == "--repo" {
			target = value
		} else {
			command = append(command, canonical+"="+value)
		}
	}
	if command[0] == "comments" && index == "" {
		return "", nil, errors.New("comments require an issue number")
	}
	if operation == IssueWrite {
		required := "--title"
		if command[0] == "comments" {
			required = "--description"
		}
		if strings.TrimSpace(values[required]) == "" {
			return "", nil, fmt.Errorf("%s is required", required)
		}
	}
	repository, err := b.selectRepository("gitea", target)
	if err != nil {
		return "", nil, err
	}
	if err := repository.allows(operation); err != nil {
		// PR write already permits comments on Gitea's shared issue and PR index.
		if command[0] != "comments" || operation != IssueWrite || repository.allows(PRWrite) != nil {
			return "", nil, err
		}
	}
	command = append(command, "--repo", repository.Repo, "--login", repository.Host)
	if index != "" {
		command = append(command, index)
	}
	return "tea", command, nil
}
