package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadMissingConfigReturnsDefaults(t *testing.T) {
	paths, err := ResolvePaths(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(paths)
	if err != nil {
		t.Fatal(err)
	}

	if cfg.GitHub.TokenEnv != "GITHUB_TOKEN" {
		t.Fatalf("token env = %q", cfg.GitHub.TokenEnv)
	}
	if cfg.Corpus.RepoCacheDir != paths.RepoCache {
		t.Fatalf("repo cache = %q, want %q", cfg.Corpus.RepoCacheDir, paths.RepoCache)
	}
}

func TestLoadConfigMergesWithDefaults(t *testing.T) {
	dir := t.TempDir()
	paths, err := ResolvePaths(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(paths.ConfigFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.ConfigFile, []byte(`{"github":{"tokenEnv":"TEST_GITHUB_TOKEN"},"zoekt":{"enabled":true}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(paths)
	if err != nil {
		t.Fatal(err)
	}

	if cfg.GitHub.TokenEnv != "TEST_GITHUB_TOKEN" {
		t.Fatalf("token env = %q", cfg.GitHub.TokenEnv)
	}
	if !cfg.Zoekt.Enabled {
		t.Fatal("zoekt enabled = false")
	}
	if cfg.Zoekt.IndexDir != paths.IndexCache {
		t.Fatalf("zoekt index dir = %q, want %q", cfg.Zoekt.IndexDir, paths.IndexCache)
	}
}
