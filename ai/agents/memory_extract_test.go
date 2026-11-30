package agents

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/chenyan/wheels/ai"
	"github.com/chenyan/wheels/ai/agents/memory"
)

type fakeProviderExtract struct {
	response string
}

func (f *fakeProviderExtract) Generate(ctx context.Context, gen *ai.Gen) (*ai.GenOut, error) {
	return &ai.GenOut{Text: f.response, FinishReason: ai.FinishStop}, nil
}

func (f *fakeProviderExtract) Stream(ctx context.Context, gen *ai.Gen) (ai.StreamReader, error) {
	return nil, nil
}

func (f *fakeProviderExtract) GenerateImage(ctx context.Context, req *ai.Img) (*ai.ImgOut, error) {
	return nil, ai.ErrUnsupported
}

func TestMaybeExtractSessionMemory_WritesEntrypointAndTopicFile(t *testing.T) {
	t.Setenv("AGX_DISABLE_MEMORY", "")
	tmp := t.TempDir()
	p := &fakeProviderExtract{
		response: `{"memories":[{"name":"用户偏好输出简洁","description":"用户偏好简洁回答","type":"feedback","content":"用户多次强调回答要简洁直接。","index":"回答偏好：简洁"}]}`,
	}
	a := New(p, "test", "gpt-4o", 4096, "BASE", nil)
	if err := a.SyncMemoryFromWorkdir(tmp); err != nil {
		t.Fatal(err)
	}
	h := []ai.ModelMessage{
		ai.UserText("以后回答简洁一点"),
		{Role: ai.RoleAssistant, Parts: []ai.ContentPart{ai.TextPart{Text: "好的，后续我会更简洁。"}}},
	}
	if err := a.maybeExtractSessionMemory(context.Background(), &h); err != nil {
		t.Fatal(err)
	}
	ep, err := memory.MemEntrypoint(tmp)
	if err != nil {
		t.Fatal(err)
	}
	bs, err := os.ReadFile(ep)
	if err != nil {
		t.Fatal(err)
	}
	idx := string(bs)
	if !strings.Contains(idx, "用户偏好输出简洁") || !strings.Contains(idx, "/auto/") && !strings.Contains(idx, "(auto/") {
		t.Fatalf("unexpected MEMORY.md index: %s", idx)
	}
}
