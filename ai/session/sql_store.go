package session

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// SQLStore 使用单表宽行（messages_json），与 FileStore 共用 JSON 消息格式。
type SQLStore struct {
	DB *sql.DB
}

const sqlCreateTable = `
CREATE TABLE IF NOT EXISTS session_sessions (
	id TEXT PRIMARY KEY,
	uid TEXT,
	schema_version INTEGER NOT NULL,
	title TEXT,
	agent_name TEXT,
	workdir TEXT,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	messages_json TEXT NOT NULL
)`

const sqlCreateIndex = `
CREATE INDEX IF NOT EXISTS idx_session_uid_updated ON session_sessions(uid, updated_at DESC)`

// Migrate 创建表与索引（可安全多次调用）。
func (s *SQLStore) Migrate(ctx context.Context) error {
	if _, err := s.DB.ExecContext(ctx, sqlCreateTable); err != nil {
		return err
	}
	_, err := s.DB.ExecContext(ctx, sqlCreateIndex)
	return err
}

// sqlTimeLayout 使用固定宽度 9 位纳秒 UTC 格式，确保 SQL 文本排序（ORDER BY updated_at DESC）严格单调正确。
// （标准 time.RFC3339Nano 会省略尾随 0，导致整秒 'Z' 在 ASCII 字典序上大于小数点 '.'。）
const sqlTimeLayout = "2006-01-02T15:04:05.000000000Z"

func formatSQLTime(t time.Time) string {
	return t.UTC().Format(sqlTimeLayout)
}

func parseSQLTime(s string) (time.Time, error) {
	if t, err := time.Parse(sqlTimeLayout, s); err == nil {
		return t.UTC(), nil
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t.UTC(), nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, err
	}
	return t.UTC(), nil
}

// Load 按 id 读取一行。
func (s *SQLStore) Load(ctx context.Context, id string) (*Session, error) {
	if err := ValidateID(id); err != nil {
		return nil, err
	}
	row := s.DB.QueryRowContext(ctx, `
SELECT uid, schema_version, title, agent_name, workdir, created_at, updated_at, messages_json
FROM session_sessions WHERE id = ?`, id)

	var uid, title, agentName, workdir sql.NullString
	var schemaVer int
	var createdAt, updatedAt, messagesJSON string
	err := row.Scan(&uid, &schemaVer, &title, &agentName, &workdir, &createdAt, &updatedAt, &messagesJSON)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if schemaVer > CurrentSchemaVersion {
		return nil, fmt.Errorf("%w: row has version %d, max %d", ErrVersionMismatch, schemaVer, CurrentSchemaVersion)
	}
	if schemaVer < 1 {
		return nil, fmt.Errorf("%w: invalid schema_version %d", ErrCorruptData, schemaVer)
	}
	msgs, err := UnmarshalMessages([]byte(messagesJSON))
	if err != nil {
		return nil, err
	}
	tCreated, err := parseSQLTime(createdAt)
	if err != nil {
		return nil, fmt.Errorf("%w: created_at: %w", ErrCorruptData, err)
	}
	tUpdated, err := parseSQLTime(updatedAt)
	if err != nil {
		return nil, fmt.Errorf("%w: updated_at: %w", ErrCorruptData, err)
	}
	sess := &Session{
		ID:        id,
		UID:       uid.String,
		Title:     title.String,
		AgentName: agentName.String,
		Workdir:   workdir.String,
		CreatedAt: tCreated.UTC(),
		UpdatedAt: tUpdated.UTC(),
		messages:  msgs,
	}
	return sess, nil
}

// Save 在单事务内 UPSERT。
func (s *SQLStore) Save(ctx context.Context, sess *Session) error {
	if err := sess.Validate(); err != nil {
		return err
	}
	msgBytes, err := MarshalMessages(sess.messages)
	if err != nil {
		return err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	uid := sql.NullString{String: sess.UID, Valid: sess.UID != ""}
	title := sql.NullString{String: sess.Title, Valid: sess.Title != ""}
	agentName := sql.NullString{String: sess.AgentName, Valid: sess.AgentName != ""}
	workdir := sql.NullString{String: sess.Workdir, Valid: sess.Workdir != ""}

	_, err = tx.ExecContext(ctx, `
INSERT INTO session_sessions (id, uid, schema_version, title, agent_name, workdir, created_at, updated_at, messages_json)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
  uid = excluded.uid,
  schema_version = excluded.schema_version,
  title = excluded.title,
  agent_name = excluded.agent_name,
  workdir = excluded.workdir,
  updated_at = excluded.updated_at,
  messages_json = excluded.messages_json`,
		sess.ID,
		uid,
		CurrentSchemaVersion,
		title,
		agentName,
		workdir,
		formatSQLTime(sess.CreatedAt),
		formatSQLTime(sess.UpdatedAt),
		string(msgBytes),
	)
	if err != nil {
		return err
	}
	return tx.Commit()
}

// Delete 按 id 删除。
func (s *SQLStore) Delete(ctx context.Context, id string) error {
	if err := ValidateID(id); err != nil {
		return err
	}
	res, err := s.DB.ExecContext(ctx, `DELETE FROM session_sessions WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// List 按 updated_at 降序；可选按 uid 过滤。
func (s *SQLStore) List(ctx context.Context, opt ListOptions) ([]Meta, error) {
	q := `SELECT id, uid, title, agent_name, workdir, created_at, updated_at FROM session_sessions`
	var args []any
	if opt.UID != "" {
		q += ` WHERE uid = ?`
		args = append(args, opt.UID)
	}
	q += ` ORDER BY updated_at DESC`
	if opt.Limit > 0 {
		q += ` LIMIT ?`
		args = append(args, opt.Limit)
	}
	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Meta
	for rows.Next() {
		var id string
		var uid, title, agentName, workdir sql.NullString
		var createdAt, updatedAt string
		if err := rows.Scan(&id, &uid, &title, &agentName, &workdir, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		tCreated, _ := parseSQLTime(createdAt)
		tUpdated, _ := parseSQLTime(updatedAt)
		out = append(out, Meta{
			ID:        id,
			UID:       uid.String,
			Title:     title.String,
			AgentName: agentName.String,
			Workdir:   workdir.String,
			CreatedAt: tCreated.UTC(),
			UpdatedAt: tUpdated.UTC(),
		})
	}
	return out, rows.Err()
}
