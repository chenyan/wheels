package session

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"time"

	"github.com/chenyan/wheels/ai"
)

// CurrentSchemaVersion 当前支持的会话文件 / 行内 schema_version。
const CurrentSchemaVersion = 1

// Session 表示一条可持久化的对话会话（元数据 + 有序消息）。
type Session struct {
	ID        string
	UID       string // 可选，JSON 键名 "uid"
	Title     string
	AgentName string
	Workdir   string

	CreatedAt time.Time
	UpdatedAt time.Time

	messages []ai.ModelMessage
}

func cloneMessages(msgs []ai.ModelMessage) []ai.ModelMessage {
	if len(msgs) == 0 {
		return nil
	}
	out := make([]ai.ModelMessage, len(msgs))
	for i, m := range msgs {
		cp := m
		if len(m.Parts) > 0 {
			parts := make([]ai.ContentPart, len(m.Parts))
			for j, p := range m.Parts {
				if tc, ok := p.(ai.ToolCallPart); ok && len(tc.Arguments) > 0 {
					tc.Arguments = append(json.RawMessage(nil), tc.Arguments...)
					parts[j] = tc
				} else {
					parts[j] = p
				}
			}
			cp.Parts = parts
		}
		out[i] = cp
	}
	return out
}

// Messages 返回消息深拷贝。
func (s *Session) Messages() []ai.ModelMessage {
	return cloneMessages(s.messages)
}

// SetMessages 替换整条消息列表并刷新 UpdatedAt。
func (s *Session) SetMessages(msgs []ai.ModelMessage) {
	s.messages = cloneMessages(msgs)
	s.Touch()
}

// HistoryPtr 返回内部切片指针，供 agents.LoopOptions.History 绑定（单一数据源）。
// 调用方不得在 RunLoop 期间并发修改该切片；结束后应调用 Touch 或 SetMessages。
func (s *Session) HistoryPtr() *[]ai.ModelMessage {
	return &s.messages
}

// Append 在尾部追加一条或多条消息并刷新 UpdatedAt。
func (s *Session) Append(msgs ...ai.ModelMessage) {
	s.messages = append(s.messages, msgs...)
	s.Touch()
}

// Touch 仅更新 UpdatedAt（例如在直接修改 HistoryPtr 指向的切片之后调用）。
func (s *Session) Touch() {
	s.UpdatedAt = time.Now().UTC()
}

// New 生成新会话：新 ID、空消息、时间戳为当前 UTC。
func New() *Session {
	now := time.Now().UTC()
	return &Session{
		ID:        newID(),
		CreatedAt: now,
		UpdatedAt: now,
		messages:  nil,
	}
}

// Fork 复制元数据与消息，生成新 ID；uid 一并复制（同用户新分支）。
func (s *Session) Fork() *Session {
	now := time.Now().UTC()
	cp := &Session{
		ID:        newID(),
		UID:       s.UID,
		Title:     s.Title,
		AgentName: s.AgentName,
		Workdir:   s.Workdir,
		CreatedAt: now,
		UpdatedAt: now,
		messages:  cloneMessages(s.messages),
	}
	return cp
}

// Clear 清空消息并生成新会话 ID（与设计文档「新 ID = 新会话」一致）。
func (s *Session) Clear() {
	now := time.Now().UTC()
	s.ID = newID()
	s.messages = nil
	s.CreatedAt = now
	s.UpdatedAt = now
}

var validSessionIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// ValidateID 检查会话 ID 是否合法（禁止路径穿越、Glob 元字符与空值）。
func ValidateID(id string) error {
	if id == "" {
		return fmt.Errorf("%w: empty id", ErrInvalidSession)
	}
	if !validSessionIDPattern.MatchString(id) {
		return fmt.Errorf("%w: invalid id %q", ErrInvalidSession, id)
	}
	return nil
}

// Validate 检查不变量（保存前调用）。
func (s *Session) Validate() error {
	if s == nil {
		return fmt.Errorf("%w: nil session", ErrInvalidSession)
	}
	return ValidateID(s.ID)
}

func newID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		// 极端情况下降级为时间戳十六进制（仍保证非空）
		return hex.EncodeToString([]byte(time.Now().UTC().Format(time.RFC3339Nano)))
	}
	return hex.EncodeToString(b[:])
}

// --- 文件 JSON  envelope（与 FileStore / 导出共用）---

type fileEnvelope struct {
	SchemaVersion int               `json:"schema_version"`
	ID            string            `json:"id"`
	UID           string            `json:"uid,omitempty"`
	Title         string            `json:"title,omitempty"`
	AgentName     string            `json:"agent_name,omitempty"`
	Workdir       string            `json:"workdir,omitempty"`
	CreatedAt     time.Time         `json:"created_at"`
	UpdatedAt     time.Time         `json:"updated_at"`
	Messages      json.RawMessage   `json:"messages"` // 数组，经 MarshalMessages 格式
}

// MarshalJSON 将会话序列化为磁盘 / 交换格式 JSON。
func (s *Session) MarshalJSON() ([]byte, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	msgBytes, err := MarshalMessages(s.messages)
	if err != nil {
		return nil, err
	}
	env := fileEnvelope{
		SchemaVersion: CurrentSchemaVersion,
		ID:            s.ID,
		UID:           s.UID,
		Title:         s.Title,
		AgentName:     s.AgentName,
		Workdir:       s.Workdir,
		CreatedAt:     s.CreatedAt.UTC(),
		UpdatedAt:     s.UpdatedAt.UTC(),
		Messages:      json.RawMessage(msgBytes),
	}
	return json.Marshal(env)
}

// UnmarshalSession 从完整 JSON 文档解析会话（校验 schema_version）。
func UnmarshalSession(data []byte) (*Session, error) {
	var env fileEnvelope
	if err := json.Unmarshal(data, &env); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrCorruptData, err)
	}
	if env.SchemaVersion > CurrentSchemaVersion {
		return nil, fmt.Errorf("%w: file has version %d, max %d", ErrVersionMismatch, env.SchemaVersion, CurrentSchemaVersion)
	}
	if env.SchemaVersion < 1 {
		return nil, fmt.Errorf("%w: invalid schema_version %d", ErrCorruptData, env.SchemaVersion)
	}
	if env.ID == "" {
		return nil, fmt.Errorf("%w: missing id", ErrCorruptData)
	}
	msgs, err := UnmarshalMessages(env.Messages)
	if err != nil {
		return nil, err
	}
	// 未来：env.SchemaVersion < CurrentSchemaVersion 时在此做迁移链
	s := &Session{
		ID:        env.ID,
		UID:       env.UID,
		Title:     env.Title,
		AgentName: env.AgentName,
		Workdir:   env.Workdir,
		CreatedAt: env.CreatedAt.UTC(),
		UpdatedAt: env.UpdatedAt.UTC(),
		messages:  msgs,
	}
	return s, nil
}
