package skills

import (
	"fmt"
	"os"
	"testing"
)

const (
	skillFile = `
	---
name: your-skill-name
description: Brief description of what this Skill does and when to use it
---

# Your Skill Name

## Instructions
Provide clear, step-by-step guidance for Claude.

## Examples
Show concrete examples of using this Skill.
	`
)

func TestParseSkillMD(t *testing.T) {
	skill, err := ParseSkillMD(skillFile)
	if err != nil {
		t.Fatalf("failed to parse skill: %v", err)
	}
	if skill.Name != "your-skill-name" {
		t.Fatalf("expected skill name to be 'your-skill-name', got '%s'", skill.Name)
	}
	if skill.Description != "Brief description of what this Skill does and when to use it" {
		t.Fatalf("expected skill description to be 'Brief description of what this Skill does and when to use it', got '%s'", skill.Description)
	}
	if skill.Body == "" {
		t.Fatalf("expected skill body to be non-empty")
	}
}

func TestGetContent(t *testing.T) {
	bytes, err := os.ReadFile("./test_skills/pdf/SKILL.md")
	if err != nil {
		return
	}
	skill, err := ParseSkillMD(string(bytes))
	if err != nil {
		t.Fatalf("failed to parse skill: %v", err)
	}
	skill.Dir = "./test_skills/pdf"
	content := skill.GetContent()
	if content == "" {
		t.Fatalf("expected skill content to be non-empty")
	}
	fmt.Println(content)
}
