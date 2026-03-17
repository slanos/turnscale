package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// Config is the top-level gateway configuration.
type Config struct {
	Hostname string            `yaml:"hostname"`
	Tailnet  string            `yaml:"tailnet"`
	StateDir string            `yaml:"state_dir"`
	Servers  map[string]Server `yaml:"servers"`
	Policies []Policy          `yaml:"policies"`

	path string `yaml:"-"` // file path for Save()
}

// Server defines an upstream MCP backend.
type Server struct {
	URL       string `yaml:"url"`
	Transport string `yaml:"transport"`
}

// Policy defines an access control rule.
type Policy struct {
	Name      string   `yaml:"name"`
	Match     Match    `yaml:"match"`
	Allow     []string `yaml:"allow"`
	Deny      []string `yaml:"deny"`
	DenyTools []string `yaml:"deny_tools"`
}

// Match defines the identity criteria for a policy.
type Match struct {
	Identity []string `yaml:"identity"`
	Tags     []string `yaml:"tags"`
}

// Load reads and parses a gateway config file. The path is stored for Save().
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading config: %w", err)
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parsing config: %w", err)
	}

	if err := cfg.validate(); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}

	cfg.expandStateDir()
	cfg.path = path

	return &cfg, nil
}

// Save writes the current config back to the file it was loaded from.
// Creates a .bak backup before overwriting.
func (c *Config) Save() error {
	if c.path == "" {
		return fmt.Errorf("no config path set")
	}
	// Backup existing file
	if existing, err := os.ReadFile(c.path); err == nil {
		os.WriteFile(c.path+".bak", existing, 0644)
	}
	data, err := yaml.Marshal(c)
	if err != nil {
		return fmt.Errorf("marshaling config: %w", err)
	}
	return os.WriteFile(c.path, data, 0644)
}

// Path returns the file path this config was loaded from.
func (c *Config) Path() string {
	return c.path
}

func (c *Config) validate() error {
	if c.Hostname == "" {
		return fmt.Errorf("hostname is required")
	}
	if len(c.Servers) == 0 {
		return fmt.Errorf("at least one server is required")
	}
	for name, srv := range c.Servers {
		if srv.URL == "" {
			return fmt.Errorf("server %q: url is required", name)
		}
		if srv.Transport == "" {
			c.Servers[name] = Server{URL: srv.URL, Transport: "streamable-http"}
		}
	}
	return nil
}

func (c *Config) expandStateDir() {
	if c.StateDir == "" {
		c.StateDir = "~/.local/share/turnscale"
	}
	if strings.HasPrefix(c.StateDir, "~/") {
		home, err := os.UserHomeDir()
		if err == nil {
			c.StateDir = filepath.Join(home, c.StateDir[2:])
		}
	}
}
