package version

var (
	version   = "0.0.0-dev"
	commit    = "unknown"
	buildDate = "unknown"
)

func Get() string {
	return version
}

func GetCommit() string {
	return commit
}

func GetBuildDate() string {
	return buildDate
}
