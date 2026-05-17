package config

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestResolvePathsWithOverride(t *testing.T) {
	paths, err := ResolvePaths("/tmp/githubcodesearch-test")
	if err != nil {
		t.Fatal(err)
	}

	if paths.ConfigFile != "/tmp/githubcodesearch-test/config.json" {
		t.Fatalf("ConfigFile = %q", paths.ConfigFile)
	}
	if paths.RepoCache != "/tmp/githubcodesearch-test/cache/repos" {
		t.Fatalf("RepoCache = %q", paths.RepoCache)
	}
	if paths.IndexCache != "/tmp/githubcodesearch-test/cache/zoekt" {
		t.Fatalf("IndexCache = %q", paths.IndexCache)
	}
}

func TestResolvePathsDefault(t *testing.T) {
	paths, err := ResolvePaths("")
	if err != nil {
		t.Fatal(err)
	}

	if !strings.HasSuffix(paths.ConfigDir, filepath.Join(".githubcodesearch")) {
		t.Fatalf("ConfigDir = %q", paths.ConfigDir)
	}
	if !strings.HasSuffix(paths.MetadataDB, filepath.Join(".githubcodesearch", "cache", "metadata.sqlite")) {
		t.Fatalf("MetadataDB = %q", paths.MetadataDB)
	}
}

func TestDefaultConfig(t *testing.T) {
	paths, err := ResolvePaths("/tmp/githubcodesearch-test")
	if err != nil {
		t.Fatal(err)
	}
	cfg := DefaultConfig(paths)
	if cfg.GitHub.TokenEnv != "GITHUB_TOKEN" {
		t.Fatalf("TokenEnv = %q", cfg.GitHub.TokenEnv)
	}
	if cfg.Zoekt.Enabled {
		t.Fatal("Zoekt should be disabled in the default config")
	}
	if cfg.Corpus.RepoCacheDir != paths.RepoCache {
		t.Fatalf("RepoCacheDir = %q", cfg.Corpus.RepoCacheDir)
	}
}
