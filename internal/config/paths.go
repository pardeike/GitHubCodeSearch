package config

import (
	"os"
	"path/filepath"
)

const defaultDirName = ".githubcodesearch"

type Paths struct {
	ConfigDir  string `json:"configDir"`
	ConfigFile string `json:"configFile"`
	CacheRoot  string `json:"cacheRoot"`
	RepoCache  string `json:"repoCache"`
	IndexCache string `json:"indexCache"`
	MetadataDB string `json:"metadataDb"`
}

func ResolvePaths(configDir string) (Paths, error) {
	if configDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return Paths{}, err
		}
		configDir = filepath.Join(home, defaultDirName)
	}

	cacheRoot := filepath.Join(configDir, "cache")
	return Paths{
		ConfigDir:  configDir,
		ConfigFile: filepath.Join(configDir, "config.json"),
		CacheRoot:  cacheRoot,
		RepoCache:  filepath.Join(cacheRoot, "repos"),
		IndexCache: filepath.Join(cacheRoot, "zoekt"),
		MetadataDB: filepath.Join(cacheRoot, "metadata.sqlite"),
	}, nil
}
