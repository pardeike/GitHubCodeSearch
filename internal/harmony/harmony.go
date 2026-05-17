package harmony

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pardeike/githubcodesearch/internal/corpus"
)

type Options struct {
	TargetType   string
	TargetMethod string
	PatchKind    string
	SkipOriginal bool
	Repo         string
	Path         string
	Limit        int
}

type Result struct {
	Repositories []corpus.AcquiredRepository
	Hits         []corpus.EvidenceHit
	Limit        int
	Limited      bool
}

type candidate struct {
	lineStart      int
	lineEnd        int
	snippet        string
	patchMethod    string
	returnType     string
	skipBehavior   string
	confidence     float64
	source         string
	classification map[string]interface{}
}

var methodDecl = regexp.MustCompile(`(?m)^\s*(?:(?:public|private|internal|protected|static|sealed|unsafe|async|extern|partial|new|virtual|override)\s+)*(?P<return>[A-Za-z_][\w.<>,\[\]? ]*)\s+(?P<name>[A-Za-z_]\w*)\s*\(`)

func FindPatches(ctx context.Context, store *corpus.Store, opts Options) (Result, error) {
	if strings.TrimSpace(opts.TargetType) == "" {
		return Result{}, fmt.Errorf("targetType is required")
	}
	if strings.TrimSpace(opts.TargetMethod) == "" {
		return Result{}, fmt.Errorf("targetMethod is required")
	}
	if strings.TrimSpace(opts.PatchKind) == "" {
		opts.PatchKind = "Prefix"
	}
	if opts.Limit < 1 {
		opts.Limit = 50
	}
	if opts.Limit > 500 {
		opts.Limit = 500
	}

	repos, err := store.ListAcquired(opts.Repo)
	if err != nil {
		return Result{}, err
	}
	result := Result{
		Repositories: repos,
		Limit:        opts.Limit,
	}
	seen := map[string]bool{}
	for _, repo := range repos {
		if len(result.Hits) >= opts.Limit {
			result.Limited = true
			break
		}
		err := filepath.WalkDir(repo.Path, func(path string, entry os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if entry.IsDir() {
				if entry.Name() == ".git" {
					return filepath.SkipDir
				}
				return nil
			}
			if len(result.Hits) >= opts.Limit {
				result.Limited = true
				return filepath.SkipAll
			}
			if !strings.EqualFold(filepath.Ext(path), ".cs") {
				return nil
			}
			rel, err := filepath.Rel(repo.Path, path)
			if err != nil {
				return nil
			}
			rel = filepath.ToSlash(rel)
			if !pathMatches(rel, opts.Path) {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return nil
			}
			for _, match := range analyzeFile(string(data), opts) {
				key := fmt.Sprintf("%s:%s:%d:%d:%s", repo.FullName, rel, match.lineStart, match.lineEnd, match.source)
				if seen[key] {
					continue
				}
				seen[key] = true
				hit := corpus.EvidenceHit{
					ID:             corpus.StableHitID("harmony_find_patches", repo.FullName, repo.CommitSHA, rel, match.lineStart, match.lineEnd, match.patchMethod+"|"+match.skipBehavior),
					Tool:           "harmony_find_patches",
					Repository:     repo.FullName,
					CommitSHA:      repo.CommitSHA,
					Path:           rel,
					LocalPath:      path,
					LineStart:      match.lineStart,
					LineEnd:        match.lineEnd,
					Snippet:        match.snippet,
					Classification: match.classification,
					Confidence:     match.confidence,
				}
				if err := store.SaveHit(hit); err != nil {
					return err
				}
				result.Hits = append(result.Hits, hit)
				if len(result.Hits) >= opts.Limit {
					result.Limited = true
					return filepath.SkipAll
				}
			}
			return nil
		})
		if err != nil && err != filepath.SkipAll {
			return result, err
		}
	}
	return result, nil
}

func analyzeFile(text string, opts Options) []candidate {
	lines := splitLines(text)
	offsetLines := byteOffsetLines(text)
	var results []candidate
	kind := strings.TrimSpace(opts.PatchKind)
	if kind == "" {
		kind = "Prefix"
	}

	matches := methodDecl.FindAllStringSubmatchIndex(text, -1)
	for _, m := range matches {
		if len(m) < 6 {
			continue
		}
		returnType := strings.TrimSpace(text[m[2]:m[3]])
		methodName := strings.TrimSpace(text[m[4]:m[5]])
		methodLine := lineForOffset(offsetLines, m[0])
		methodEnd := methodEndLine(lines, methodLine)
		contextStart := methodLine - 80
		if contextStart < 1 {
			contextStart = 1
		}
		snippet := lineRange(lines, contextStart, methodEnd)
		if !isPatchMethod(methodName, snippet, kind) {
			continue
		}
		if !matchesTarget(snippet, opts.TargetType, opts.TargetMethod) {
			continue
		}
		skipBehavior, skipMaybe := classifySkip(returnType, snippet, kind)
		if opts.SkipOriginal && !skipMaybe {
			continue
		}
		confidence := 0.85
		if skipBehavior == "always" || skipBehavior == "conditional" {
			confidence = 0.9
		}
		results = append(results, candidate{
			lineStart:    contextStart,
			lineEnd:      methodEnd,
			snippet:      snippet,
			patchMethod:  methodName,
			returnType:   returnType,
			skipBehavior: skipBehavior,
			confidence:   confidence,
			source:       "method",
			classification: map[string]interface{}{
				"patchKind":    kind,
				"patchMethod":  methodName,
				"returnType":   returnType,
				"skipOriginal": skipBehavior,
				"source":       "attribute_or_method",
			},
		})
	}

	for _, match := range manualPatchWindows(lines, opts) {
		if opts.SkipOriginal && match.skipBehavior == "never" {
			continue
		}
		results = append(results, match)
	}
	return results
}

func manualPatchWindows(lines []string, opts Options) []candidate {
	var results []candidate
	kind := strings.TrimSpace(opts.PatchKind)
	if kind == "" {
		kind = "Prefix"
	}
	for i, line := range lines {
		if !strings.Contains(line, ".Patch(") && !strings.Contains(line, "harmony.Patch(") && !strings.Contains(line, "HarmonyInstance.Patch(") {
			continue
		}
		start := i + 1 - 20
		if start < 1 {
			start = 1
		}
		end := i + 1 + 40
		if end > len(lines) {
			end = len(lines)
		}
		snippet := lineRange(lines, start, end)
		if !strings.Contains(snippet, "Harmony") && !strings.Contains(snippet, "AccessTools") {
			continue
		}
		if !strings.Contains(strings.ToLower(snippet), strings.ToLower(kind)) {
			continue
		}
		if !matchesTarget(snippet, opts.TargetType, opts.TargetMethod) {
			continue
		}
		methodName := manualPrefixName(snippet, kind)
		returnType := ""
		skipBehavior := "unknown"
		skipMaybe := true
		if methodName != "" {
			if ret, body, ok := findMethodByName(lines, methodName); ok {
				returnType = ret
				skipBehavior, skipMaybe = classifySkip(ret, body, kind)
				snippet = snippet + "\n\n" + body
			}
		}
		if opts.SkipOriginal && !skipMaybe {
			continue
		}
		results = append(results, candidate{
			lineStart:    start,
			lineEnd:      end,
			snippet:      snippet,
			patchMethod:  methodName,
			returnType:   returnType,
			skipBehavior: skipBehavior,
			confidence:   0.7,
			source:       "manual",
			classification: map[string]interface{}{
				"patchKind":    kind,
				"patchMethod":  methodName,
				"returnType":   returnType,
				"skipOriginal": skipBehavior,
				"source":       "manual_patch_call",
			},
		})
	}
	return results
}

func isPatchMethod(methodName, snippet, kind string) bool {
	lowerName := strings.ToLower(methodName)
	lowerKind := strings.ToLower(kind)
	lowerSnippet := strings.ToLower(snippet)
	if lowerName == lowerKind || strings.Contains(lowerName, lowerKind) {
		return true
	}
	return strings.Contains(lowerSnippet, "[harmonypatch]") ||
		strings.Contains(lowerSnippet, "[harmony"+lowerKind+"]") ||
		strings.Contains(lowerSnippet, "harmony"+lowerKind)
}

func matchesTarget(snippet, targetType, targetMethod string) bool {
	targetType = strings.TrimSpace(targetType)
	targetMethod = strings.TrimSpace(targetMethod)
	shortType := targetType
	if idx := strings.LastIndex(shortType, "."); idx >= 0 {
		shortType = shortType[idx+1:]
	}
	typeNeedles := []string{
		"typeof(" + shortType + ")",
		"typeof(" + targetType + ")",
		`"` + targetType + `"`,
		`"` + shortType + `"`,
		"TypeByName(",
	}
	methodNeedles := []string{
		`"` + targetMethod + `"`,
		"nameof(" + shortType + "." + targetMethod + ")",
		"nameof(" + targetType + "." + targetMethod + ")",
		"." + targetMethod,
		targetMethod,
	}
	typeMatch := containsAny(snippet, typeNeedles)
	methodMatch := containsAny(snippet, methodNeedles)
	harmonyMatch := strings.Contains(snippet, "HarmonyPatch") ||
		strings.Contains(snippet, "HarmonyMethod") ||
		strings.Contains(snippet, ".Patch(") ||
		strings.Contains(snippet, "AccessTools")
	return typeMatch && methodMatch && harmonyMatch
}

func classifySkip(returnType, snippet, kind string) (string, bool) {
	if !strings.EqualFold(strings.TrimSpace(kind), "Prefix") {
		return "not_applicable", false
	}
	if !strings.Contains(strings.ToLower(returnType), "bool") {
		return "never", false
	}
	body := stripComments(snippet)
	lower := strings.ToLower(body)
	falseCount := strings.Count(lower, "return false")
	trueCount := strings.Count(lower, "return true")
	if regexp.MustCompile(`=>\s*false\s*;`).MatchString(lower) {
		return "always", true
	}
	if falseCount == 0 {
		if trueCount > 0 {
			return "never", false
		}
		return "unknown", true
	}
	if falseCount > 0 && (trueCount > 0 || strings.Contains(lower, "if ") || strings.Contains(lower, "if(")) {
		return "conditional", true
	}
	return "always", true
}

func stripComments(text string) string {
	lineComment := regexp.MustCompile(`//.*`)
	blockComment := regexp.MustCompile(`(?s)/\*.*?\*/`)
	return lineComment.ReplaceAllString(blockComment.ReplaceAllString(text, ""), "")
}

func findMethodByName(lines []string, name string) (string, string, bool) {
	for i, line := range lines {
		if !strings.Contains(line, name+"(") {
			continue
		}
		windowStart := i + 1 - 5
		if windowStart < 1 {
			windowStart = 1
		}
		windowEnd := methodEndLine(lines, i+1)
		body := lineRange(lines, windowStart, windowEnd)
		match := methodDecl.FindStringSubmatch(body)
		if len(match) >= 3 && match[2] == name {
			return strings.TrimSpace(match[1]), body, true
		}
	}
	return "", "", false
}

func manualPrefixName(snippet, kind string) string {
	patterns := []*regexp.Regexp{
		regexp.MustCompile(`nameof\(([A-Za-z_]\w*)\)`),
		regexp.MustCompile(`"` + regexp.QuoteMeta(kind) + `"`),
		regexp.MustCompile(`"([A-Za-z_]\w*` + regexp.QuoteMeta(kind) + `[A-Za-z_]\w*)"`),
	}
	for _, pattern := range patterns {
		match := pattern.FindStringSubmatch(snippet)
		if len(match) > 1 {
			return match[1]
		}
	}
	return ""
}

func methodEndLine(lines []string, startLine int) int {
	if startLine < 1 {
		startLine = 1
	}
	braceDepth := 0
	seenBrace := false
	for i := startLine - 1; i < len(lines); i++ {
		line := lines[i]
		if !seenBrace && strings.Contains(line, "=>") {
			return i + 1
		}
		for _, r := range line {
			switch r {
			case '{':
				braceDepth++
				seenBrace = true
			case '}':
				if seenBrace {
					braceDepth--
					if braceDepth <= 0 {
						return i + 1
					}
				}
			}
		}
	}
	return len(lines)
}

func splitLines(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	return strings.Split(text, "\n")
}

func lineRange(lines []string, start, end int) string {
	if start < 1 {
		start = 1
	}
	if end > len(lines) {
		end = len(lines)
	}
	if end < start {
		end = start
	}
	return strings.Join(lines[start-1:end], "\n")
}

func byteOffsetLines(text string) []int {
	offsets := []int{0}
	for i, r := range text {
		if r == '\n' {
			offsets = append(offsets, i+1)
		}
	}
	return offsets
}

func lineForOffset(offsets []int, offset int) int {
	line := 1
	for i, start := range offsets {
		if start > offset {
			break
		}
		line = i + 1
	}
	return line
}

func containsAny(text string, needles []string) bool {
	for _, needle := range needles {
		if needle != "" && strings.Contains(text, needle) {
			return true
		}
	}
	return false
}

func pathMatches(path, filter string) bool {
	filter = filepath.ToSlash(strings.TrimSpace(filter))
	if filter == "" {
		return true
	}
	if strings.ContainsAny(filter, "*?[]") {
		ok, err := filepath.Match(filter, path)
		return err == nil && ok
	}
	return strings.Contains(path, filter)
}
