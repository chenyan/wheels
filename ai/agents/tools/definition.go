package tools

import (
	"encoding/json"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/chenyan/wheels/ai"
	"github.com/invopop/jsonschema"
)

type Tool struct {
	Name        string                                                                         `json:"name"`
	Description string                                                                         `json:"description"`
	InputSchema json.RawMessage                                                                `json:"input_schema"`
	FuncName    string                                                                         `json:"func_name"`
	Function    func(input json.RawMessage, printMessage func(message string)) (string, error) // (result, error)
	toolParam   anthropic.ToolUnionParam
}

func GenerateSchema[T any]() json.RawMessage {
	reflector := jsonschema.Reflector{
		AllowAdditionalProperties: false,
		DoNotReference:            true,
	}
	var t T
	schemar := reflector.Reflect(&t)
	bs, err := json.Marshal(schemar.Properties)
	if err != nil {
		panic(err)
	}
	return json.RawMessage(bs)
}

func (t Tool) ToAI() ai.ToolDef {
	return ai.ToolDef{
		Name:        t.Name,
		Description: t.Description,
		Parameters:  t.InputSchema,
	}
}

func ParseInput[T any](msg json.RawMessage) (*T, error) {
	var input T
	err := json.Unmarshal(msg, &input)
	if err != nil {
		return nil, err
	}
	return &input, nil
}
