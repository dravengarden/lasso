package config

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/pelletier/go-toml/v2"
)

// WorkspaceFile is the optional workspace identity file at the repository root.
const WorkspaceFile = "lasso.toml"

// WorkspaceConfig holds the minimal workspace-level identity metadata.
type WorkspaceConfig struct {
	Name     string   `toml:"name" json:"name"`
	Runtimes []string `toml:"runtimes" json:"runtimes"`
}

// LoadWorkspaceConfig reads lasso.toml from workspaceRoot.
func LoadWorkspaceConfig(workspaceRoot string) (*WorkspaceConfig, error) {
	path := filepath.Join(workspaceRoot, WorkspaceFile)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cfg WorkspaceConfig
	if err := toml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return &cfg, nil
}
