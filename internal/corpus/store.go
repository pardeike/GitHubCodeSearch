package corpus

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

var ErrNotFound = errors.New("not found")

type Store struct {
	db     *sql.DB
	dbPath string
}

func OpenStore(dbPath string) (*Store, error) {
	if strings.TrimSpace(dbPath) == "" {
		return nil, fmt.Errorf("metadata database path is required")
	}
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)

	store := &Store{db: db, dbPath: dbPath}
	if err := store.ensureSchema(); err != nil {
		db.Close()
		return nil, err
	}
	return store, nil
}

func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) DBPath() string {
	if s == nil {
		return ""
	}
	return s.dbPath
}

func (s *Store) ensureSchema() error {
	stmts := []string{
		`PRAGMA foreign_keys = ON`,
		`CREATE TABLE IF NOT EXISTS discovered_repositories (
			id TEXT PRIMARY KEY,
			source TEXT NOT NULL,
			full_name TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			api_url TEXT NOT NULL DEFAULT '',
			html_url TEXT NOT NULL DEFAULT '',
			clone_url TEXT NOT NULL DEFAULT '',
			default_branch TEXT NOT NULL DEFAULT '',
			language TEXT NOT NULL DEFAULT '',
			topics_json TEXT NOT NULL DEFAULT '[]',
			stars INTEGER NOT NULL DEFAULT 0,
			forks INTEGER NOT NULL DEFAULT 0,
			open_issues INTEGER NOT NULL DEFAULT 0,
			size_kb INTEGER NOT NULL DEFAULT 0,
			pushed_at TEXT NOT NULL DEFAULT '',
			updated_at TEXT NOT NULL DEFAULT '',
			archived INTEGER NOT NULL DEFAULT 0,
			fork INTEGER NOT NULL DEFAULT 0,
			score REAL NOT NULL DEFAULT 0,
			last_seen_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS discovery_runs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			source TEXT NOT NULL,
			query TEXT NOT NULL,
			built_query TEXT NOT NULL,
			total_count INTEGER NOT NULL DEFAULT 0,
			incomplete_results INTEGER NOT NULL DEFAULT 0,
			returned_count INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS discovery_candidates (
			run_id INTEGER NOT NULL,
			candidate_id TEXT NOT NULL,
			rank INTEGER NOT NULL,
			score REAL NOT NULL DEFAULT 0,
			PRIMARY KEY (run_id, candidate_id),
			FOREIGN KEY (run_id) REFERENCES discovery_runs(id) ON DELETE CASCADE,
			FOREIGN KEY (candidate_id) REFERENCES discovered_repositories(id) ON DELETE CASCADE
		)`,
		`CREATE TABLE IF NOT EXISTS acquired_repositories (
			candidate_id TEXT PRIMARY KEY,
			full_name TEXT NOT NULL,
			clone_url TEXT NOT NULL DEFAULT '',
			path TEXT NOT NULL,
			commit_sha TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL,
			error TEXT NOT NULL DEFAULT '',
			size_bytes INTEGER NOT NULL DEFAULT 0,
			acquired_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS search_hits (
			hit_id TEXT PRIMARY KEY,
			tool TEXT NOT NULL,
			repository TEXT NOT NULL,
			commit_sha TEXT NOT NULL,
			path TEXT NOT NULL,
			local_path TEXT NOT NULL DEFAULT '',
			line_start INTEGER NOT NULL,
			line_end INTEGER NOT NULL,
			snippet TEXT NOT NULL,
			classification_json TEXT NOT NULL DEFAULT '{}',
			confidence REAL NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL
		)`,
	}
	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) Status() (Status, error) {
	var status Status
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM discovered_repositories`).Scan(&status.DiscoveredRepoCount); err != nil {
		return Status{}, err
	}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM acquired_repositories WHERE status IN ('cloned', 'updated', 'ready')`).Scan(&status.RepoCount); err != nil {
		return Status{}, err
	}
	status.IndexedRepoCount = 0
	switch {
	case status.RepoCount > 0:
		status.State = "ready"
	case status.DiscoveredRepoCount > 0:
		status.State = "discovered"
	default:
		status.State = "empty"
	}
	return status, nil
}

func (s *Store) RecordDiscovery(run DiscoveryRun, candidates []CandidateRecord) (int64, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	now := time.Now().UTC().Format(time.RFC3339)
	result, err := tx.Exec(
		`INSERT INTO discovery_runs (source, query, built_query, total_count, incomplete_results, returned_count, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		run.Source, run.Query, run.BuiltQuery, run.TotalCount, boolInt(run.IncompleteResults), run.ReturnedCount, now,
	)
	if err != nil {
		return 0, err
	}
	runID, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}
	for i, candidate := range candidates {
		if err := upsertCandidateTx(tx, candidate, now); err != nil {
			return 0, err
		}
		if _, err := tx.Exec(
			`INSERT OR REPLACE INTO discovery_candidates (run_id, candidate_id, rank, score)
			 VALUES (?, ?, ?, ?)`,
			runID, candidate.ID, i+1, candidate.Score,
		); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return runID, nil
}

func (s *Store) UpsertCandidate(candidate CandidateRecord) error {
	now := time.Now().UTC().Format(time.RFC3339)
	return upsertCandidateTx(s.db, candidate, now)
}

type execer interface {
	Exec(query string, args ...interface{}) (sql.Result, error)
}

func upsertCandidateTx(db execer, candidate CandidateRecord, seenAt string) error {
	if strings.TrimSpace(candidate.ID) == "" {
		return fmt.Errorf("candidate id is required")
	}
	if strings.TrimSpace(candidate.FullName) == "" {
		return fmt.Errorf("candidate full name is required")
	}
	if candidate.Source == "" {
		candidate.Source = "github"
	}
	topics, err := json.Marshal(candidate.Topics)
	if err != nil {
		return err
	}
	_, err = db.Exec(
		`INSERT INTO discovered_repositories (
			id, source, full_name, description, api_url, html_url, clone_url, default_branch,
			language, topics_json, stars, forks, open_issues, size_kb, pushed_at, updated_at,
			archived, fork, score, last_seen_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			source = excluded.source,
			full_name = excluded.full_name,
			description = excluded.description,
			api_url = excluded.api_url,
			html_url = excluded.html_url,
			clone_url = excluded.clone_url,
			default_branch = excluded.default_branch,
			language = excluded.language,
			topics_json = excluded.topics_json,
			stars = excluded.stars,
			forks = excluded.forks,
			open_issues = excluded.open_issues,
			size_kb = excluded.size_kb,
			pushed_at = excluded.pushed_at,
			updated_at = excluded.updated_at,
			archived = excluded.archived,
			fork = excluded.fork,
			score = excluded.score,
			last_seen_at = excluded.last_seen_at`,
		candidate.ID, candidate.Source, candidate.FullName, candidate.Description, candidate.URL,
		candidate.HTMLURL, candidate.CloneURL, candidate.DefaultBranch, candidate.Language,
		string(topics), candidate.Stars, candidate.Forks, candidate.OpenIssues, candidate.SizeKB,
		candidate.PushedAt, candidate.UpdatedAt, boolInt(candidate.Archived), boolInt(candidate.Fork),
		candidate.Score, seenAt,
	)
	return err
}

func (s *Store) ResolveCandidate(id string) (CandidateRecord, error) {
	candidate, err := s.getCandidate(id)
	if err == nil {
		return candidate, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return CandidateRecord{}, err
	}
	return CandidateFromID(id)
}

func (s *Store) getCandidate(id string) (CandidateRecord, error) {
	row := s.db.QueryRow(
		`SELECT id, source, full_name, description, api_url, html_url, clone_url, default_branch,
			language, topics_json, stars, forks, open_issues, size_kb, pushed_at, updated_at,
			archived, fork, score
		 FROM discovered_repositories WHERE id = ?`,
		id,
	)
	var candidate CandidateRecord
	var topicsJSON string
	var archived, fork int
	err := row.Scan(
		&candidate.ID, &candidate.Source, &candidate.FullName, &candidate.Description, &candidate.URL,
		&candidate.HTMLURL, &candidate.CloneURL, &candidate.DefaultBranch, &candidate.Language,
		&topicsJSON, &candidate.Stars, &candidate.Forks, &candidate.OpenIssues, &candidate.SizeKB,
		&candidate.PushedAt, &candidate.UpdatedAt, &archived, &fork, &candidate.Score,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return CandidateRecord{}, ErrNotFound
	}
	if err != nil {
		return CandidateRecord{}, err
	}
	_ = json.Unmarshal([]byte(topicsJSON), &candidate.Topics)
	candidate.Archived = archived != 0
	candidate.Fork = fork != 0
	return candidate, nil
}

func CandidateFromID(id string) (CandidateRecord, error) {
	text := strings.TrimSpace(id)
	if !strings.HasPrefix(text, "github:") {
		return CandidateRecord{}, fmt.Errorf("unknown candidate id %q; expected github:owner/repo", id)
	}
	fullName := strings.TrimPrefix(text, "github:")
	if err := validateFullName(fullName); err != nil {
		return CandidateRecord{}, err
	}
	return CandidateRecord{
		ID:       text,
		Source:   "github",
		FullName: fullName,
		HTMLURL:  "https://github.com/" + fullName,
		CloneURL: "https://github.com/" + fullName + ".git",
	}, nil
}

func validateFullName(fullName string) error {
	parts := strings.Split(fullName, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return fmt.Errorf("repository full name must be owner/name: %q", fullName)
	}
	for _, part := range parts {
		if part == "." || part == ".." || strings.Contains(part, string(filepath.Separator)) {
			return fmt.Errorf("invalid repository path segment %q", part)
		}
	}
	return nil
}

func (s *Store) SaveAcquisition(repo AcquiredRepository) error {
	if strings.TrimSpace(repo.CandidateID) == "" {
		return fmt.Errorf("candidate id is required")
	}
	if strings.TrimSpace(repo.FullName) == "" {
		return fmt.Errorf("full name is required")
	}
	if strings.TrimSpace(repo.AcquiredAt) == "" {
		repo.AcquiredAt = time.Now().UTC().Format(time.RFC3339)
	}
	_, err := s.db.Exec(
		`INSERT INTO acquired_repositories (candidate_id, full_name, clone_url, path, commit_sha, status, error, size_bytes, acquired_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(candidate_id) DO UPDATE SET
			full_name = excluded.full_name,
			clone_url = excluded.clone_url,
			path = excluded.path,
			commit_sha = excluded.commit_sha,
			status = excluded.status,
			error = excluded.error,
			size_bytes = excluded.size_bytes,
			acquired_at = excluded.acquired_at`,
		repo.CandidateID, repo.FullName, repo.CloneURL, repo.Path, repo.CommitSHA, repo.Status,
		repo.Error, repo.SizeBytes, repo.AcquiredAt,
	)
	return err
}

func (s *Store) ListAcquired(repoFilter string) ([]AcquiredRepository, error) {
	filter := strings.TrimSpace(repoFilter)
	query := `SELECT candidate_id, full_name, clone_url, path, commit_sha, status, error, size_bytes, acquired_at
		FROM acquired_repositories
		WHERE status IN ('cloned', 'updated', 'ready')`
	args := []interface{}{}
	if filter != "" {
		query += ` AND (full_name = ? OR full_name LIKE ? OR candidate_id = ?)`
		args = append(args, filter, "%"+filter+"%", filter)
	}
	query += ` ORDER BY full_name`
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var repos []AcquiredRepository
	for rows.Next() {
		var repo AcquiredRepository
		if err := rows.Scan(&repo.CandidateID, &repo.FullName, &repo.CloneURL, &repo.Path, &repo.CommitSHA, &repo.Status, &repo.Error, &repo.SizeBytes, &repo.AcquiredAt); err != nil {
			return nil, err
		}
		repos = append(repos, repo)
	}
	return repos, rows.Err()
}

func (s *Store) SaveHit(hit EvidenceHit) error {
	if strings.TrimSpace(hit.ID) == "" {
		return fmt.Errorf("hit id is required")
	}
	if strings.TrimSpace(hit.CreatedAt) == "" {
		hit.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	classification := "{}"
	if len(hit.Classification) > 0 {
		data, err := json.Marshal(hit.Classification)
		if err != nil {
			return err
		}
		classification = string(data)
	}
	_, err := s.db.Exec(
		`INSERT INTO search_hits (
			hit_id, tool, repository, commit_sha, path, local_path, line_start, line_end,
			snippet, classification_json, confidence, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(hit_id) DO UPDATE SET
			tool = excluded.tool,
			repository = excluded.repository,
			commit_sha = excluded.commit_sha,
			path = excluded.path,
			local_path = excluded.local_path,
			line_start = excluded.line_start,
			line_end = excluded.line_end,
			snippet = excluded.snippet,
			classification_json = excluded.classification_json,
			confidence = excluded.confidence,
			created_at = excluded.created_at`,
		hit.ID, hit.Tool, hit.Repository, hit.CommitSHA, hit.Path, hit.LocalPath,
		hit.LineStart, hit.LineEnd, hit.Snippet, classification, hit.Confidence, hit.CreatedAt,
	)
	return err
}

func (s *Store) GetHit(id string) (EvidenceHit, error) {
	row := s.db.QueryRow(
		`SELECT hit_id, tool, repository, commit_sha, path, local_path, line_start, line_end,
			snippet, classification_json, confidence, created_at
		 FROM search_hits WHERE hit_id = ?`,
		strings.TrimSpace(id),
	)
	var hit EvidenceHit
	var classification string
	err := row.Scan(&hit.ID, &hit.Tool, &hit.Repository, &hit.CommitSHA, &hit.Path, &hit.LocalPath,
		&hit.LineStart, &hit.LineEnd, &hit.Snippet, &classification, &hit.Confidence, &hit.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return EvidenceHit{}, ErrNotFound
	}
	if err != nil {
		return EvidenceHit{}, err
	}
	_ = json.Unmarshal([]byte(classification), &hit.Classification)
	return hit, nil
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}
