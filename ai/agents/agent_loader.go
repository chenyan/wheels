package agents

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
)

type AgentLoader struct {
	Dir    string
	Vars   map[string]any
	Agents map[string]*Agent
	// WorkdirResolver 若非空，加载每个 agent 时先调用并将返回的绝对路径写入该次加载所用的 Vars["workdir"]（Vars 的副本），用于按 agent 区分模板变量。
	WorkdirResolver func(agentStem string) (string, error)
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
		loadVars := l.Vars
		if l.WorkdirResolver != nil {
			wd, err := l.WorkdirResolver(stem)
			if err != nil {
				return fmt.Errorf("agents: workdir for %q: %w", stem, err)
			}
			loadVars = maps.Clone(l.Vars)
			if loadVars == nil {
				loadVars = map[string]any{}
			}
			loadVars["workdir"] = wd
		}
		a, err := NewFromFile(path, loadVars)
		if err != nil {
			return fmt.Errorf("agents: load %q: %w", path, err)
		}
		l.Agents[stem] = a
	}
	return nil
}
