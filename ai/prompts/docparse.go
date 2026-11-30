package prompts

import (
	"errors"
	"strings"

	"github.com/goccy/go-yaml"
	"github.com/pelletier/go-toml/v2"
)

// parse doc with metadata
// format:
// ---
// name: your-skill-name
// description: Brief description of what this Skill does and when to use it
// ---
//
// # Your Skill Name
//
// ## Instructions
// Provide clear, step-by-step guidance for Claude.

var (
	DefaultMetaParser = MetaYAMLParser[any]
)

func ParseDoc[T any](text string, parser func(text string) (*T, string, error)) (*T, string, error) {
	if parser == nil {
		return nil, "", errors.New("prompts: ParseDoc requires a non-nil parser")
	}
	normalized := strings.ReplaceAll(text, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	normalized = strings.TrimSpace(normalized)

	lines := strings.Split(normalized, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return nil, "", errors.New("prompts: document must start with ---")
	}
	closeIdx := -1
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			closeIdx = i
			break
		}
	}
	if closeIdx < 0 {
		return nil, "", errors.New("prompts: document must have closing --- after front matter")
	}

	metaRaw := strings.TrimSpace(strings.Join(lines[1:closeIdx], "\n"))
	body := strings.TrimSpace(strings.Join(lines[closeIdx+1:], "\n"))
	meta, _, err := parser(metaRaw)
	if err != nil {
		return nil, "", err
	}
	return meta, body, nil
}

func MetaYAMLParser[T any](text string) (*T, string, error) {
	var meta T
	err := yaml.Unmarshal([]byte(text), &meta)
	if err != nil {
		return nil, "", err
	}
	return &meta, text, nil
}

func MetaTOMLParser[T any](text string) (*T, string, error) {
	var meta T
	err := toml.Unmarshal([]byte(text), &meta)
	if err != nil {
		return nil, "", err
	}
	return &meta, text, nil
}
