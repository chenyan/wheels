package agents

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type AgentLoader struct {
	Dir    string
	Vars   map[string]any
	Agents map[string]*Agent
}

func NewAgentLoader(dir string, vars map[string]any) *AgentLoader {
	return &AgentLoader{Dir: dir, Vars: vars, Agents: map[string]*Agent{}}
}

// Load 扫描 Dir 下每个 *.md，用 [NewFromFile] 加载；注册键为文件名去掉扩展名（如 main.md -> main）。
func (l *AgentLoader) Load() error {
	files, err := os.ReadDir(l.Dir)
	if err != nil {
		return err
	}
	for _, ent := range files {
		if ent.IsDir() {
			continue
		}
		name := ent.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		if !strings.EqualFold(filepath.Ext(name), ".md") {
			continue
		}
		stem := strings.TrimSuffix(name, filepath.Ext(name))
		path := filepath.Join(l.Dir, name)
		a, err := NewFromFile(path, l.Vars)
		if err != nil {
			return fmt.Errorf("agents: load %q: %w", path, err)
		}
		l.Agents[stem] = a
	}
	return nil
}
