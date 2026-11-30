package skills

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestLoader(t *testing.T) {
	loader := NewLoader("./test_skills")
	if err := loader.Load(); err != nil {
		t.Fatalf("loader.Load failed: %v", err)
	}
	fmt.Println(loader.List())
	fmt.Println(loader.GetDescriptions())
	fmt.Println(loader.GetSkillContent("pdf"))
}

func TestLoadExternalSkills(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	skillDir := filepath.Join(home, ".agents", "skills", "demo-skill")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := "---\nname: demo-skill\ndescription: Demo external skill\n---\n\n# Demo\n"
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	loaders, err := LoadExternalSkills()
	if err != nil {
		t.Fatalf("failed to load external skills: %v", err)
	}
	if len(loaders) != 1 {
		t.Fatalf("expected 1 external loader, got %d", len(loaders))
	}
	if got := loaders[0].GetSkillContent("demo-skill"); got == "" {
		t.Fatal("expected demo-skill content to be loaded from absolute HOME path")
	}
}

func TestLoader_DeterministicSortedOutput(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"zeta", "alpha", "mid"} {
		sd := filepath.Join(dir, name)
		if err := os.MkdirAll(sd, 0o755); err != nil {
			t.Fatal(err)
		}
		body := "---\nname: " + name + "\ndescription: desc " + name + "\n---\nbody\n"
		if err := os.WriteFile(filepath.Join(sd, "SKILL.md"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	l := NewLoader(dir)
	if err := l.Load(); err != nil {
		t.Fatal(err)
	}
	wantList := []string{"alpha", "mid", "zeta"}
	gotList := l.List()
	if len(gotList) != 3 || gotList[0] != wantList[0] || gotList[1] != wantList[1] || gotList[2] != wantList[2] {
		t.Fatalf("expected sorted list %v, got %v", wantList, gotList)
	}
	wantDesc := "- alpha: desc alpha\n- mid: desc mid\n- zeta: desc zeta"
	for i := 0; i < 10; i++ {
		if got := l.GetDescriptions(); got != wantDesc {
			t.Fatalf("iteration %d: non-deterministic descriptions:\ngot:\n%s\nwant:\n%s", i, got, wantDesc)
		}
	}
}
