package corpus

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Evidence struct {
	Hit              EvidenceHit `json:"hit"`
	ContextLineStart int         `json:"contextLineStart"`
	ContextLineEnd   int         `json:"contextLineEnd"`
	ContextSnippet   string      `json:"contextSnippet"`
}

func ReadEvidence(hit EvidenceHit, contextLines int) (Evidence, error) {
	if contextLines < 0 {
		contextLines = 0
	}
	if strings.TrimSpace(hit.LocalPath) == "" {
		return Evidence{}, fmt.Errorf("hit has no local path")
	}
	cleanPath := filepath.Clean(hit.LocalPath)
	file, err := os.Open(cleanPath)
	if err != nil {
		return Evidence{}, err
	}
	defer file.Close()

	start := hit.LineStart - contextLines
	if start < 1 {
		start = 1
	}
	end := hit.LineEnd + contextLines
	if end < start {
		end = start
	}

	var lines []string
	lineNumber := 0
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		lineNumber++
		if lineNumber < start {
			continue
		}
		if lineNumber > end {
			break
		}
		lines = append(lines, scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		return Evidence{}, err
	}
	if len(lines) == 0 {
		return Evidence{}, fmt.Errorf("line span %d-%d not found in %s", start, end, cleanPath)
	}
	return Evidence{
		Hit:              hit,
		ContextLineStart: start,
		ContextLineEnd:   start + len(lines) - 1,
		ContextSnippet:   strings.Join(lines, "\n"),
	}, nil
}
