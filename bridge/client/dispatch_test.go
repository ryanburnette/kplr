package client

import (
	"fmt"
	"slices"
	"testing"
)

func TestRunSelectsConfiguredCommand(t *testing.T) {
	for _, invocation := range []struct {
		name string
		args []string
	}{
		{"example", []string{"arg"}},
		{"kplr-bridge", []string{"example", "arg"}},
	} {
		called := false
		commands := map[string]Handler{
			"example": func(name string, args []string) error {
				called = true
				if name != "example" || !slices.Equal(args, []string{"arg"}) {
					return fmt.Errorf("unexpected invocation: %q %v", name, args)
				}
				return nil
			},
		}
		if err := Run(invocation.name, invocation.args, commands, nil); err != nil || !called {
			t.Errorf("dispatch %q %v: called=%v err=%v", invocation.name, invocation.args, called, err)
		}
		if err := Run("unconfigured", nil, commands, nil); err == nil {
			t.Error("unconfigured command should fail")
		}
	}
}
