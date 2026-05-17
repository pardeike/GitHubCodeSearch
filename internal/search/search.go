package search

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/pardeike/githubcodesearch/internal/corpus"
)

type BackendStatus struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"`
}

func PlannedZoektStatus() BackendStatus {
	return BackendStatus{
		Name:   "zoekt",
		Status: "deferred",
		Detail: "Zoekt remains the planned indexing backend; this build searches acquired working trees with ripgrep.",
	}
}

func RipgrepStatus() BackendStatus {
	path, err := exec.LookPath("rg")
	if err != nil {
		return BackendStatus{
			Name:   "ripgrep",
			Status: "missing",
			Detail: "Install rg/ripgrep or configure a future index backend before code_search can run.",
		}
	}
	return BackendStatus{
		Name:   "ripgrep",
		Status: "available",
		Detail: path,
	}
}

type Options struct {
	Query string
	Mode  string
	Repo  string
	Path  string
	Limit int
}

type Result struct {
	Backend      BackendStatus
	Repositories []corpus.AcquiredRepository
	Hits         []corpus.EvidenceHit
	Limit        int
	Limited      bool
}

func CodeSearch(ctx context.Context, store *corpus.Store, opts Options) (Result, error) {
	if strings.TrimSpace(opts.Query) == "" {
		return Result{}, fmt.Errorf("query is required")
	}
	mode := strings.TrimSpace(opts.Mode)
	if mode == "" {
		mode = "literal"
	}
	if mode != "literal" && mode != "regexp" {
		return Result{}, fmt.Errorf("unsupported search mode: %s", mode)
	}
	opts.Mode = mode
	opts.Query = strings.TrimSpace(opts.Query)
	limit := normalizeLimit(opts.Limit)
	backend := RipgrepStatus()
	if backend.Status != "available" {
		return Result{Backend: backend, Limit: limit}, fmt.Errorf("ripgrep is not available")
	}

	repos, err := store.ListAcquired(opts.Repo)
	if err != nil {
		return Result{}, err
	}
	result := Result{
		Backend:      backend,
		Repositories: repos,
		Limit:        limit,
	}
	for _, repo := range repos {
		if len(result.Hits) >= limit {
			result.Limited = true
			break
		}
		hits, limited, err := searchRepo(ctx, store, repo, opts, limit-len(result.Hits))
		if err != nil {
			return result, err
		}
		result.Hits = append(result.Hits, hits...)
		if limited {
			result.Limited = true
			break
		}
	}
	return result, nil
}

func searchRepo(ctx context.Context, store *corpus.Store, repo corpus.AcquiredRepository, opts Options, remaining int) ([]corpus.EvidenceHit, bool, error) {
	if remaining <= 0 {
		return nil, true, nil
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	args := []string{"--json", "--line-number", "--color=never", "--no-messages"}
	if strings.TrimSpace(opts.Mode) == "" || opts.Mode == "literal" {
		args = append(args, "-F")
	}
	if isGlobFilter(opts.Path) {
		args = append(args, "--glob", opts.Path)
	}
	args = append(args, "--", opts.Query, ".")

	cmd := exec.CommandContext(runCtx, "rg", args...)
	cmd.Dir = repo.Path
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, false, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return nil, false, err
	}

	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	hits := make([]corpus.EvidenceHit, 0, remaining)
	limited := false
	pathFilter := filepath.ToSlash(strings.TrimSpace(opts.Path))
	for scanner.Scan() {
		var event rgEvent
		if err := json.Unmarshal(scanner.Bytes(), &event); err != nil {
			continue
		}
		if event.Type != "match" {
			continue
		}
		relPath := strings.TrimPrefix(filepath.ToSlash(event.Data.Path.Text), "./")
		if pathFilter != "" && !isGlobFilter(pathFilter) && !strings.Contains(relPath, pathFilter) {
			continue
		}
		lineNumber := event.Data.LineNumber
		if lineNumber < 1 {
			lineNumber = 1
		}
		snippet := strings.TrimRight(event.Data.Lines.Text, "\r\n")
		hit := corpus.EvidenceHit{
			ID:         corpus.StableHitID("code_search", repo.FullName, repo.CommitSHA, relPath, lineNumber, lineNumber, opts.Query+"|"+opts.Mode),
			Tool:       "code_search",
			Repository: repo.FullName,
			CommitSHA:  repo.CommitSHA,
			Path:       relPath,
			LocalPath:  filepath.Join(repo.Path, filepath.FromSlash(relPath)),
			LineStart:  lineNumber,
			LineEnd:    lineNumber,
			Snippet:    snippet,
			Confidence: 1,
		}
		if err := store.SaveHit(hit); err != nil {
			cancel()
			_ = cmd.Wait()
			return nil, false, err
		}
		hits = append(hits, hit)
		if len(hits) >= remaining {
			limited = true
			cancel()
			break
		}
	}
	if err := scanner.Err(); err != nil && !errors.Is(runCtx.Err(), context.Canceled) {
		cancel()
		_ = cmd.Wait()
		return hits, limited, err
	}

	err = cmd.Wait()
	if err != nil && !limited {
		if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == 1 {
			return hits, false, nil
		}
		message := strings.TrimSpace(stderr.String())
		if message == "" {
			message = err.Error()
		}
		return hits, false, fmt.Errorf("rg failed in %s: %s", repo.FullName, message)
	}
	return hits, limited, nil
}

type rgEvent struct {
	Type string `json:"type"`
	Data struct {
		Path struct {
			Text string `json:"text"`
		} `json:"path"`
		Lines struct {
			Text string `json:"text"`
		} `json:"lines"`
		LineNumber int `json:"line_number"`
	} `json:"data"`
}

func normalizeLimit(limit int) int {
	if limit < 1 {
		return 50
	}
	if limit > 500 {
		return 500
	}
	return limit
}

func isGlobFilter(value string) bool {
	return strings.ContainsAny(value, "*?[]{}")
}
