package cli

import (
	"fmt"
	"regexp"

	"github.com/ryanburnette/kplr/bridge/bravesearch"
	"github.com/ryanburnette/kplr/internal/launch"
	"github.com/ryanburnette/kplr/internal/terminal"
)

type braveSearchConfig struct {
	Secret       string `json:"secret"`
	SecretHelper string `json:"secret_helper,omitempty"`
}

var braveSearchSecretName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)

func configureBraveSearch(c braveSearchConfig) (component, error) {
	if !braveSearchSecretName.MatchString(c.Secret) {
		return nil, fmt.Errorf("Brave Search requires a valid host secret name")
	}
	return c, nil
}

func (c braveSearchConfig) Inspect(w *terminal.Table, _ string) {
	w.AddRow("Brave Search bridge", "configured", "web search through the host Brave API key")
}

func (c braveSearchConfig) Prepare(p *launch.Plan) error {
	p.Environment["KPLR_BRAVE_SEARCH_SECRET"] = c.Secret
	p.Environment["KPLR_BRAVE_SEARCH_SECRET_HELPER"] = c.SecretHelper
	return nil
}

func serveBraveSearch() error {
	return bravesearch.ServeFromEnvironment()
}
