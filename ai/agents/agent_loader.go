package agents

import (
	"os"
)

type AgentLoader struct {
	Dir    string
	Vars   map[string]any
	Agents map[string]*Agent
}

func NewAgentLoader(dir string, vars map[string]any) *AgentLoader {
	return &AgentLoader{Dir: dir, Vars: vars, Agents: map[string]*Agent{}}
}

func (l *AgentLoader) Load() error {
	files, err := os.ReadDir(l.Dir)
	if err != nil {
		return err
	}
	for range files {
		// TODO: load agent definitions from Dir
	}
	return nil
}
