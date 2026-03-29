package skills

import (
	"fmt"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/chenyan/wheels/flow"
	"github.com/chenyan/wheels/funcs/seqs"
)

// The Paradigm Shift: Knowledge Externalization
// --------------------------------------------
// Traditional AI: Knowledge locked in model parameters
//   - To teach new skills: collect data -> train -> deploy
//   - Cost: $10K-$1M+, Timeline: Weeks
//   - Requires ML expertise, GPU clusters

// Skills: Knowledge stored in editable files
//   - To teach new skills: write a SKILL.md file
//   - Cost: Free, Timeline: Minutes
//   - Anyone can do it

// It's like attaching a hot-swappable LoRA adapter without any training!

// Tools vs Skills:
// ---------------
//     | Concept   | What it is              | Example                    |
//     |-----------|-------------------------|---------------------------|
//     | **Tool**  | What model CAN do       | bash, read_file, write    |
//     | **Skill** | How model KNOWS to do   | PDF processing, MCP dev   |

// Tools are capabilities. Skills are knowledge.
// Progressive Disclosure:
// ----------------------
//     Layer 1: Metadata (always loaded)      ~100 tokens/skill
//              name + description only
//
//     Layer 2: SKILL.md body (on trigger)    ~2000 tokens
//              Detailed instructions
//
//     Layer 3: Resources (as needed)         Unlimited
//              scripts/, references/, assets/

var (
	ExternalSkillsDirs = [][]string{
		{".agents", "skills"},
		{".claude", "skills"},
		{".codex", "skills"},
		{".gemini", "antigravity", "skills"},
	}
)

type Loader struct {
	Dir    string
	Skills map[string]*Skill
}

func NewLoader(dir string) *Loader {
	return &Loader{Dir: dir, Skills: map[string]*Skill{}}
}

func (l *Loader) Load() error {
	dir := filepath.Join(flow.CwdOrPanic(), l.Dir)
	files, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, file := range files {
		if file.IsDir() {
			skillMDPath := filepath.Join(l.Dir, file.Name(), "SKILL.md")
			if _, err := os.Stat(skillMDPath); os.IsNotExist(err) {
				continue
			}
			skillMD, err := os.ReadFile(skillMDPath)
			if err != nil {
				log.Printf("failed to read skill MD file: %v", err)
				continue
			}
			skill, err := ParseSkillMD(string(skillMD))
			if err != nil {
				log.Printf("failed to parse skill MD file: %v", err)
				continue
			}
			skill.Dir = filepath.Join(l.Dir, file.Name())
			l.Skills[skill.Name] = skill
			fmt.Printf("loaded skill: %s,%s,%s\n", skill.Name, skill.Description, skill.Dir)
		}
	}
	return nil
}

func (l *Loader) List() []string {
	return slices.Collect(maps.Keys(l.Skills))
}

func (l *Loader) GetDescriptions() string {
	if len(l.Skills) == 0 {
		return "(no skills loaded)"
	}

	return strings.Join(seqs.Map(slices.Collect(maps.Values(l.Skills)), func(skill *Skill) string {
		return fmt.Sprintf("- %s: %s", skill.Name, skill.Description)
	}), "\n")
}

func (l *Loader) GetSkillContent(name string) string {
	skill, ok := l.Skills[name]
	if !ok {
		return ""
	}
	return skill.GetContent()
}

func LoadExternalSkills() ([]*Loader, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	loaders := []*Loader{}
	for _, dirs := range ExternalSkillsDirs {
		dirPath := filepath.Join(home, filepath.Join(dirs...))
		if _, err := os.Stat(dirPath); os.IsNotExist(err) {
			continue
		}
		loader := NewLoader(dirPath)
		err = loader.Load()
		if err != nil {
			return nil, err
		}
		loaders = append(loaders, loader)
	}
	return loaders, nil
}
