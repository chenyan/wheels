package tools

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"charm.land/huh/v2"
	"github.com/chenyan/wheels/conv"
	"github.com/chenyan/wheels/funcs/seqs"
)

var TUIInputToolDef = Tool{
	Name:        "tui_input",
	Description: "Input a value using a terminal UI",
	InputSchema: GenerateSchema[TUIInputInput](),
	Function:    TUIInput,
}

type TUIInputInput struct {
	Type     string   `json:"type" jsonschema_description:"The type of input to get. the type can be 'text', 'single choice', 'multiple choice', 'confirm', if type is 'single choice' or 'multiple choice', the options must be provided."`
	Question string   `json:"question" jsonschema_description:"The question to ask the user."`
	Options  []string `json:"options,omitempty" jsonschema_description:"The options to choose from. must be provided if type is 'single choice' or 'multiple choice'."`
}

func TUIInput(msg json.RawMessage, printMessage func(message string)) (string, error) {
	input, err := ParseInput[TUIInputInput](msg)
	if err != nil {
		return "", err
	}

	if input.Type == "single choice" || input.Type == "multiple choice" {
		if len(input.Options) == 0 {
			return "", errors.New("options must be provided if type is 'single choice' or 'multiple choice'")
		}
	}

	switch input.Type {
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
