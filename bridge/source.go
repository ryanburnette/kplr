package bridge

import (
	"embed"
	"fmt"
	"go/format"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// The generated client is a standalone build with only standard-library dependencies.
const clientModulePath = "github.com/ryanburnette/kplr"
const clientModule = "module " + clientModulePath + "\n\ngo 1.27.1\n"

//go:embed git/*.go basecamp/client/*.go gws/client/*.go client/*.go
var clientSources embed.FS

type ClientConfig struct {
	Commands       map[string]string `json:"commands,omitempty"`
	ProjectClients map[string]string `json:"project_clients,omitempty"`
}

type clientPackage struct {
	path  string
	entry string
}

var builtInClients = map[string]clientPackage{
	"git":      {path: "bridge/git", entry: "Run"},
	"gh":       {path: "bridge/git", entry: "RunGH"},
	"tea":      {path: "bridge/git", entry: "RunTea"},
	"basecamp": {path: "bridge/basecamp/client", entry: "RunCommand"},
	"gws":      {path: "bridge/gws/client", entry: "Run"},
}

var clientName = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

func (c ClientConfig) bindings() (map[string]string, string) {
	if c.Commands == nil && len(c.ProjectClients) == 0 {
		// Older recipes built a fixed command table and used Git as the fallback.
		return map[string]string{"gh": "git", "git-bridge": "git", "tea": "git", "basecamp": "basecamp"}, "git"
	}
	return c.Commands, ""
}

func (c ClientConfig) CommandNames() []string {
	commands, _ := c.bindings()
	return slices.Sorted(maps.Keys(commands))
}

func (c ClientConfig) Validate() error {
	for _, name := range slices.Sorted(maps.Keys(c.ProjectClients)) {
		path := c.ProjectClients[name]
		// Recipes could supply gh and tea before those clients were built in.
		if _, reserved := builtInClients[name]; (reserved && name != "gh" && name != "tea") || !clientName.MatchString(name) {
			return fmt.Errorf("invalid or reserved project bridge client %q", name)
		}
		if !filepath.IsLocal(path) || filepath.Clean(path) == "." {
			return fmt.Errorf("bridge client %q requires a directory relative to .kplr", name)
		}
	}
	commands, _ := c.bindings()
	if len(commands) == 0 {
		return fmt.Errorf("bridge client requires at least one command")
	}
	for _, name := range slices.Sorted(maps.Keys(commands)) {
		if !clientName.MatchString(name) || name == "kplr-bridge" {
			return fmt.Errorf("invalid or reserved bridge command %q", name)
		}
		driver := commands[name]
		_, builtIn := builtInClients[driver]
		_, project := c.ProjectClients[driver]
		if !builtIn && !project {
			return fmt.Errorf("bridge command %q selects unknown client %q", name, driver)
		}
	}
	return nil
}

func (c ClientConfig) WriteBuildContext(contextDir, projectDir string) error {
	if err := c.Validate(); err != nil {
		return err
	}
	if err := copyClientSources(contextDir, "bridge/client", clientSources, "client"); err != nil {
		return err
	}
	commands, fallback := c.bindings()
	selected := make(map[string]bool)
	for _, driver := range commands {
		selected[driver] = true
	}
	drivers := slices.Sorted(maps.Keys(selected))
	packages := make(map[string]clientPackage, len(drivers))
	staged := make(map[string]bool)
	for _, driver := range drivers {
		pkg := builtInClients[driver]
		if _, project := c.ProjectClients[driver]; project {
			pkg = clientPackage{path: "project/" + driver, entry: "Run"}
		}
		if !staged[pkg.path] {
			if err := c.stageClient(contextDir, projectDir, driver, pkg); err != nil {
				return fmt.Errorf("stage bridge client %q: %w", driver, err)
			}
			staged[pkg.path] = true
		}
		packages[driver] = pkg
	}
	if err := os.WriteFile(filepath.Join(contextDir, "go.mod"), []byte(clientModule), 0600); err != nil {
		return fmt.Errorf("write bridge module: %w", err)
	}

	var source strings.Builder
	fmt.Fprintf(&source, "package main\nimport (\n%q\n", clientModulePath+"/bridge/client")
	handlers := make(map[string]string, len(drivers))
	aliases := make(map[string]string)
	for index, driver := range drivers {
		pkg := packages[driver]
		alias := aliases[pkg.path]
		if alias == "" {
			alias = fmt.Sprintf("adapter%d", index)
			aliases[pkg.path] = alias
			fmt.Fprintf(&source, "%s %q\n", alias, clientModulePath+"/"+pkg.path)
		}
		handlers[driver] = alias + "." + pkg.entry
	}
	source.WriteString(")\nfunc main() { client.Main(map[string]client.Handler{\n")
	for _, name := range c.CommandNames() {
		fmt.Fprintf(&source, "%q: %s,\n", name, handlers[commands[name]])
	}
	fallbackHandler := "nil"
	if fallback != "" {
		fallbackHandler = handlers[fallback]
	}
	fmt.Fprintf(&source, "}, %s) }\n", fallbackHandler)
	data, err := format.Source([]byte(source.String()))
	if err != nil {
		return fmt.Errorf("format bridge command table: %w", err)
	}
	if err := os.WriteFile(filepath.Join(contextDir, "main.go"), data, 0600); err != nil {
		return fmt.Errorf("write bridge command table: %w", err)
	}
	return nil
}

func (c ClientConfig) stageClient(contextDir, projectDir, driver string, pkg clientPackage) error {
	if _, project := c.ProjectClients[driver]; !project {
		return copyClientSources(contextDir, pkg.path, clientSources, strings.TrimPrefix(pkg.path, "bridge/"))
	}
	root, err := os.OpenRoot(filepath.Join(projectDir, ".kplr"))
	if err != nil {
		return err
	}
	defer root.Close()
	return copyClientSources(contextDir, pkg.path, root.FS(), filepath.ToSlash(filepath.Clean(c.ProjectClients[driver])))
}

func copyClientSources(dir, target string, source fs.FS, sourceDir string) error {
	entries, err := fs.ReadDir(source, sourceDir)
	if err != nil {
		return fmt.Errorf("read source directory: %w", err)
	}
	destination := filepath.Join(dir, filepath.FromSlash(target))
	if err := os.MkdirAll(destination, 0700); err != nil {
		return err
	}
	copied := false
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".go") || entry.IsDir() {
			continue
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("bridge client source %q must be a regular file", entry.Name())
		}
		data, err := fs.ReadFile(source, sourceDir+"/"+entry.Name())
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(destination, entry.Name()), data, 0600); err != nil {
			return err
		}
		copied = true
	}
	if !copied {
		return fmt.Errorf("no Go source in %q", sourceDir)
	}
	return nil
}
