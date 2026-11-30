package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"charm.land/huh/v2"
	"github.com/chenyan/wheels/conv"
	"github.com/chenyan/wheels/funcs/seqs"
)

// InputHandler handles interactive user input requests (decoupling core tools from terminal UI libraries).
type InputHandler func(ctx context.Context, in TUIInputInput) (string, error)

// DefaultInputHandler can be overridden by hosts (e.g. web/TUI/headless) to replace the default huh handler.
var DefaultInputHandler InputHandler

var TUIInputToolDef = Tool{
	Name:        "tui_input",
	Description: "Ask the user via the host UI (preferred over embedding a raw <hitl>{...}</hitl> block in prose).",
	InputSchema: GenerateSchema[TUIInputInput](),
	Function:    TUIInput,
}

type TUIInputInput struct {
	Type     string   `json:"type" jsonschema_description:"The type of input to get. the type can be 'text', 'single choice', 'multiple choice', 'confirm', if type is 'single choice' or 'multiple choice', the options must be provided."`
	Question string   `json:"question" jsonschema_description:"The question to ask the user."`
	Options  []string `json:"options,omitempty" jsonschema_description:"An array of option strings. must be provided if type is 'single choice' or 'multiple choice'."`
}

// ValidateTUIInputInput 校验与 tui_input 工具一致的字段（供工具与 hitl 文本兜底共用）。
func ValidateTUIInputInput(in *TUIInputInput) error {
	t := strings.TrimSpace(in.Type)
	switch t {
	case "text", "confirm":
		return nil
	case "single choice", "multiple choice":
		if len(in.Options) == 0 {
			return errors.New("options must be provided if type is 'single choice' or 'multiple choice'")
		}
		return nil
	default:
		return fmt.Errorf("invalid type: %s", in.Type)
	}
}

func TUIInput(ctx context.Context, msg json.RawMessage, onData func(data string)) (string, error) {
	return defaultToolbox().TUIInput(ctx, msg, onData)
}

func (tb *Toolbox) TUIInput(ctx context.Context, msg json.RawMessage, onData func(data string)) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	input, err := ParseInput[TUIInputInput](msg)
	if err != nil {
		return "", err
	}
	if err := ValidateTUIInputInput(input); err != nil {
		return "", err
	}
	if tb.cfg.InputHandler != nil {
		return tb.cfg.InputHandler(ctx, *input)
	}
	return huhInputHandler(ctx, *input)
}

func huhInputHandler(ctx context.Context, input TUIInputInput) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	switch strings.TrimSpace(input.Type) {
	case "text":
		return uiTextInput(input.Question)
	case "single choice":
		return uiSingleChoice(input.Question, input.Options)
	case "multiple choice":
		return uiMultipleChoice(input.Question, input.Options)
	case "confirm":
		value, err := uiConfirm(input.Question)
		if err != nil {
			return "", err
		}
		return conv.Tenary(value, "yes", "no"), nil
	default:
		return "", fmt.Errorf("invalid type: %s", input.Type)
	}
}

func uiTextInput(question string) (string, error) {
	var value string
	form := huh.NewText().Title(question).Value(&value)
	if form.Run() != nil {
		return "", errors.New("failed to input text")
	}
	return value, nil
}

func uiSingleChoice(question string, options []string) (string, error) {
	var value string
	form := huh.NewSelect[string]().Title(question).Options(seqs.Map(options, func(option string) huh.Option[string] {
		return huh.NewOption(option, option)
	})...).Value(&value)
	if form.Run() != nil {
		return "", errors.New("failed to select choice")
	}
	return value, nil
}

func uiMultipleChoice(question string, options []string) (string, error) {
	var value []string
	form := huh.NewMultiSelect[string]().Title(question).Options(seqs.Map(options, func(option string) huh.Option[string] {
		return huh.NewOption(option, option)
	})...).Value(&value)
	if form.Run() != nil {
		return "", errors.New("failed to select choice")
	}
	return strings.Join(value, ", "), nil
}

func uiConfirm(question string) (bool, error) {
	var value bool
	form := huh.NewConfirm().Title(question).Value(&value)
	if form.Run() != nil {
		return false, errors.New("failed to confirm")
	}
	return value, nil
}
