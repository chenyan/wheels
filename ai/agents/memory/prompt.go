package memory

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// MaxTopicSurfacingLines / MaxTopicSurfacingBytes align with Claude Code attachments
// readMemoriesForSurfacing (per-topic file when using side-model recall; future M3).
const (
	MaxTopicSurfacingLines = 200
	MaxTopicSurfacingBytes = 4096
)

// DirExistsGuidance tells the model the memory directory is already created (avoid useless mkdir/ls).
const DirExistsGuidance = "This directory already exists — write to it directly with your editor or file tool " +
	"(do not run mkdir or check for its existence)."

// PromptOptions configures BuildMemoryLines / BuildMemoryPrompt.
type PromptOptions struct {
	// DisplayName is the H1 title (e.g. "Workspace memory").
	DisplayName string
	// SkipIndex when true omits the two-step "add pointer to MEMORY.md" instructions.
	SkipIndex bool
	// ExtraGuidelines are appended before the closing sections (e.g. host-specific policy).
	ExtraGuidelines []string
}

// DefaultPromptOptions returns DisplayName "Workspace memory" and index enabled.
func DefaultPromptOptions() PromptOptions {
	return PromptOptions{DisplayName: "Workspace memory"}
}

// BuildMemoryLines returns behavioral instructions without MEMORY.md body (for split system/user injection).
func BuildMemoryLines(workdir string, opt PromptOptions) (string, error) {
	root, err := MemRootClean(workdir)
	if err != nil {
		return "", err
	}
	if opt.DisplayName == "" {
		opt.DisplayName = "Workspace memory"
	}
	lines := []string{
		"# " + opt.DisplayName,
		"",
		"You have a persistent, file-based memory system at `" + root + "`. " + DirExistsGuidance,
		"",
		buildHowToSave(opt.SkipIndex),
		"",
		typesSectionIndividual(),
		whatNotToSave(),
		"",
		whenToAccess(),
		"",
		trustingRecall(),
		"",
		memoryVsPlanTask(),
	}
	for _, g := range opt.ExtraGuidelines {
		g = strings.TrimSpace(g)
		if g != "" {
			lines = append(lines, "", g)
		}
	}
	return strings.Join(lines, "\n"), nil
}

// BuildMemoryParts returns behavioral instructions (for system) and the MEMORY.md block
// formatted for user-context injection (aligned with CC: index not duplicated in cached system line).
func BuildMemoryParts(workdir string, opt PromptOptions) (instructions string, indexUserBlock string, err error) {
	instructions, err = BuildMemoryLines(workdir, opt)
	if err != nil {
		return "", "", err
	}
	indexUserBlock, err = LoadEntrypointUserBlock(workdir)
	if err != nil {
		return "", "", err
	}
	return instructions, indexUserBlock, nil
}

// LoadEntrypointUserBlock returns text suitable for a user message: labeled path + truncated index.
// When the file is missing, still returns a short placeholder (same semantics as BuildMemoryPrompt).
func LoadEntrypointUserBlock(workdir string) (string, error) {
	ep, err := MemEntrypoint(workdir)
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(ep)
	if err != nil {
		if os.IsNotExist(err) {
			body := "Your " + EntrypointName + " is currently empty. When you save new memories, they will appear here.\n"
			return formatIndexUserMessage(ep, body), nil
		}
		return "", err
	}
	t := TruncateEntrypointContent(string(data))
	return formatIndexUserMessage(ep, t.Content), nil
}

func formatIndexUserMessage(absEntrypointPath, body string) string {
	return fmt.Sprintf(
		"Contents of %s (workspace memory index, persists across conversations):\n\n## %s\n\n%s",
		absEntrypointPath,
		EntrypointName,
		strings.TrimRight(body, "\n")+"\n",
	)
}

// BuildMemoryPrompt returns full prompt text including truncated MEMORY.md content when the file exists.
// Used for InjectCombined or agent sub-prompts that keep everything in one system string.
func BuildMemoryPrompt(workdir string, opt PromptOptions) (string, error) {
	base, err := BuildMemoryLines(workdir, opt)
	if err != nil {
		return "", err
	}
	ep, err := MemEntrypoint(workdir)
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(ep)
	if err != nil {
		if os.IsNotExist(err) {
			return base + "\n\n## " + EntrypointName + "\n\n" +
				"Your " + EntrypointName + " is currently empty. When you save new memories, they will appear here.\n", nil
		}
		return "", err
	}
	t := TruncateEntrypointContent(string(data))
	return base + "\n\n## " + EntrypointName + "\n\n" + t.Content + "\n", nil
}

func buildHowToSave(skipIndex bool) string {
	fm := strings.Join([]string{
		"```markdown",
		"---",
		"name: {{memory name}}",
		"description: {{one-line description — used to decide relevance in future conversations}}",
		"type: {{user, feedback, project, reference}}",
		"---",
		"",
		"{{memory content}}",
		"```",
	}, "\n")

	if skipIndex {
		return strings.Join([]string{
			"## How to save memories",
			"",
			"Write each memory to its own file (for example `user_role.md`) using this frontmatter format:",
			"",
			fm,
			"",
			"- Keep name, description, and type fields up to date with the content.",
			"- Organize by topic, not chronologically.",
			"- Update or remove memories that are wrong or outdated.",
			"- Do not duplicate: prefer updating an existing file.",
		}, "\n")
	}

	return strings.Join([]string{
		"## How to save memories",
		"",
		"Saving a memory is a two-step process:",
		"",
		"**Step 1** — write the memory to its own file using this frontmatter format:",
		"",
		fm,
		"",
		"**Step 2** — add a pointer in `" + EntrypointName + "`. That file is an index only: one line per entry, " +
			"under ~150 characters, for example `- [Title](file.md) — one-line hook`. " +
			"It has no frontmatter. Never put full memory bodies into `" + EntrypointName + "`.",
		"",
		"- `" + EntrypointName + "` is loaded into context — lines after " + strconv.Itoa(MaxEntrypointLines) +
			" may be truncated; keep the index short.",
		"- Keep name, description, and type fields up to date.",
		"- Organize by topic; update or remove stale memories; avoid duplicates.",
	}, "\n")
}

func typesSectionIndividual() string {
	return strings.Join([]string{
		"## Types of memory",
		"",
		"- **user** — role, goals, preferences not inferable from the repo alone.",
		"- **feedback** — how the user wants you to work (corrections and confirmed successes).",
		"- **project** — deadlines, incidents, coordination not in code or git.",
		"- **reference** — pointers to external systems (issue trackers, dashboards, channels).",
	}, "\n")
}

func whatNotToSave() string {
	return strings.Join([]string{
		"## What NOT to save in memory",
		"",
		"- Code layout, conventions, or architecture you can read from the project.",
		"- Git history or blame — use git.",
		"- Ephemeral task state for the current session only.",
		"- Secrets, API keys, or credentials.",
	}, "\n")
}

func whenToAccess() string {
	return strings.Join([]string{
		"## When to access memories",
		"",
		"- When they seem relevant, or the user references prior work.",
		"- When the user explicitly asks you to recall or check memory.",
		"- If the user says to ignore memory: act as if " + EntrypointName + " were empty.",
		"- Memories can go stale — verify against the current tree before relying on file or line claims.",
	}, "\n")
}

func trustingRecall() string {
	return strings.Join([]string{
		"## Before recommending from memory",
		"",
		"A memory that names a file or symbol is a claim from when it was written. " +
			"Verify paths and symbols exist before recommending them.",
	}, "\n")
}

func memoryVsPlanTask() string {
	return strings.Join([]string{
		"## Memory vs plans and tasks",
		"",
		"- Use a **plan** for non-trivial approach alignment in the current session; do not store that as memory unless it must span sessions.",
		"- Use **tasks** for step lists in the current session; memory is for durable cross-session facts and preferences.",
	}, "\n")
}
