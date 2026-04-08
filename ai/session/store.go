package session

import (
	"context"
	"time"
)

// Meta 列表项元信息（不含完整消息）。
type Meta struct {
	ID        string
	UID       string
	Title     string
	AgentName string
	Workdir   string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// ListOptions 筛选列表；零值表示不限制（具体 Store 行为见实现）。
type ListOptions struct {
	UID   string // 非空时仅返回该 uid 的会话（SQL）；FileStore 在内存中过滤。
	Limit int    // <=0 表示不限制
}

// Store 持久化抽象：文件与 SQL 共用。
type Store interface {
	Load(ctx context.Context, id string) (*Session, error)
	Save(ctx context.Context, s *Session) error
	Delete(ctx context.Context, id string) error
	// List 按 UpdatedAt 降序（SQL）；FileStore 尽力而为。
	List(ctx context.Context, opt ListOptions) ([]Meta, error)
}
