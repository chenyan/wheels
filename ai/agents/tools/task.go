package tools

import (
	"encoding/json"
	"fmt"
)

func GenerateTaskToolDef(agentDescriptions string) Tool {
	return Tool{
		Name:        "task",
		Description: fmt.Sprintf("Spawn a subagent for a focused subtask.\n\nAgents:\n%s", agentDescriptions),
		InputSchema: GenerateSchema[TaskInput](),
		Function:    func(input json.RawMessage, printMessage func(message string)) (string, error) { return "", nil },
	}
}

type TaskInput struct {
	AgentName   string `json:"agent_name" jsonschema_description:"The name of the agent to use."`
	Description string `json:"description" jsonschema_description:"Short task description (3-5 words)."`
	Prompt      string `json:"prompt" jsonschema_description:"Detailed instructions for the subagent."`
}
