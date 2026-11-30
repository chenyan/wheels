package agents

import (
	"context"
	"strings"
	"testing"

	"github.com/chenyan/wheels/ai"
	"github.com/chenyan/wheels/ai/agents/memory"
)

func TestAgent_SyncMemoryFromWorkdir_split(t *testing.T) {
	t.Setenv("AGX_DISABLE_MEMORY", "")
	tmp := t.TempDir()
	p := &fakeProvider{}
	a := New(p, "test", "gpt-4o", 4096, "You are a helper.", nil)
	if err := a.SyncMemoryFromWorkdir(tmp); err != nil {
		t.Fatal(err)
	}
	// Default InjectSplit: instructions in system, not the MEMORY.md "Contents of" block.
	msgs := []ai.ModelMessage{{Role: ai.RoleUser, Parts: []ai.ContentPart{ai.TextPart{Text: "hi"}}}}
	req := a.genRequest(&msgs)
	if !strings.Contains(req.System, ".agx") || !strings.Contains(req.System, "helper") {
		t.Fatalf("system should merge base + memory instructions:\n%s", req.System)
	}
	if strings.Contains(req.System, "Contents of ") {
		t.Fatalf("split mode should not put MEMORY.md index in system:\n%s", req.System)
	}
	if a.MemoryUserIndexMessage() == "" || !strings.Contains(a.MemoryUserIndexMessage(), "Contents of ") {
		t.Fatalf("index block should be available for user injection:\n%q", a.MemoryUserIndexMessage())
	}
}

func TestAgent_SyncMemoryFromWorkdir_combined(t *testing.T) {
	t.Setenv("AGX_DISABLE_MEMORY", "")
	tmp := t.TempDir()
	p := &fakeProvider{}
	a := New(p, "test", "gpt-4o", 4096, "BASE", nil)
	cfg := memory.DefaultSyncConfig()
	cfg.Mode = memory.InjectCombined
	if err := a.SyncMemoryFromWorkdirWithConfig(tmp, cfg); err != nil {
		t.Fatal(err)
	}
	req := a.genRequest(&[]ai.ModelMessage{})
	if !strings.Contains(req.System, "BASE") || !strings.Contains(req.System, "## "+memory.EntrypointName) {
		t.Fatalf("combined should include index in system:\n%s", req.System)
	}
	if a.MemoryUserIndexMessage() != "" {
		t.Fatal("combined mode should not set user index message")
	}
}

func TestAgent_SyncMemoryFromWorkdir_disabled(t *testing.T) {
	t.Setenv("AGX_DISABLE_MEMORY", "1")
	tmp := t.TempDir()
	p := &fakeProvider{}
	a := New(p, "test", "gpt-4o", 4096, "BASE", nil)
	if err := a.SyncMemoryFromWorkdir(tmp); err != nil {
		t.Fatal(err)
	}
	req := a.genRequest(&[]ai.ModelMessage{})
	if req.System != "BASE" {
		t.Fatalf("got %q", req.System)
	}
}

// fakeProvider implements minimal ai.Provider for genRequest inspection.
type fakeProvider struct{}

func (f *fakeProvider) Generate(ctx context.Context, gen *ai.Gen) (*ai.GenOut, error) {
	return nil, nil
}

func (f *fakeProvider) Stream(ctx context.Context, gen *ai.Gen) (ai.StreamReader, error) {
	return nil, nil
}

func (f *fakeProvider) GenerateImage(ctx context.Context, req *ai.Img) (*ai.ImgOut, error) {
	return nil, ai.ErrUnsupported
}
