package corpus

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"strings"
)

type Status struct {
	DiscoveredRepoCount int    `json:"discoveredRepoCount"`
	RepoCount           int    `json:"repoCount"`
	IndexedRepoCount    int    `json:"indexedRepoCount"`
	State               string `json:"state"`
}

type Candidate struct {
	ID          string `json:"id"`
	Source      string `json:"source"`
	Repository  string `json:"repository,omitempty"`
	URL         string `json:"url,omitempty"`
	Description string `json:"description,omitempty"`
}

type CandidateRecord struct {
	ID            string
	Source        string
	FullName      string
	Description   string
	URL           string
	HTMLURL       string
	CloneURL      string
	DefaultBranch string
	Language      string
	Topics        []string
	Stars         int
	Forks         int
	OpenIssues    int
	SizeKB        int
	PushedAt      string
	UpdatedAt     string
	Archived      bool
	Fork          bool
	Score         float64
}

type DiscoveryRun struct {
	Source            string
	Query             string
	BuiltQuery        string
	TotalCount        int
	IncompleteResults bool
	ReturnedCount     int
}

type AcquiredRepository struct {
	CandidateID string `json:"candidateId"`
	FullName    string `json:"fullName"`
	CloneURL    string `json:"cloneUrl"`
	Path        string `json:"path"`
	CommitSHA   string `json:"commit"`
	Status      string `json:"status"`
	Error       string `json:"error,omitempty"`
	SizeBytes   int64  `json:"sizeBytes,omitempty"`
	AcquiredAt  string `json:"acquiredAt,omitempty"`
}

type EvidenceHit struct {
	ID             string                 `json:"id"`
	Tool           string                 `json:"tool"`
	Repository     string                 `json:"repository"`
	CommitSHA      string                 `json:"commit"`
	Path           string                 `json:"path"`
	LocalPath      string                 `json:"localPath,omitempty"`
	LineStart      int                    `json:"lineStart"`
	LineEnd        int                    `json:"lineEnd"`
	Snippet        string                 `json:"snippet"`
	Classification map[string]interface{} `json:"classification,omitempty"`
	Confidence     float64                `json:"confidence,omitempty"`
	CreatedAt      string                 `json:"createdAt,omitempty"`
}

func StableHitID(tool, repository, commit, path string, lineStart, lineEnd int, discriminator string) string {
	normalized := strings.Join([]string{
		tool,
		repository,
		commit,
		filepath.ToSlash(path),
		intString(lineStart),
		intString(lineEnd),
		discriminator,
	}, "\x00")
	sum := sha256.Sum256([]byte(normalized))
	return "hit:" + hex.EncodeToString(sum[:12])
}

func intString(value int) string {
	if value == 0 {
		return "0"
	}
	negative := value < 0
	if negative {
		value = -value
	}
	var buf [20]byte
	i := len(buf)
	for value > 0 {
		i--
		buf[i] = byte('0' + value%10)
		value /= 10
	}
	if negative {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
