package session

import (
	"encoding/json"
	"fmt"

	"github.com/chenyan/wheels/ai"
)

const (
	partTypeText       = "text"
	partTypeImage      = "image"
	partTypeToolCall   = "tool_call"
	partTypeToolResult = "tool_result"
	partTypeThinking   = "thinking"
)

// MarshalMessages 将消息列表序列化为 JSON（用于文件体或 messages_json 列）。
func MarshalMessages(msgs []ai.ModelMessage) ([]byte, error) {
	wrap := make([]modelMessageWire, 0, len(msgs))
	for _, m := range msgs {
		w, err := toWire(m)
		if err != nil {
			return nil, err
		}
		wrap = append(wrap, w)
	}
	return json.Marshal(wrap)
}

// UnmarshalMessages 从 JSON 反序列化消息列表。
func UnmarshalMessages(data []byte) ([]ai.ModelMessage, error) {
	var wrap []modelMessageWire
	if err := json.Unmarshal(data, &wrap); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrCorruptData, err)
	}
	out := make([]ai.ModelMessage, 0, len(wrap))
	for _, w := range wrap {
		m, err := w.toModel()
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

type modelMessageWire struct {
	Role         ai.Role           `json:"role"`
	Name         string            `json:"name,omitempty"`
	CacheControl string            `json:"cache_control,omitempty"`
	Parts        []contentPartWire `json:"parts"`
}

type contentPartWire struct {
	Type string `json:"type"`

	Text       string          `json:"text,omitempty"`
	URL        string          `json:"url,omitempty"`
	Detail     string          `json:"detail,omitempty"`
	ID         string          `json:"id,omitempty"`
	ToolName   string          `json:"tool_name,omitempty"`
	Arguments  json.RawMessage `json:"arguments,omitempty"`
	ToolCallID string          `json:"tool_call_id,omitempty"`
	Content    string          `json:"content,omitempty"`
	IsError    bool            `json:"is_error,omitempty"`
	Thinking   string          `json:"thinking,omitempty"`
	Signature  string          `json:"signature,omitempty"`
	Redacted   bool            `json:"redacted,omitempty"`
}

func toWire(m ai.ModelMessage) (modelMessageWire, error) {
	w := modelMessageWire{Role: m.Role, Name: m.Name, CacheControl: m.CacheControl, Parts: make([]contentPartWire, 0, len(m.Parts))}
	for _, p := range m.Parts {
		switch v := p.(type) {
		case ai.TextPart:
			w.Parts = append(w.Parts, contentPartWire{Type: partTypeText, Text: v.Text})
		case ai.ImagePart:
			w.Parts = append(w.Parts, contentPartWire{Type: partTypeImage, URL: v.URL, Detail: v.Detail})
		case ai.ToolCallPart:
			w.Parts = append(w.Parts, contentPartWire{
				Type:      partTypeToolCall,
				ID:        v.ID,
				ToolName:  v.Name,
				Arguments: v.Arguments,
			})
		case ai.ToolResultPart:
			w.Parts = append(w.Parts, contentPartWire{
				Type:       partTypeToolResult,
				ToolCallID: v.ToolCallID,
				Content:    v.Content,
				IsError:    v.IsError,
			})
		case ai.ThinkingPart:
			w.Parts = append(w.Parts, contentPartWire{
				Type:      partTypeThinking,
				Thinking:  v.Thinking,
				Signature: v.Signature,
				Redacted:  v.Redacted,
			})
		default:
			return modelMessageWire{}, fmt.Errorf("session: unknown ContentPart type %T", p)
		}
	}
	return w, nil
}

func (w *modelMessageWire) toModel() (ai.ModelMessage, error) {
	m := ai.ModelMessage{Role: w.Role, Name: w.Name, CacheControl: w.CacheControl, Parts: make([]ai.ContentPart, 0, len(w.Parts))}
	for _, p := range w.Parts {
		switch p.Type {
		case partTypeText:
			m.Parts = append(m.Parts, ai.TextPart{Text: p.Text})
		case partTypeImage:
			m.Parts = append(m.Parts, ai.ImagePart{URL: p.URL, Detail: p.Detail})
		case partTypeToolCall:
			args := p.Arguments
			if len(args) == 0 {
				args = json.RawMessage("{}")
			}
			m.Parts = append(m.Parts, ai.ToolCallPart{ID: p.ID, Name: p.ToolName, Arguments: args})
		case partTypeToolResult:
			m.Parts = append(m.Parts, ai.ToolResultPart{
				ToolCallID: p.ToolCallID,
				Content:    p.Content,
				IsError:    p.IsError,
			})
		case partTypeThinking:
			m.Parts = append(m.Parts, ai.ThinkingPart{
				Thinking:  p.Thinking,
				Signature: p.Signature,
				Redacted:  p.Redacted,
			})
		default:
			return ai.ModelMessage{}, fmt.Errorf("%w: unknown part type %q", ErrCorruptData, p.Type)
		}
	}
	return m, nil
}
