package main

import (
	"fmt"
	"regexp"

	"github.com/ryanburnette/kplr/bridge/brave"
)

type braveConfig struct {
	Secret string `json:"secret"`
}

var braveSecretName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)

func configureBrave(c braveConfig) (component, error) {
	if !braveSecretName.MatchString(c.Secret) {
		return nil, fmt.Errorf("Brave Search requires a valid host secret name")
	}
	return c, nil
}

func (c braveConfig) inspect(w *cliTable, _ string) {
	w.row("Brave Search bridge", "configured", "web search through the host Brave API key")
}

func (c braveConfig) prepare(p *launchPlan) error {
	p.environment["KPLR_BRAVE_SECRET"] = c.Secret
	return nil
}

func serveBrave() error {
	return brave.ServeFromEnvironment()
}
