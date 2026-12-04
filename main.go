package main

import (
	"embed"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

//go:embed go.mod bridge/git/*.go bridge/basecamp/client/*.go bridge/client/main.go
var bridgeSources embed.FS

func main() {
	// The Colima launcher uses the same status template as the CLI.
	if len(os.Args) == 4 && os.Args[1] == "__status" && (os.Args[2] == "run" || os.Args[2] == "error") {
		if err := writeStatus(os.Stderr, os.Args[2], os.Args[3]); err != nil {
			os.Exit(1)
		}
		return
	}
	if err := run(os.Args[1:], os.Stdout); err != nil {
		var workloadExit appleWorkloadExit
		if errors.As(err, &workloadExit) {
			os.Exit(workloadExit.code)
		}
		_ = writeStatus(os.Stderr, "error", err.Error())
		os.Exit(1)
	}
}

func run(args []string, output io.Writer) error {
	if len(args) == 1 {
		for _, entry := range componentTypes {
			if entry.serve != nil && entry.bridge.worker == args[0] {
				return entry.serve()
			}
		}
	}
	flags := flag.NewFlagSet("kplr", flag.ContinueOnError)
	flags.SetOutput(output)
	projectDir := flags.String("C", ".", "project directory")
	flags.Usage = func() {
		fmt.Fprintln(output, "Usage: kplr [-C directory] inspect | skills [command ...] | run [command ...]")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	args = flags.Args()
	if len(args) == 0 || args[0] == "help" {
		flags.Usage()
		return nil
	}
	switch args[0] {
	case "inspect":
		if len(args) != 1 {
			return errors.New("inspect takes no command arguments")
		}
	case "run", "skills":
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
	root, err := filepath.Abs(*projectDir)
	if err != nil {
		return fmt.Errorf("resolve project directory: %w", err)
	}
	project, err := readRecipe(root)
	if err != nil {
		return err
	}
	switch args[0] {
	case "inspect":
		w := new(cliTable)
		project.runtime.inspect(w, root)
		for _, instance := range project.components {
			if _, ok := instance.component.(runtimeComponent); !ok {
				instance.inspect(w, root)
			}
		}
		return w.write(output, "inspect", root, "SURFACE", "STATUS", "DETAIL")
	case "skills":
		for _, instance := range project.components {
			if skills, ok := instance.component.(skillsConfig); ok {
				return skillsCommand(root, skills.Selections, args[1:], output)
			}
		}
		return skillsCommand(root, nil, args[1:], output)
	}
	binary, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate kplr: %w", err)
	}
	directory, err := os.MkdirTemp("", "kplr-runtime-")
	if err != nil {
		return fmt.Errorf("create kplr runtime directory: %w", err)
	}
	defer os.RemoveAll(directory)
	plan := &launchPlan{root: root, directory: directory, binary: binary, environment: make(map[string]string)}
	_, plan.appleContainer = project.runtime.(appleConfig)
	for _, instance := range project.components {
		if err := instance.prepare(plan); err != nil {
			return fmt.Errorf("prepare component %q: %w", instance.name, err)
		}
	}
	return project.runtime.launch(plan, args[1:])
}

func writeBridgeContext(contextDir string) error {
	return fs.WalkDir(bridgeSources, ".", func(source string, entry fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("read bundled bridge source: %w", err)
		}
		if entry.IsDir() {
			return nil
		}
		target := source
		if source == "bridge/client/main.go" {
			target = "main.go"
		}
		file := filepath.Join(contextDir, target)
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			return fmt.Errorf("create bridge build context: %w", err)
		}
		data, err := bridgeSources.ReadFile(source)
		if err != nil {
			return fmt.Errorf("read bundled bridge source %s: %w", source, err)
		}
		if err := os.WriteFile(file, data, 0600); err != nil {
			return fmt.Errorf("write bridge build context %s: %w", target, err)
		}
		return nil
	})
}

func fileStatus(root, file string) string {
	info, err := os.Stat(filepath.Join(root, file))
	if err == nil && info.Mode().IsRegular() {
		return "present"
	}
	if errors.Is(err, os.ErrNotExist) {
		return "missing"
	}
	return "unavailable"
}
