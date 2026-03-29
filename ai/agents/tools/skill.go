package tools

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/chenyan/wheels/ai/agents/skills"
	"github.com/chenyan/wheels/ai/prompts"
)

const (
	SkillToolDescription = `Load a skill to gain specialized knowledge for a task.

Available skills:
{{.skill_descriptions}}

When to use:
- IMMEDIATELY when user task matches a skill description
- Before attempting domain-specific work (PDF, MCP, etc.)

The skill content will be injected into the conversation, giving you
detailed instructions and access to resources.`
)

type InjectSkillInput struct {
	Skill string `json:"skill" jsonschema_description:"The name of the skill to inject."`
}

func GenerateSkillToolDef(skillLoader *skills.Loader) Tool {
	return Tool{
		Name: "skill",
		Description: prompts.LoadString(
			SkillToolDescription, map[string]any{"skill_descriptions": skillLoader.GetDescriptions()}),
		InputSchema: GenerateSchema[InjectSkillInput](),
		Function: func(input json.RawMessage, printMessage func(message string)) (string, error) {
			return InjectSkill(skillLoader, input, printMessage)
		},
	}
}

func InjectSkill(loader *skills.Loader, input json.RawMessage, printMessage func(message string)) (string, error) {
	var skillInput InjectSkillInput
	err := json.Unmarshal(input, &skillInput)
	if err != nil {
		return "", err
	}

	content := loader.GetSkillContent(skillInput.Skill)
	if content == "" {
		return fmt.Sprintf(
			"Error: Unknown skill: %s, Available skills: %s",
			skillInput.Skill, strings.Join(loader.List(), ", ")), nil
	}
	return fmt.Sprintf(`<skill-loaded name="%s">
%s
</skill-loaded>

Follow the instructions in the skill above to complete the user's task.`, skillInput.Skill, content), nil
}
