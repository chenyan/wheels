package prompts

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"text/template"

	"github.com/chenyan/wheels/flow"
)

var templateIdentifierPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// RenderOptions configures template rendering behavior.
type RenderOptions struct {
	// IncludeRoot when non-empty confines {{include ...}} file reads to this directory via os.OpenRoot.
	IncludeRoot string
}

// RenderString renders prompt as a Go text/template with {{include ...}} support and returns any error.
func RenderString(prompt string, vars map[string]any) (string, error) {
	return RenderStringWithOptions(prompt, vars, RenderOptions{})
}

// RenderStringWithOptions renders prompt with optional IncludeRoot confinement.
func RenderStringWithOptions(prompt string, vars map[string]any, opt RenderOptions) (string, error) {
	var root *os.Root
	var absRoot string
	if strings.TrimSpace(opt.IncludeRoot) != "" {
		var err error
		absRoot, err = filepath.Abs(opt.IncludeRoot)
		if err != nil {
			return "", fmt.Errorf("prompts: invalid include root: %w", err)
		}
		root, err = os.OpenRoot(absRoot)
		if err != nil {
			return "", fmt.Errorf("prompts: open include root: %w", err)
		}
		defer root.Close()
	}

	funcMap := template.FuncMap{
		"include": func(parts ...any) (string, error) {
			if len(parts) == 0 {
				return "", fmt.Errorf("include: requires at least one path part")
			}
			segments := make([]string, 0, len(parts))
			for _, part := range parts {
				s, ok := part.(string)
				if !ok {
					return "", fmt.Errorf("include: path part %v is not a string", part)
				}
				segments = append(segments, s)
			}
			joined := filepath.Join(segments...)
			if root != nil {
				candidate := joined
				if !filepath.IsAbs(candidate) {
					candidate = filepath.Join(absRoot, candidate)
				}
				absCandidate, err := filepath.Abs(candidate)
				if err != nil {
					return "", fmt.Errorf("include: resolve path %q: %w", joined, err)
				}
				rel, err := filepath.Rel(absRoot, absCandidate)
				if err != nil || !filepath.IsLocal(rel) {
					return "", fmt.Errorf("include: path %q escapes include root", joined)
				}
				content, err := root.ReadFile(filepath.ToSlash(rel))
				if err != nil {
					return "", fmt.Errorf("include: failed to read file %q: %w", joined, err)
				}
				return string(content), nil
			}
			content, err := os.ReadFile(joined)
			if err != nil {
				return "", fmt.Errorf("include: failed to read file %q: %w", joined, err)
			}
			return string(content), nil
		},
	}
	for key, value := range vars {
		if key == "include" || !templateIdentifierPattern.MatchString(key) {
			continue
		}
		v := value
		funcMap[key] = func() any {
			return v
		}
	}

	tpl, err := template.New("prompt").Funcs(funcMap).Parse(prompt)
	if err != nil {
		return "", fmt.Errorf("failed to parse prompt template: %w", err)
	}
	var buf bytes.Buffer
	if err := tpl.Execute(&buf, vars); err != nil {
		return "", fmt.Errorf("failed to execute prompt template: %w", err)
	}
	return buf.String(), nil
}

// LoadString renders prompt and panics on error. Prefer [RenderString] in library code.
func LoadString(prompt string, vars map[string]any) string {
	out, err := RenderString(prompt, vars)
	flow.PanicIfError(err, "failed to render prompt template")
	return out
}
