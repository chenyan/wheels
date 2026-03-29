package tools

import (
	"strings"
	"testing"
)

func TestRenderTUIEmpty(t *testing.T) {
	tl := &TodoList{Items: nil}

	out := tl.RenderTUI()

	if !strings.Contains(out, "Todo") {
		t.Fatalf("expected title %q in output, got:\n%s", "Todo", out)
	}
	if !strings.Contains(out, "暂无任务") {
		t.Fatalf("expected empty hint %q in output, got:\n%s", "暂无任务", out)
	}
}

func TestRenderTUIWithItems(t *testing.T) {
	tl := &TodoList{
		Items: []TodoItem{
			{
				Content:    "待处理任务",
				Status:     PendingTodo,
				ActiveForm: "准备处理",
			},
			{
				Content:    "进行中任务",
				Status:     InProgress,
				ActiveForm: "正在处理",
			},
			{
				Content:    "完成任务",
				Status:     CompletedTodo,
				ActiveForm: "已完成",
			},
		},
	}

	out := tl.RenderTUI()
	print(out)

	// 不检查具体 ANSI 颜色码，只检查核心文案符号是否存在，避免测试过于脆弱。
	cases := []string{
		"Todo",
		"☐ 待处理任务",
		"● 进行中任务 · 正在处理",
		"✔ 完成任务",
		"1/3 完成",
	}

	for _, want := range cases {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in output, got:\n%s", want, out)
		}
	}
}
