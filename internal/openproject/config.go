package openproject

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// InstanceConfig holds the connection details for a single OpenProject instance.
// Authentication uses an API key sent as HTTP Basic Auth (user "apikey").
type InstanceConfig struct {
	Host     string `json:"host"`
	APIKey   string `json:"apikey"`
	Insecure bool   `json:"insecure,omitempty"`
}

// Config is the on-disk configuration: a named set of instances plus a default.
type Config struct {
	DefaultInstance string                    `json:"default_instance"`
	Instances       map[string]InstanceConfig `json:"instances"`
}

// DefaultConfigPath resolves the config location, honouring OPENPROJECT_MCP_CONFIG.
func DefaultConfigPath() string {
	if p := os.Getenv("OPENPROJECT_MCP_CONFIG"); p != "" {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "config.json"
	}
	return filepath.Join(home, ".config", "openproject-mcp", "config.json")
}

// LoadConfig reads the config file. A missing file yields an empty config.
func LoadConfig(path string) (*Config, error) {
	cfg := &Config{Instances: make(map[string]InstanceConfig)}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return nil, fmt.Errorf("read config: %w", err)
	}

	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	if cfg.Instances == nil {
		cfg.Instances = make(map[string]InstanceConfig)
	}
	return cfg, nil
}

// SaveConfig persists the config with restrictive permissions (dir 0700, file 0600).
// Credentials are stored in clear text, so file permissions are the security boundary.
func SaveConfig(path string, cfg *Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	return os.WriteFile(path, data, 0600)
}

// AddInstance adds or updates an instance. The first instance becomes the default.
func (c *Config) AddInstance(name string, inst InstanceConfig) {
	c.Instances[name] = inst
	if c.DefaultInstance == "" {
		c.DefaultInstance = name
	}
}

// RemoveInstance deletes an instance and reassigns the default if necessary.
func (c *Config) RemoveInstance(name string) error {
	if _, ok := c.Instances[name]; !ok {
		return fmt.Errorf("instance %q not found", name)
	}
	delete(c.Instances, name)
	if c.DefaultInstance == name {
		c.DefaultInstance = ""
		for k := range c.Instances {
			c.DefaultInstance = k
			break
		}
	}
	return nil
}

// SetDefault marks an existing instance as the default.
func (c *Config) SetDefault(name string) error {
	if _, ok := c.Instances[name]; !ok {
		return fmt.Errorf("instance %q not found", name)
	}
	c.DefaultInstance = name
	return nil
}
