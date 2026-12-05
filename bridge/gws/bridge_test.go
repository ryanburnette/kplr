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
