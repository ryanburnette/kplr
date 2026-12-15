package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ryanburnette/kplr/bridge/git"
	"github.com/ryanburnette/kplr/internal/launch"
	"github.com/ryanburnette/kplr/internal/terminal"
)

type repositoryConfig struct {
	Repositories []gitbridge.Repository `json:"repositories"`
	service      gitbridge.Service
}

func repositoryBridge(service gitbridge.Service, worker string) componentType {
	endpoint := service.EndpointEnv()
	return bridgeType(func(c repositoryConfig) (component, error) {
		c.service = service
		for i, r := range c.Repositories {
			if service != gitbridge.Git && r.Forge == "" {
				c.Repositories[i].Forge = service.Forge()
			}
		}
		if err := service.Validate(c.Repositories); err != nil {
			return nil, err
		}
		return c, nil
	}, launch.BridgeWorker{Worker: worker, EndpointEnv: endpoint, TokenEnv: endpoint + "_TOKEN"}, service.Serve)
}

func (c repositoryConfig) Inspect(w *terminal.Table, _ string) {
	for _, r := range c.Repositories {
		label := string(c.service) + " bridge"
		detail := fmt.Sprintf("%q", r.Host+"/"+r.Repo)
		if c.service == gitbridge.Git {
			label = "Git bridge"
			detail += fmt.Sprintf(" (%s, SSH port %d)", r.Forge, r.SSHPort)
			if legacy := r.LegacyService(); legacy != "" {
				detail += " (legacy " + string(legacy) + " access)"
			}
		}
		w.AddRow(label, "declared", detail+": "+strings.Join(r.Allow, ", "))
	}
}

func (c repositoryConfig) Prepare(p *launch.Plan) error {
	data, err := json.Marshal(c.Repositories)
	if err != nil {
		return fmt.Errorf("encode repository policy: %w", err)
	}
	p.Environment[c.service.PolicyEnv()] = string(data)
	return nil
}
