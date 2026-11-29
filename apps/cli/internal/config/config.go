package config

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/cofy-x/axern/sdk/go/clientconfig"
)

func Save(path string, cfg *clientconfig.File) error {
	if path == "" {
		path = clientconfig.DefaultPath()
	}
	if cfg == nil {
		cfg = &clientconfig.File{}
	}
	if cfg.Contexts == nil {
		cfg.Contexts = map[string]*clientconfig.Context{}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return err
	}
	return os.Chmod(path, 0o600)
}
