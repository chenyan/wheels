package skills

import (
	"fmt"
	"testing"
)

func TestLoader(t *testing.T) {
	loader := NewLoader("./test_skills")
	loader.Load()
	fmt.Println(loader.List())
	fmt.Println(loader.GetDescriptions())
	fmt.Println(loader.GetSkillContent("pdf"))
}

func TestLoadExternalSkills(t *testing.T) {
	loaders, err := LoadExternalSkills()
	if err != nil {
		t.Fatalf("failed to load external skills: %v", err)
	}
	for _, loader := range loaders {
		fmt.Println(loader.List())
		fmt.Println(loader.GetDescriptions())
	}
}
