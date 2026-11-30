package skills

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/chenyan/wheels/ai/prompts"
	"github.com/chenyan/wheels/funcs/seqs"
)

var (
	Resources = map[string]string{
		"scripts":    "Scripts",
		"references": "References",
		"assets":     "Assets",
	}
)

// Skill represents a skill that can be used by an agent.
// A skill directory contains files like:
// my-skill/
//
//	├── skill.md (required - overview and navigation)
//	├── reference.md (detailed API docs - loaded when needed)
//	├── examples.md (usage examples - loaded when needed)
//	└── scripts/
//	    └── helper.py (utility script - executed, not loaded)
//
// Cache-Preserving Injection:
// --------------------------
// Critical insight: Skill content goes into tool_result (user message),
// NOT system prompt. This preserves prompt cache!
//
//	Wrong: Edit system prompt each time (cache invalidated, 20-50x cost)
//	Right: Append skill as tool result (prefix unchanged, cache hit)
//
// This is how production Claude Code works - and why it's cost-efficient.
type Skill struct {
	Name        string
	Description string
	Metadata    map[string]any
	Body        string
	Dir         string
}

// ParseSkillMD parses a skill file with the following format:
//
//	---
//	name: your-skill-name
//	description: Brief description of what this Skill does and when to use it
//	---
//
//	# Your Skill Name
//
//	## Instructions
func ParseSkillMD(text string) (*Skill, error) {
	meta, body, err := prompts.ParseDoc(text, prompts.MetaYAMLParser[map[string]any])
	if err != nil {
		return nil, err
	}
	m := *meta
	if m == nil {
		m = map[string]any{}
	}
	skill := &Skill{
		Metadata: m,
		Body:     body,
	}
	if name, ok := m["name"].(string); ok {
		skill.Name = name
	}
	if desc, ok := m["description"].(string); ok {
		skill.Description = desc
	}
	return skill, nil
}

func (s *Skill) GetContent() string {
	sb := strings.Builder{}
	sb.WriteString(fmt.Sprintf("# Skill: %s\n\n%s", s.Name, s.Body))

	rcs := []string{}
	resourceOrder := []struct {
		folder string
		label  string
	}{
		{folder: "scripts", label: Resources["scripts"]},
		{folder: "references", label: Resources["references"]},
		{folder: "assets", label: Resources["assets"]},
	}
	for _, entry := range resourceOrder {
		folder, label := entry.folder, entry.label
		if label == "" {
			continue
		}
		folderPath := filepath.Join(s.Dir, folder)
		if _, err := os.Stat(folderPath); os.IsNotExist(err) {
			continue
		}
		files, err := os.ReadDir(folderPath)
		if err != nil {
			continue
		}
		if len(files) > 0 {
			rcs = append(rcs, fmt.Sprintf("%s: %s", label, strings.Join(seqs.Map(files, func(file os.DirEntry) string {
				return file.Name()
			}), ",")))
		}
	}
	if len(rcs) > 0 {
		sb.WriteString(fmt.Sprintf("\n\n**Available resources in %s:**\n", s.Dir))
		sb.WriteString(strings.Join(seqs.Map(rcs, func(s string) string {
			return fmt.Sprintf("- %s", s)
		}), "\n"))
	}
	return sb.String()
}
