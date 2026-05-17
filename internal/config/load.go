package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

func Load(paths Paths) (Config, error) {
	cfg := DefaultConfig(paths)

	data, err := os.ReadFile(paths.ConfigFile)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return Config{}, err
	}
	if strings.TrimSpace(string(data)) == "" {
		return cfg, nil
	}

	var fileCfg Config
	if err := json.Unmarshal(data, &fileCfg); err != nil {
		return Config{}, err
	}

	if fileCfg.GitHub.TokenEnv != "" {
		cfg.GitHub.TokenEnv = fileCfg.GitHub.TokenEnv
	}
	cfg.Zoekt.Enabled = fileCfg.Zoekt.Enabled
	if fileCfg.Zoekt.IndexDir != "" {
		cfg.Zoekt.IndexDir = expandHome(fileCfg.Zoekt.IndexDir)
	}
	if fileCfg.Corpus.RepoCacheDir != "" {
		cfg.Corpus.RepoCacheDir = expandHome(fileCfg.Corpus.RepoCacheDir)
	}
	if fileCfg.Corpus.MetadataDB != "" {
		cfg.Corpus.MetadataDB = expandHome(fileCfg.Corpus.MetadataDB)
	}

	return cfg, nil
}

func expandHome(path string) string {
	if path == "~" {
		home, err := os.UserHomeDir()
		if err == nil {
			return home
		}
		return path
	}
	if strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err == nil {
			return filepath.Join(home, strings.TrimPrefix(path, "~/"))
		}
	}
	return path
}
