package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// TaskRunner executes a delegated subtask on a named subagent.
type TaskRunner func(ctx context.Context, in TaskInput, onData func(data string)) (string, error)

func GenerateTaskToolDef(agentDescriptions string) Tool {
	return GenerateTaskToolDefWithRunner(agentDescriptions, nil)
}

func GenerateTaskToolDefWithRunner(agentDescriptions string, runner TaskRunner) Tool {
	return Tool{
		Name:        "task",
		Description: fmt.Sprintf("Spawn a subagent for a focused subtask.\n\nAgents:\n%s", agentDescriptions),
		InputSchema: GenerateSchema[TaskInput](),
		Function: func(ctx context.Context, input json.RawMessage, onData func(data string)) (string, error) {
			if ctx == nil {
				ctx = context.Background()
			}
			if err := ctx.Err(); err != nil {
				return "", err
			}
			in, err := ParseInput[TaskInput](input)
			if err != nil {
				return "", err
			}
			if strings.TrimSpace(in.AgentName) == "" {
				return "", errors.New("agent_name is required")
			}
			if strings.TrimSpace(in.Prompt) == "" {
				return "", errors.New("prompt is required")
			}
			if runner == nil {
				return "", errors.New("task tool runner is not configured")
			}
			emitData(onData, fmt.Sprintf("Task(%s: %s)", in.AgentName, in.Description))
			return runner(ctx, *in, onData)
		},
	}
}

type TaskInput struct {
	AgentName   string `json:"agent_name" jsonschema_description:"The name of the agent to use."`
	Description string `json:"description" jsonschema_description:"Short task description (3-5 words)."`
	Prompt      string `json:"prompt" jsonschema_description:"Detailed instructions for the subagent."`
}
