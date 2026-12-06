package gws

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestArguments(t *testing.T) {
	c := Config{Container: "workspace", Allow: []string{"gmail users messages get"}}
	for _, tc := range []struct {
		method, params string
		allowed        bool
	}{
		{"gmail users messages get", `{"id":"abc1","userId":"me"}`, true},
		{"gmail users messages get", `{"id":"abc1","userId":"other"}`, false},
		{"gmail users messages get", `{"id":"abc1/../send"}`, false},
		{"gmail users messages get", `{"id":"abc1","access_token":"override"}`, false},
		{"gmail users messages list", `{}`, false},
		{"gmail users messages send", `{}`, false},
	} {
		var params map[string]json.RawMessage
		if err := json.Unmarshal([]byte(tc.params), &params); err != nil {
			t.Fatal(err)
		}
		args, err := c.arguments(Request{Method: tc.method, Params: params})
		if (err == nil) != tc.allowed {
			t.Errorf("%s %s: args=%v err=%v", tc.method, tc.params, args, err)
		}
		if tc.allowed && !slices.Equal(args, []string{"exec", "workspace", "/usr/local/bin/gws", "gmail", "users", "messages", "get", "--params", tc.params}) {
			t.Errorf("unexpected invocation: %v", args)
		}
	}
}

func TestWorkspaceMethodPolicy(t *testing.T) {
	c := Config{Container: "workspace", Allow: []string{"calendar events list"}}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	params := map[string]json.RawMessage{"calendarId": json.RawMessage(`"primary"`)}
	args, err := c.arguments(Request{Method: "calendar events list", Params: params})
	want := []string{"exec", "workspace", "/usr/local/bin/gws", "calendar", "events", "list", "--params", `{"calendarId":"primary"}`}
	if err != nil || !slices.Equal(args, want) {
		t.Fatalf("calendar event list = %v, %v", args, err)
	}
	insert := Request{Method: "calendar events insert", Params: params,
		Body: map[string]json.RawMessage{"summary": json.RawMessage(`"Test"`)}}
	if _, err := c.arguments(insert); err == nil {
		t.Fatal("explicit allowlist accepted a different method")
	}
	c.Allow = []string{"*"}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	args, err = c.arguments(insert)
	want = []string{"exec", "workspace", "/usr/local/bin/gws", "calendar", "events", "insert", "--params", `{"calendarId":"primary"}`, "--json", `{"summary":"Test"}`}
	if err != nil || !slices.Equal(args, want) {
		t.Fatalf("calendar event insert = %v, %v", args, err)
	}
	for _, command := range []string{"auth export anything", "drive files list --output", "workflow run anything"} {
		if _, err := c.arguments(Request{Method: command}); err == nil {
			t.Errorf("wildcard accepted %q", command)
		}
	}
	c.Allow = []string{"*", "calendar events list"}
	if err := c.Validate(); err == nil {
		t.Fatal("accepted wildcard mixed with explicit methods")
	}
}
