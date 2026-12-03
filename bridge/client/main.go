package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/ryanburnette/kplr/bridge/basecamp/client"
	"github.com/ryanburnette/kplr/bridge/git"
)

func main() {
	tool := filepath.Base(os.Args[0])
	var err error
	if tool == "basecamp" {
		err = basecampclient.Run(os.Args[1:])
	} else {
		err = gitbridge.Run(tool, os.Args[1:])
	}
	if err != nil {
		var exitError *exec.ExitError
		if errors.As(err, &exitError) {
			os.Exit(exitError.ExitCode())
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
