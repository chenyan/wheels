package session

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/chenyan/wheels/ai"
)

// FileStore 将会话存为 Dir 下 <id>.jsonl（首行 meta，后续每行一条消息）。
type FileStore struct {
	Dir string
}

func (f *FileStore) path(id string) string {
	return filepath.Join(f.Dir, id+".jsonl")
}

func (f *FileStore) legacyPath(id string) string {
	return filepath.Join(f.Dir, id+".json")
}

// Load 读取 .jsonl（首行 meta + 后续消息行）；若不存在则回退读取旧 .json。
func (f *FileStore) Load(ctx context.Context, id string) (*Session, error) {
	_ = ctx
	p := f.path(id)
	file, err := os.Open(p)
	if err != nil {
		if !os.IsNotExist(err) {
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
	_ = ctx
	if err := s.Validate(); err != nil {
		return err
	}
	if err := os.MkdirAll(f.Dir, 0o755); err != nil {
		return err
	}
	path := f.path(s.ID)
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
	if err := os.Chmod(tmpPath, 0o644); err != nil {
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
	if existing > len(msgs) {
		// 已有文件比内存更多，回退为全量重写，避免丢数据或写出倒退状态。
		return f.writeNewJSONL(path, s)
	}
	if existing == len(msgs) {
		return nil
	}
	af, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0o644)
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

func decodeSessionJSONL(r io.Reader) (fileEnvelope, []ai.ModelMessage, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1024), 4*1024*1024)
	if !sc.Scan() {
		if err := sc.Err(); err != nil {
			return fileEnvelope{}, nil, err
		}
		return fileEnvelope{}, nil, fmt.Errorf("%w: empty session jsonl", ErrCorruptData)
	}
	var meta fileEnvelope
	if err := json.Unmarshal(sc.Bytes(), &meta); err != nil {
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
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var w modelMessageWire
		if err := json.Unmarshal([]byte(line), &w); err != nil {
			return fileEnvelope{}, nil, fmt.Errorf("%w: %w", ErrCorruptData, err)
		}
		m, err := w.toModel()
		if err != nil {
			return fileEnvelope{}, nil, err
		}
		msgs = append(msgs, m)
	}
	if err := sc.Err(); err != nil {
		return fileEnvelope{}, nil, err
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
	sc := bufio.NewScanner(file)
	sc.Buffer(make([]byte, 1024), 1024*1024)
	if !sc.Scan() {
		if err := sc.Err(); err != nil {
			return Meta{}, err
		}
		return Meta{}, fmt.Errorf("%w: empty session jsonl", ErrCorruptData)
	}
	var env fileEnvelope
	if err := json.Unmarshal(sc.Bytes(), &env); err != nil {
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
	_ = ctx
	err1 := os.Remove(f.path(id))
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

// List 扫描目录下 .jsonl / .json，解析元数据；按 UpdatedAt 降序。
func (f *FileStore) List(ctx context.Context, opt ListOptions) ([]Meta, error) {
	_ = ctx
	entries, err := os.ReadDir(f.Dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []Meta
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		var (
			id string
			m  Meta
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
