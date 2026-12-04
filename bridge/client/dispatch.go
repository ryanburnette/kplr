package client

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// Handler runs a selected guest command with its invocation name and arguments.
type Handler func(command string, args []string) error

func Run(name string, args []string, commands map[string]Handler, fallback Handler) error {
	if name == "kplr-bridge" {
		if len(args) == 0 {
			return errors.New("usage: kplr-bridge <command> [args...]")
		}
		name, args = args[0], args[1:]
	}
	if run, ok := commands[name]; ok {
		return run(name, args)
	}
	if fallback != nil {
		return fallback(name, args)
	}
	return fmt.Errorf("unconfigured bridge command %q", name)
}

func Main(commands map[string]Handler, fallback Handler) {
	err := Run(filepath.Base(os.Args[0]), os.Args[1:], commands, fallback)
	if err == nil {
		return
	}
	var exitError *exec.ExitError
	if errors.As(err, &exitError) {
		os.Exit(exitError.ExitCode())
	}
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
