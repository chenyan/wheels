package agents

import (
	"context"
	"path/filepath"
	"strings"
	"time"

	"github.com/chenyan/wheels/ai"
	"github.com/chenyan/wheels/ai/agents/memory"
	"github.com/chenyan/wheels/ai/agents/tools"
)

func (a *Agent) maybeAutoDream(ctx context.Context) error {
	if strings.TrimSpace(a.memoryWorkdir) == "" {
		return nil
	}
	res, err := memory.MaybeAutoDreamWithRunner(a.memoryWorkdir, time.Now(), func(workdir string, sessions []string) (int, error) {
		return a.runDreamLLMConsolidation(ctx, workdir, sessions)
	})
	if err != nil {
		return err
	}
	if res.Fired {
		Logger.Debug("memory auto-dream completed", "agent", a.Name, "detail", memory.FormatDreamResult(res))
	}
	return nil
}

func (a *Agent) runDreamLLMConsolidation(ctx context.Context, workdir string, sessions []string) (int, error) {
	memRoot, err := memory.MemRootClean(workdir)
	if err != nil {
		return 0, err
	}
	memInst, err := memory.BuildMemoryLines(workdir, memory.PromptOptions{
		DisplayName: "Workspace memory (dream consolidator)",
		SkipIndex:   false,
		ExtraGuidelines: []string{
			"You are running in auto-dream mode.",
			"Only read/write files under the memory directory.",
			"Do not modify non-memory files.",
			"Use four phases: Orient, Gather, Consolidate, Prune.",
		},
	})
	if err != nil {
		return 0, err
	}
	transcriptDir := filepath.Join(workdir, ".agx", "session")
	prompt := memory.BuildDreamPrompt(memRoot, transcriptDir, sessions)

	// Bind dreamAgent exclusively to an isolated Toolbox scoped to memRoot (no global tools.Workdir mutation).
	dreamTB := tools.NewToolbox(tools.ToolboxConfig{Workdir: memRoot})
	dreamMaxTokens := int64(1600)
	if a.Config.MaxOutputTokens > 0 && a.Config.MaxOutputTokens < dreamMaxTokens {
		dreamMaxTokens = a.Config.MaxOutputTokens
	}
	dreamAgent := New(a.provider, "auto_dream", a.Config.Model, dreamMaxTokens, memInst, []tools.Tool{
		dreamTB.GlobToolDef(),
		dreamTB.ReadFileToolDef(),
		dreamTB.EditFileToolDef(),
		dreamTB.WriteFileToolDef(),
	})

	before, _ := memory.ScanMemoryFilesForWorkdir(workdir)
	dreamRes, runErr := dreamAgent.RunLoop(ctx, LoopOptions{
		ResetHistory: true,
		MaxTurns:     8,
		MaxToolCalls: 64,
		Input:        ptrMessage(ai.UserText(prompt)),
	})
	if dreamRes != nil {
		a.addSideUsageMapCtx(context.Background(), dreamRes.UsageByModel)
	}
	if runErr != nil {
		return 0, runErr
	}
	after, _ := memory.ScanMemoryFilesForWorkdir(workdir)
	return absInt(len(after) - len(before)), nil
}

func ptrMessage(m ai.ModelMessage) *ai.ModelMessage { return &m }

func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
