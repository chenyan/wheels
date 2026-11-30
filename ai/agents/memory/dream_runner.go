package memory

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

type DreamRunResult struct {
	Fired            bool
	SessionsReviewed int
	FilesTouched     int
	Reason           string
}

type DreamConsolidator func(workdir string, sessions []string) (filesTouched int, err error)

var (
	dreamScanMu      sync.Mutex
	dreamLastScanMap = map[string]time.Time{}
)

func MaybeAutoDream(workdir string, now time.Time) (DreamRunResult, error) {
	return MaybeAutoDreamWithRunner(workdir, now, runDreamConsolidationDefault)
}

func MaybeAutoDreamWithRunner(workdir string, now time.Time, consolidator DreamConsolidator) (DreamRunResult, error) {
	workdir = strings.TrimSpace(workdir)
	if workdir == "" || !AutoDreamEnabled() {
		return DreamRunResult{Reason: "disabled"}, nil
	}
	if consolidator == nil {
		consolidator = runDreamConsolidationDefault
	}
	cfg := LoadDreamConfigFromEnv()
	lastAt, err := ReadLastConsolidatedAt(workdir)
	if err != nil {
		return DreamRunResult{}, err
	}
	if !lastAt.IsZero() && now.Sub(lastAt) < cfg.MinHours {
		return DreamRunResult{Reason: "time-gate"}, nil
	}
	if shouldThrottleScan(workdir, cfg.ScanInterval, now) {
		return DreamRunResult{Reason: "scan-throttle"}, nil
	}
	sessions, err := ListSessionsTouchedSince(workdir, lastAt)
	if err != nil {
		return DreamRunResult{}, err
	}
	if len(sessions) < cfg.MinSessions {
		return DreamRunResult{SessionsReviewed: len(sessions), Reason: "session-gate"}, nil
	}

	prior, ok, err := TryAcquireConsolidationLock(workdir, now)
	if err != nil {
		return DreamRunResult{}, err
	}
	if !ok {
		return DreamRunResult{SessionsReviewed: len(sessions), Reason: "lock-busy"}, nil
	}

	touched, err := consolidator(workdir, sessions)
	if err != nil {
		_ = RollbackConsolidationLock(workdir, prior)
		return DreamRunResult{}, err
	}
	_ = ReleaseConsolidationLock(workdir, time.Now())
	return DreamRunResult{
		Fired:            true,
		SessionsReviewed: len(sessions),
		FilesTouched:     touched,
		Reason:           "completed",
	}, nil
}

func runDreamConsolidationDefault(workdir string, _ []string) (int, error) {
	return runDreamConsolidation(workdir)
}

func shouldThrottleScan(workdir string, interval time.Duration, now time.Time) bool {
	if interval <= 0 {
		return false
	}
	dreamScanMu.Lock()
	defer dreamScanMu.Unlock()
	last := dreamLastScanMap[workdir]
	if !last.IsZero() && now.Sub(last) < interval {
		return true
	}
	dreamLastScanMap[workdir] = now
	return false
}

// runDreamConsolidation is a deterministic first phase:
// 1) remove stale/non-existing pointers from MEMORY.md
// 2) dedupe index lines by target path
// 3) cap lines/bytes according to existing entrypoint constraints
func runDreamConsolidation(workdir string) (int, error) {
	entrypoint, err := MemEntrypoint(workdir)
	if err != nil {
		return 0, err
	}
	data, err := os.ReadFile(entrypoint)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return 0, nil
		}
		return 0, err
	}
	lines := readLines(string(data))
	filtered := make([]string, 0, len(lines))
	seenPath := map[string]struct{}{}
	changed := false
	for _, ln := range lines {
		line := strings.TrimSpace(ln)
		if line == "" {
			continue
		}
		path := parseIndexPath(line)
		if path == "" {
			// keep non-index lines for compatibility, but compress spaces.
			filtered = append(filtered, compactOneLine(line))
			continue
		}
		abs, err := ValidateMemKey(workdir, path)
		if err != nil {
			changed = true
			continue
		}
		if _, err := os.Stat(abs); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				changed = true
				continue
			}
		}
		if _, ok := seenPath[path]; ok {
			changed = true
			continue
		}
		seenPath[path] = struct{}{}
		clean := capIndexLine(compactOneLine(line), 150)
		filtered = append(filtered, clean)
	}
	sort.SliceStable(filtered, func(i, j int) bool { return filtered[i] < filtered[j] })
	merged := strings.TrimSpace(strings.Join(filtered, "\n"))
	body, _, _, _, _ := truncateEntrypointBody(merged)
	final := ""
	if body != "" {
		final = strings.TrimRight(body, "\n") + "\n"
	}
	if !changed && string(data) == final {
		return 0, nil
	}
	if err := os.WriteFile(entrypoint, []byte(final), 0o644); err != nil {
		return 0, err
	}
	return 1, nil
}

func readLines(raw string) []string {
	sc := bufio.NewScanner(strings.NewReader(raw))
	out := []string{}
	for sc.Scan() {
		out = append(out, sc.Text())
	}
	return out
}

func parseIndexPath(line string) string {
	// format: - [Title](file.md) — hook
	start := strings.Index(line, "](")
	if start < 0 {
		return ""
	}
	end := strings.Index(line[start+2:], ")")
	if end < 0 {
		return ""
	}
	path := line[start+2 : start+2+end]
	path = filepath.ToSlash(strings.TrimSpace(path))
	if path == "" {
		return ""
	}
	return path
}

func compactOneLine(s string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
}

// capIndexLine limits an index line to maxRunes without corrupting UTF-8 or cutting inside the `](path)` link.
func capIndexLine(line string, maxRunes int) string {
	if maxRunes <= 0 || utf8.RuneCountInString(line) <= maxRunes {
		return line
	}
	minKeepBytes := 0
	if start := strings.Index(line, "]("); start >= 0 {
		if end := strings.Index(line[start+2:], ")"); end >= 0 {
			minKeepBytes = start + 2 + end + 1
		}
	}
	count := 0
	for i := range line {
		if count == maxRunes {
			if i >= minKeepBytes {
				return strings.TrimRight(line[:i], " ")
			}
			// Keep the complete markdown link even if it already exceeds maxRunes.
			return line[:minKeepBytes]
		}
		count++
	}
	return line
}

func BuildDreamPrompt(memoryRoot, transcriptDir string, sessions []string) string {
	var b strings.Builder
	b.WriteString("# Dream: Memory Consolidation\n\n")
	b.WriteString("Memory directory: `" + memoryRoot + "`\n")
	b.WriteString("Sessions directory: `" + transcriptDir + "`\n\n")
	b.WriteString("Follow 4 phases strictly:\n")
	b.WriteString("1) Orient: inspect existing MEMORY.md and topic files.\n")
	b.WriteString("2) Gather: scan recent signals from logs and narrow transcript clues.\n")
	b.WriteString("3) Consolidate: merge, dedupe, correct stale facts, update topic files.\n")
	b.WriteString("4) Prune: keep MEMORY.md concise index entries, remove stale pointers.\n\n")
	b.WriteString("Rules:\n")
	b.WriteString("- Only modify files under the memory directory.\n")
	b.WriteString("- Never touch source code outside memory.\n")
	b.WriteString("- Use one-line index entries in MEMORY.md.\n")
	b.WriteString("- Convert relative dates to absolute dates where possible.\n")
	if len(sessions) > 0 {
		b.WriteString("\nSessions since last consolidation:\n")
		for _, s := range sessions {
			b.WriteString("- " + s + "\n")
		}
	}
	return b.String()
}

func FormatDreamResult(r DreamRunResult) string {
	return fmt.Sprintf("fired=%t sessions=%d files=%d reason=%s", r.Fired, r.SessionsReviewed, r.FilesTouched, r.Reason)
}
