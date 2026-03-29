package tools

import (
	"encoding/json"
	"fmt"
	"strings"

	lipgloss "charm.land/lipgloss/v2"
	"github.com/chenyan/wheels/funcs/seqs"
)

var (
	MaxTodoItems  = 20
	MaxInProgress = 1

	Todos = NewTodoList()
)

type TodoUpdateInput struct {
	Items []TodoItem `json:"items"`
}

var TodoUpdateToolDef = Tool{
	Name:        "todo_update",
	Description: "Update the task list. Use to plan and track progress. The status can be `pending`, `completed`, `in_progress`.",
	InputSchema: GenerateSchema[TodoUpdateInput](),
	Function:    TodoUpdate,
}

const (
	PendingTodo   = "pending"
	CompletedTodo = "completed"
	InProgress    = "in_progress"
)

type TodoItem struct {
	Content    string `json:"content"`
	Status     string `json:"status"`
	ActiveForm string `json:"active_form" jsonschema_description:"Present tense action, e.g. 'Reading files'"`
}

type TodoList struct {
	Items []TodoItem `json:"items"`
}

func NewTodoList() *TodoList {
	return &TodoList{
		Items: []TodoItem{},
	}
}

func (tl *TodoList) Update(items []TodoItem) (string, error) {
	validated := make([]TodoItem, 0, len(items))
	inProgressCount := 0

	for i, item := range items {
		if strings.TrimSpace(item.Content) == "" {
			return "", fmt.Errorf("item %d is empty", i)
		}

		if !seqs.In(item.Status, PendingTodo, CompletedTodo, InProgress) {
			return "", fmt.Errorf("item %d has invalid status: %s", i, item.Status)
		}

		if item.ActiveForm == "" {
			return "", fmt.Errorf("item %d has no active form", i)
		}

		if item.Status == InProgress {
			inProgressCount++
		}

		validated = append(validated, item)

	}
	if len(validated) >= MaxTodoItems {
		return "", fmt.Errorf("too many items: %d", len(validated))
	}

	// if inProgressCount >= MaxInProgress {
	// 	return "", fmt.Errorf("too many in progress items: %d", inProgressCount)
	// }
	tl.Items = validated
	return tl.RenderTUI(), nil
}

func (tl *TodoList) Render() string {
	// Render the todo list as human-readable text.
	// 	Format:
	// 	[x] Completed task
	// 	[>] In progress task <- Doing something...
	// 	[ ] Pending task
	// 	(2/3 completed)
	// This rendered text is what the model sees as the tool result.
	// It can then update the list based on its current state.

	if len(tl.Items) == 0 {
		return "(empty)"
	}

	var sb strings.Builder
	completed := 0

	for _, item := range tl.Items {
		switch item.Status {
		case CompletedTodo:
			sb.WriteString("[x] ")
			sb.WriteString(item.Content)
			completed++
		case InProgress:
			sb.WriteString("[>] ")
			sb.WriteString(item.Content)
			if item.ActiveForm != "" {
				sb.WriteString(" <- ")
				sb.WriteString(item.ActiveForm)
			}
		case PendingTodo:
			sb.WriteString("[ ] ")
			sb.WriteString(item.Content)
		}
		sb.WriteString("\n")
	}

	fmt.Fprintf(&sb, "(%d/%d completed)", completed, len(tl.Items))
	return sb.String()
}

var todoPanelBG = lipgloss.Color("#e8e8ec")

func joinTodoPanel(lines []string) string {
	maxW := 0
	for _, l := range lines {
		if w := lipgloss.Width(l); w > maxW {
			maxW = w
		}
	}
	lineStyle := lipgloss.NewStyle().
		Background(todoPanelBG).
		Padding(0, 1).
		Width(maxW + 2)
	padded := make([]string, len(lines))
	for i, l := range lines {
		padded[i] = lineStyle.Render(l)
	}
	return lipgloss.JoinVertical(lipgloss.Left, padded...)
}

func (tl *TodoList) RenderTUI() string {
	if len(tl.Items) == 0 {
		emptyStyle := lipgloss.NewStyle().
			Foreground(lipgloss.Color("#71717a")).
			Faint(true)
		titleStyle := lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#6d28d9"))

		title := titleStyle.Render("Todo")
		body := emptyStyle.Render("暂无任务")

		return joinTodoPanel([]string{title, body})
	}

	titleStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#6d28d9"))

	completedStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#15803d"))
	inProgressStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#a16207"))
	pendingStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#52525b"))

	lines := make([]string, 0, len(tl.Items)+2)
	lines = append(lines, titleStyle.Render("Todo"))

	completed := 0

	for _, item := range tl.Items {
		switch item.Status {
		case CompletedTodo:
			line := fmt.Sprintf("✔ %s", item.Content)
			lines = append(lines, completedStyle.Render(line))
			completed++
		case InProgress:
			text := item.Content
			if item.ActiveForm != "" {
				text = fmt.Sprintf("%s · %s", text, item.ActiveForm)
			}
			line := fmt.Sprintf("● %s", text)
			lines = append(lines, inProgressStyle.Render(line))
		case PendingTodo:
			line := fmt.Sprintf("☐ %s", item.Content)
			lines = append(lines, pendingStyle.Render(line))
		}
	}

	summary := fmt.Sprintf("%d/%d 完成", completed, len(tl.Items))
	summaryStyle := lipgloss.NewStyle().
		Faint(true).
		Foreground(lipgloss.Color("#71717a"))
	lines = append(lines, summaryStyle.Render(summary))

	return joinTodoPanel(lines)
}

func TodoUpdate(input json.RawMessage, printMessage func(message string)) (string, error) {
	var todoUpdateInput TodoUpdateInput
	err := json.Unmarshal(input, &todoUpdateInput)
	if err != nil {
		return "", err
	}
	printMessage(fmt.Sprintf("Todo(%d items)", len(todoUpdateInput.Items)))
	r, err := Todos.Update(todoUpdateInput.Items)
	if err != nil {
		return "", err
	}
	return r, nil
}
