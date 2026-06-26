package openproject

import (
	"fmt"
	"strings"
	"sync"
)

// Registry is a thread-safe pool of instance clients backed by a config file.
type Registry struct {
	mu         sync.RWMutex
	clients    map[string]*Client
	config     *Config
	configPath string
}

// NewRegistry builds the pool from an existing config.
func NewRegistry(configPath string, cfg *Config) *Registry {
	r := &Registry{
		clients:    make(map[string]*Client),
		config:     cfg,
		configPath: configPath,
	}
	for name, inst := range cfg.Instances {
		r.clients[name] = NewClient(inst)
	}
	return r
}

// GetClient returns the client for the given instance name.
// If instance is empty, the default instance is used.
func (r *Registry) GetClient(instance string) (*Client, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if instance == "" {
		instance = r.config.DefaultInstance
	}
	if instance == "" {
		return nil, fmt.Errorf("no instance specified and no default configured. Use op_config_add_instance to add one")
	}

	client, ok := r.clients[instance]
	if !ok {
		names := r.instanceNames()
		return nil, fmt.Errorf("instance %q not found. Available: %s", instance, strings.Join(names, ", "))
	}
	return client, nil
}

// AddInstance adds or updates an instance and persists the config.
func (r *Registry) AddInstance(name string, inst InstanceConfig) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.config.AddInstance(name, inst)
	r.clients[name] = NewClient(inst)
	return SaveConfig(r.configPath, r.config)
}

// RemoveInstance removes an instance and persists the config.
func (r *Registry) RemoveInstance(name string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if err := r.config.RemoveInstance(name); err != nil {
		return err
	}
	delete(r.clients, name)
	return SaveConfig(r.configPath, r.config)
}

// SetDefault sets the default instance and persists the config.
func (r *Registry) SetDefault(name string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if err := r.config.SetDefault(name); err != nil {
		return err
	}
	return SaveConfig(r.configPath, r.config)
}

// ListInstances returns a formatted overview of all instances (* = default).
func (r *Registry) ListInstances() string {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if len(r.config.Instances) == 0 {
		return "No instances configured. Use op_config_add_instance to add one."
	}

	var sb strings.Builder
	for name, inst := range r.config.Instances {
		marker := "  "
		if name == r.config.DefaultInstance {
			marker = "* "
		}
		fmt.Fprintf(&sb, "%s%s — %s\n", marker, name, inst.Host)
	}
	return sb.String()
}

func (r *Registry) instanceNames() []string {
	names := make([]string, 0, len(r.clients))
	for k := range r.clients {
		names = append(names, k)
	}
	return names
}
