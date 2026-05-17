package config

type Config struct {
	GitHub GitHubConfig `json:"github"`
	Zoekt  ZoektConfig  `json:"zoekt"`
	Corpus CorpusConfig `json:"corpus"`
}

type GitHubConfig struct {
	TokenEnv string `json:"tokenEnv"`
}

type ZoektConfig struct {
	Enabled  bool   `json:"enabled"`
	IndexDir string `json:"indexDir"`
}

type CorpusConfig struct {
	RepoCacheDir string `json:"repoCacheDir"`
	MetadataDB   string `json:"metadataDb"`
}

func DefaultConfig(paths Paths) Config {
	return Config{
		GitHub: GitHubConfig{
			TokenEnv: "GITHUB_TOKEN",
		},
		Zoekt: ZoektConfig{
			Enabled:  false,
			IndexDir: paths.IndexCache,
		},
		Corpus: CorpusConfig{
			RepoCacheDir: paths.RepoCache,
			MetadataDB:   paths.MetadataDB,
		},
	}
}
