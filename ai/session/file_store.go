package session

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/chenyan/wheels/ai"
)

// FileStore 将会话存为 Dir 下 yyyyMMdd-HH-mm_<id>.jsonl（首行 meta，后续每行一条消息）。
// 仍兼容旧版 <id>.jsonl 与 <id>.json。
type FileStore struct {
	Dir string
	mu  sync.Mutex
}

func (f *FileStore) path(id string) string {
	return filepath.Join(f.Dir, id+".jsonl")
}

// prefixedPath 新会话首次落盘时的文件名（前缀取自 CreatedAt UTC）。
func (f *FileStore) prefixedPath(s *Session) string {
	base := s.CreatedAt.UTC().Format("20060102-15-04") + "_" + s.ID + ".jsonl"
	return filepath.Join(f.Dir, base)
}

// resolveExistingJSONL 返回已存在的 jsonl 路径：优先 <id>.jsonl，否则匹配 *_<id>.jsonl。
func (f *FileStore) resolveExistingJSONL(id string) (string, error) {
	legacy := f.path(id)
	if fi, err := os.Stat(legacy); err == nil && !fi.IsDir() {
		return legacy, nil
	} else if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	matches, err := filepath.Glob(filepath.Join(f.Dir, "*_"+id+".jsonl"))
	if err != nil {
		return "", err
	}
	switch len(matches) {
	case 0:
		return "", ErrNotFound
	case 1:
		return matches[0], nil
	default:
		return "", fmt.Errorf("%w: multiple jsonl files for id %s", ErrCorruptData, id)
	}
}

func (f *FileStore) legacyPath(id string) string {
	return filepath.Join(f.Dir, id+".json")
}

// Load 读取 .jsonl（首行 meta + 后续消息行）；若不存在则回退读取旧 .json。
func (f *FileStore) Load(ctx context.Context, id string) (*Session, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := ValidateID(id); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	p, rerr := f.resolveExistingJSONL(id)
	if rerr != nil && !errors.Is(rerr, ErrNotFound) {
		return nil, rerr
	}
	if errors.Is(rerr, ErrNotFound) {
		p = ""
	}
	var file *os.File
	var err error
	if p != "" {
		file, err = os.Open(p)
	}
	if p == "" || err != nil {
		if err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		legacy, lerr := os.ReadFile(f.legacyPath(id))
		if lerr != nil {
			if os.IsNotExist(lerr) {
				return nil, ErrNotFound
			}
			return nil, lerr
		}
		s, uerr := UnmarshalSession(legacy)
		if uerr != nil {
			return nil, uerr
		}
		if s.ID != id {
			return nil, fmt.Errorf("%w: id mismatch file vs content", ErrCorruptData)
		}
		return s, nil
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	meta, msgs, err := decodeSessionJSONL(file)
	if err != nil {
		return nil, err
	}
	if meta.ID != id {
		return nil, fmt.Errorf("%w: id mismatch file vs content", ErrCorruptData)
	}
	s := &Session{
		ID:        meta.ID,
		UID:       meta.UID,
		Title:     meta.Title,
		AgentName: meta.AgentName,
		Workdir:   meta.Workdir,
		CreatedAt: meta.CreatedAt.UTC(),
		UpdatedAt: info.ModTime().UTC(),
		messages:  msgs,
	}
	return s, nil
}

// Save 首次写入创建 jsonl 文件；后续仅追加新增消息行。
func (f *FileStore) Save(ctx context.Context, s *Session) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := s.Validate(); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := os.MkdirAll(f.Dir, 0o700); err != nil {
		return err
	}
	path, err := f.resolveExistingJSONL(s.ID)
	if errors.Is(err, ErrNotFound) {
		path = f.prefixedPath(s)
	} else if err != nil {
		return err
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return f.writeNewJSONL(path, s)
	} else if err != nil {
		return err
	}
	return f.appendNewMessages(path, s)
}

func (f *FileStore) writeNewJSONL(path string, s *Session) error {
	msgs := s.Messages()
	meta := fileEnvelope{
		SchemaVersion: CurrentSchemaVersion,
		ID:            s.ID,
		UID:           s.UID,
		Title:         s.Title,
		AgentName:     s.AgentName,
		Workdir:       s.Workdir,
		CreatedAt:     s.CreatedAt.UTC(),
		UpdatedAt:     s.UpdatedAt.UTC(),
	}
	metaLine, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".session-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	bw := bufio.NewWriter(tmp)
	_, werr := bw.Write(metaLine)
	if werr == nil {
		werr = bw.WriteByte('\n')
	}
	if werr == nil {
		for _, m := range msgs {
			w, werr2 := toWire(m)
			if werr2 != nil {
				werr = werr2
				break
			}
			line, werr2 := json.Marshal(w)
			if werr2 != nil {
				werr = werr2
				break
			}
			if _, werr2 = bw.Write(line); werr2 != nil {
				werr = werr2
				break
			}
			if werr2 = bw.WriteByte('\n'); werr2 != nil {
				werr = werr2
				break
			}
		}
	}
	if ferr := bw.Flush(); werr == nil {
		werr = ferr
	}
	cerr := tmp.Close()
	if werr != nil {
		_ = os.Remove(tmpPath)
		return werr
	}
	if cerr != nil {
		_ = os.Remove(tmpPath)
		return cerr
	}
	if err := os.Chmod(tmpPath, 0o600); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

func (f *FileStore) appendNewMessages(path string, s *Session) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	meta, existingMsgs, err := decodeSessionJSONL(file)
	_ = file.Close()
	if err != nil {
		return err
	}
	if meta.ID != s.ID {
		return fmt.Errorf("%w: id mismatch file vs content", ErrCorruptData)
	}
	existing := len(existingMsgs)
	msgs := s.Messages()
	metaChanged := meta.UID != s.UID ||
		meta.Title != s.Title ||
		meta.AgentName != s.AgentName ||
		meta.Workdir != s.Workdir
	if metaChanged || existing > len(msgs) || !messagesPrefixEqual(existingMsgs, msgs[:existing]) {
		// 元数据变更、历史长度收缩或前缀内容已改写（例如 AutoCompact / SetMessages / HITL 剥离），
		// 统一走原子全量重写，保证磁盘状态与内存完全一致。
		return f.writeNewJSONL(path, s)
	}
	if existing == len(msgs) {
		return nil
	}
	af, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer af.Close()
	bw := bufio.NewWriter(af)
	for _, m := range msgs[existing:] {
		w, err := toWire(m)
		if err != nil {
			return err
		}
		line, err := json.Marshal(w)
		if err != nil {
			return err
		}
		if _, err := bw.Write(line); err != nil {
			return err
		}
		if err := bw.WriteByte('\n'); err != nil {
			return err
		}
	}
	return bw.Flush()
}

func messagesPrefixEqual(a, b []ai.ModelMessage) bool {
	if len(a) != len(b) {
		return false
	}
	ab, err1 := MarshalMessages(a)
	bb, err2 := MarshalMessages(b)
	if err1 != nil || err2 != nil {
		return false
	}
	return bytes.Equal(ab, bb)
}

// readJSONLLine 读取一行（不限行长，支持超过 4MB 的工具结果或图片消息）。
func readJSONLLine(br *bufio.Reader) ([]byte, error) {
	line, err := br.ReadBytes('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	line = bytes.TrimRight(line, "\r\n")
	if errors.Is(err, io.EOF) && len(line) == 0 {
		return nil, io.EOF
	}
	return line, nil
}

func decodeSessionJSONL(r io.Reader) (fileEnvelope, []ai.ModelMessage, error) {
	br := bufio.NewReaderSize(r, 64*1024)
	firstLine, err := readJSONLLine(br)
	if err != nil {
		if errors.Is(err, io.EOF) {
			return fileEnvelope{}, nil, fmt.Errorf("%w: empty session jsonl", ErrCorruptData)
		}
		return fileEnvelope{}, nil, err
	}
	var meta fileEnvelope
	if err := json.Unmarshal(firstLine, &meta); err != nil {
		return fileEnvelope{}, nil, fmt.Errorf("%w: %w", ErrCorruptData, err)
	}
	if meta.SchemaVersion > CurrentSchemaVersion {
		return fileEnvelope{}, nil, fmt.Errorf("%w: file has version %d, max %d", ErrVersionMismatch, meta.SchemaVersion, CurrentSchemaVersion)
	}
	if meta.SchemaVersion < 1 {
		return fileEnvelope{}, nil, fmt.Errorf("%w: invalid schema_version %d", ErrCorruptData, meta.SchemaVersion)
	}
	if meta.ID == "" {
		return fileEnvelope{}, nil, fmt.Errorf("%w: missing id", ErrCorruptData)
	}
	msgs := make([]ai.ModelMessage, 0, 16)
	for {
		rawLine, err := readJSONLLine(br)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fileEnvelope{}, nil, err
		}
		line := bytes.TrimSpace(rawLine)
		if len(line) == 0 {
			continue
		}
		var w modelMessageWire
		if err := json.Unmarshal(line, &w); err != nil {
			return fileEnvelope{}, nil, fmt.Errorf("%w: %w", ErrCorruptData, err)
		}
		m, err := w.toModel()
		if err != nil {
			return fileEnvelope{}, nil, err
		}
		msgs = append(msgs, m)
	}
	return meta, msgs, nil
}

func readSessionMetaJSONL(path string) (Meta, error) {
	file, err := os.Open(path)
	if err != nil {
		return Meta{}, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return Meta{}, err
	}
	br := bufio.NewReaderSize(file, 16*1024)
	firstLine, err := readJSONLLine(br)
	if err != nil {
		if errors.Is(err, io.EOF) {
			return Meta{}, fmt.Errorf("%w: empty session jsonl", ErrCorruptData)
		}
		return Meta{}, err
	}
	var env fileEnvelope
	if err := json.Unmarshal(firstLine, &env); err != nil {
		return Meta{}, fmt.Errorf("%w: %w", ErrCorruptData, err)
	}
	if env.ID == "" {
		return Meta{}, fmt.Errorf("%w: missing id", ErrCorruptData)
	}
	return Meta{
		ID:        env.ID,
		UID:       env.UID,
		Title:     env.Title,
		AgentName: env.AgentName,
		Workdir:   env.Workdir,
		CreatedAt: env.CreatedAt,
		UpdatedAt: info.ModTime().UTC(),
	}, nil
}

// Delete 删除会话文件（优先 jsonl，也清理遗留 json）。
func (f *FileStore) Delete(ctx context.Context, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := ValidateID(id); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	var err1 error
	if p, err := f.resolveExistingJSONL(id); err == nil {
		err1 = os.Remove(p)
	} else if !errors.Is(err, ErrNotFound) {
		return err
	} else {
		err1 = os.ErrNotExist
	}
	err2 := os.Remove(f.legacyPath(id))
	if os.IsNotExist(err1) && os.IsNotExist(err2) {
		return ErrNotFound
	}
	if err1 != nil && !os.IsNotExist(err1) {
		return err1
	}
	if err2 != nil && !os.IsNotExist(err2) {
		return err2
	}
	return nil
}

// List 扫描目录下 .jsonl / .json，解析元数据；按 UpdatedAt 降序（同 ID 优先保留 .jsonl）。
func (f *FileStore) List(ctx context.Context, opt ListOptions) ([]Meta, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	entries, err := os.ReadDir(f.Dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	byID := make(map[string]Meta, len(entries))
	isJSONL := make(map[string]bool, len(entries))
	for _, e := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if e.IsDir() {
			continue
		}
		name := e.Name()
		var (
			id    string
			m     Meta
			jsonl bool
		)
		fullPath := filepath.Join(f.Dir, name)
		switch {
		case strings.HasSuffix(name, ".jsonl"):
			id = strings.TrimSuffix(name, ".jsonl")
			if id == "" {
				continue
			}
			m, err = readSessionMetaJSONL(fullPath)
			if err != nil {
				continue
			}
			jsonl = true
		case strings.HasSuffix(name, ".json"):
			id = strings.TrimSuffix(name, ".json")
			if id == "" {
				continue
			}
			data, rerr := os.ReadFile(fullPath)
			if rerr != nil {
				continue
			}
			s, rerr := UnmarshalSession(data)
			if rerr != nil {
				continue
			}
			info, rerr := os.Stat(fullPath)
			if rerr != nil {
				continue
			}
			m = Meta{
				ID:        s.ID,
				UID:       s.UID,
				Title:     s.Title,
				AgentName: s.AgentName,
				Workdir:   s.Workdir,
				CreatedAt: s.CreatedAt,
				UpdatedAt: info.ModTime().UTC(),
			}
		default:
			continue
		}
		if opt.UID != "" && m.UID != opt.UID {
			continue
		}
		if prevJSONL, exists := isJSONL[m.ID]; exists && prevJSONL && !jsonl {
			continue
		}
		byID[m.ID] = m
		isJSONL[m.ID] = jsonl
	}
	out := make([]Meta, 0, len(byID))
	for _, m := range byID {
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].UpdatedAt.After(out[j].UpdatedAt)
	})
	if opt.Limit > 0 && len(out) > opt.Limit {
		out = out[:opt.Limit]
	}
	return out, nil
}
