package corpus

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type AcquireOptions struct {
	RepoCacheDir string
	CandidateIDs []string
	MaxRepos     int
	MaxBytes     int64
}

func Acquire(ctx context.Context, store *Store, opts AcquireOptions) ([]AcquiredRepository, error) {
	if store == nil {
		return nil, fmt.Errorf("store is required")
	}
	if strings.TrimSpace(opts.RepoCacheDir) == "" {
		return nil, fmt.Errorf("repository cache directory is required")
	}
	if len(opts.CandidateIDs) == 0 {
		return nil, fmt.Errorf("candidateIds is required")
	}
	maxRepos := opts.MaxRepos
	if maxRepos < 1 {
		maxRepos = 25
	}
	if err := os.MkdirAll(opts.RepoCacheDir, 0o755); err != nil {
		return nil, err
	}

	results := make([]AcquiredRepository, 0, len(opts.CandidateIDs))
	var usedBytes int64
	for i, candidateID := range opts.CandidateIDs {
		if i >= maxRepos {
			results = append(results, AcquiredRepository{
				CandidateID: strings.TrimSpace(candidateID),
				Status:      "skipped",
				Error:       "maxRepos limit reached",
			})
			continue
		}

		candidate, err := store.ResolveCandidate(candidateID)
		if err != nil {
			results = append(results, AcquiredRepository{
				CandidateID: strings.TrimSpace(candidateID),
				Status:      "error",
				Error:       err.Error(),
				AcquiredAt:  nowString(),
			})
			continue
		}
		if opts.MaxBytes > 0 && candidate.SizeKB > 0 && usedBytes+int64(candidate.SizeKB)*1024 > opts.MaxBytes {
			results = append(results, AcquiredRepository{
				CandidateID: candidate.ID,
				FullName:    candidate.FullName,
				CloneURL:    candidate.CloneURL,
				Status:      "skipped",
				Error:       "maxBytes limit reached before clone",
				AcquiredAt:  nowString(),
			})
			continue
		}

		result := acquireOne(ctx, opts.RepoCacheDir, candidate)
		if result.Status == "cloned" || result.Status == "updated" {
			usedBytes += result.SizeBytes
		}
		if err := store.SaveAcquisition(result); err != nil {
			result.Status = "error"
			result.Error = err.Error()
		}
		results = append(results, result)
	}
	return results, nil
}

func acquireOne(ctx context.Context, repoCacheDir string, candidate CandidateRecord) AcquiredRepository {
	result := AcquiredRepository{
		CandidateID: candidate.ID,
		FullName:    candidate.FullName,
		CloneURL:    candidate.CloneURL,
		Path:        RepositoryPath(repoCacheDir, candidate.FullName),
		AcquiredAt:  nowString(),
	}
	if strings.TrimSpace(candidate.CloneURL) == "" {
		result.Status = "error"
		result.Error = "candidate has no clone URL"
		return result
	}
	if err := validateFullName(candidate.FullName); err != nil {
		result.Status = "error"
		result.Error = err.Error()
		return result
	}

	if info, err := os.Stat(result.Path); err == nil {
		if !info.IsDir() {
			result.Status = "error"
			result.Error = "repository path exists and is not a directory"
			return result
		}
		if _, err := os.Stat(filepath.Join(result.Path, ".git")); err != nil {
			result.Status = "error"
			result.Error = "repository path exists but is not a git working tree"
			return result
		}
		if err := fetchExisting(ctx, result.Path, candidate.DefaultBranch); err != nil {
			result.Status = "error"
			result.Error = err.Error()
			return result
		}
		result.Status = "updated"
	} else if os.IsNotExist(err) {
		if err := os.MkdirAll(filepath.Dir(result.Path), 0o755); err != nil {
			result.Status = "error"
			result.Error = err.Error()
			return result
		}
		if err := cloneFresh(ctx, candidate.CloneURL, result.Path, candidate.DefaultBranch); err != nil {
			result.Status = "error"
			result.Error = err.Error()
			return result
		}
		result.Status = "cloned"
	} else {
		result.Status = "error"
		result.Error = err.Error()
		return result
	}

	commit, err := gitOutput(ctx, result.Path, "rev-parse", "HEAD")
	if err != nil {
		result.Status = "error"
		result.Error = err.Error()
		return result
	}
	result.CommitSHA = strings.TrimSpace(commit)
	result.SizeBytes = dirSize(result.Path)
	return result
}

func RepositoryPath(repoCacheDir, fullName string) string {
	parts := strings.Split(fullName, "/")
	if len(parts) != 2 {
		return filepath.Join(repoCacheDir, "invalid", sanitizeSegment(fullName))
	}
	return filepath.Join(repoCacheDir, "github", sanitizeSegment(parts[0]), sanitizeSegment(parts[1]))
}

func cloneFresh(ctx context.Context, cloneURL, path, defaultBranch string) error {
	args := []string{"clone", "--depth=1"}
	if strings.TrimSpace(defaultBranch) != "" {
		args = append(args, "--branch", strings.TrimSpace(defaultBranch), "--single-branch")
	}
	args = append(args, cloneURL, path)
	return runGit(ctx, "", args...)
}

func fetchExisting(ctx context.Context, path, defaultBranch string) error {
	if strings.TrimSpace(defaultBranch) == "" {
		if err := runGit(ctx, path, "fetch", "--depth=1", "origin"); err != nil {
			return err
		}
		return runGit(ctx, path, "checkout", "--force", "HEAD")
	}
	branch := strings.TrimSpace(defaultBranch)
	if err := runGit(ctx, path, "fetch", "--depth=1", "origin", branch); err != nil {
		return err
	}
	return runGit(ctx, path, "checkout", "--force", "FETCH_HEAD")
}

func runGit(ctx context.Context, dir string, args ...string) error {
	_, err := gitOutput(ctx, dir, args...)
	return err
}

func gitOutput(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		message := strings.TrimSpace(stderr.String())
		if message == "" {
			message = strings.TrimSpace(stdout.String())
		}
		if message == "" {
			message = err.Error()
		}
		return "", fmt.Errorf("git %s failed: %s", strings.Join(args, " "), message)
	}
	return stdout.String(), nil
}

func dirSize(root string) int64 {
	var total int64
	_ = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err == nil {
			total += info.Size()
		}
		return nil
	})
	return total
}

func sanitizeSegment(value string) string {
	value = strings.TrimSpace(value)
	var b strings.Builder
	for _, r := range value {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '_' || r == '-' {
			b.WriteRune(r)
			continue
		}
		b.WriteByte('_')
	}
	text := b.String()
	if text == "" || text == "." || text == ".." {
		return "_"
	}
	return text
}

func nowString() string {
	return time.Now().UTC().Format(time.RFC3339)
}
