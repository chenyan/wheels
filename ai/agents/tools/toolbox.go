package tools

import (
	"maps"
	"time"

	"github.com/chenyan/wheels/external/webfetch"
)

// ToolboxConfig configures an isolated [Toolbox] instance without mutating package globals.
type ToolboxConfig struct {
	Workdir              string
	BashTimeout          time.Duration
	MaxOutputBytes       int
	GracefulKillWait     time.Duration
	ReadMaxLines         int
	Sandbox              BashSandbox
	Fetcher              webfetch.Fetcher
	WebFetchTimeout      time.Duration
	WebFetchMaxBytes     int64
	AllowPrivateWebFetch bool
	AllowedStdinEnvVars  map[string]bool
	// StripSensitiveEnv strips common secret env vars from bash children when nil or true.
	StripSensitiveEnv *bool
	InputHandler      InputHandler
	SSHManager        *SSHManager
	Todos             *TodoList
	MaxTodoItems      int
}

// Toolbox encapsulates per-agent tool configuration and runtime state (workdir, todo list,
// sandbox, web fetcher, input handler, SSH manager) so multiple agents can run concurrently
// without sharing package-level mutable globals.
type Toolbox struct {
	cfg ToolboxConfig
}

// NewToolbox creates an isolated Toolbox with sensible defaults for zero-valued fields.
func NewToolbox(cfg ToolboxConfig) *Toolbox {
	if cfg.Workdir == "" {
		cfg.Workdir = "."
	}
	if cfg.BashTimeout <= 0 {
		cfg.BashTimeout = DefaultBashTimeout
	}
	if cfg.MaxOutputBytes <= 0 {
		cfg.MaxOutputBytes = 512 * 1024
	}
	if cfg.GracefulKillWait <= 0 {
		cfg.GracefulKillWait = 2 * time.Second
	}
	if cfg.ReadMaxLines <= 0 {
		cfg.ReadMaxLines = 1000
	}
	if cfg.WebFetchTimeout <= 0 {
		cfg.WebFetchTimeout = 30 * time.Second
	}
	if cfg.WebFetchMaxBytes <= 0 {
		cfg.WebFetchMaxBytes = 2 * 1024 * 1024
	}
	if cfg.MaxTodoItems <= 0 {
		cfg.MaxTodoItems = 20
	}
	if cfg.Todos == nil {
		cfg.Todos = NewTodoList()
	}
	if cfg.AllowedStdinEnvVars != nil {
		cfg.AllowedStdinEnvVars = maps.Clone(cfg.AllowedStdinEnvVars)
	}
	return &Toolbox{cfg: cfg}
}

func (tb *Toolbox) stripSensitiveEnv() bool {
	if tb.cfg.StripSensitiveEnv == nil {
		return true
	}
	return *tb.cfg.StripSensitiveEnv
}

// defaultToolbox snapshots current package-level globals for legacy top-level tool functions.
func defaultToolbox() *Toolbox {
	strip := StripSensitiveEnv
	todos := Todos
	if todos == nil {
		todos = NewTodoList()
	}
	return &Toolbox{
		cfg: ToolboxConfig{
			Workdir:              Workdir,
			BashTimeout:          Timeout,
			MaxOutputBytes:       MaxOutputBytes,
			GracefulKillWait:     GracefulKillWait,
			ReadMaxLines:         ReadMaxLines,
			Sandbox:              DefaultBashSandbox,
			Fetcher:              Fetcher,
			WebFetchTimeout:      WebFetchTimeout,
			WebFetchMaxBytes:     WebFetchMaxBytes,
			AllowPrivateWebFetch: AllowPrivateWebFetch,
			AllowedStdinEnvVars:  AllowedStdinEnvVars,
			StripSensitiveEnv:    &strip,
			InputHandler:         DefaultInputHandler,
			Todos:                todos,
			MaxTodoItems:         MaxTodoItems,
		},
	}
}

// Workdir returns the configured working directory of this toolbox.
func (tb *Toolbox) Workdir() string {
	return tb.cfg.Workdir
}

// Todos returns the toolbox's dedicated TodoList instance.
func (tb *Toolbox) Todos() *TodoList {
	return tb.cfg.Todos
}

func (tb *Toolbox) BashToolDef() Tool {
	return Tool{
		Name:        "bash",
		Description: BashToolDef.Description,
		InputSchema: BashToolDef.InputSchema,
		Function:    tb.Bash,
	}
}

func (tb *Toolbox) ReadFileToolDef() Tool {
	return Tool{
		Name:        "read_file",
		Description: ReadFileToolDef.Description,
		InputSchema: ReadFileToolDef.InputSchema,
		Function:    tb.ReadFile,
	}
}

func (tb *Toolbox) WriteFileToolDef() Tool {
	return Tool{
		Name:        "write_file",
		Description: WriteFileToolDef.Description,
		InputSchema: WriteFileToolDef.InputSchema,
		Function:    tb.WriteFile,
	}
}

func (tb *Toolbox) EditFileToolDef() Tool {
	return Tool{
		Name:        "edit_file",
		Description: EditFileToolDef.Description,
		InputSchema: EditFileToolDef.InputSchema,
		Function:    tb.EditFile,
	}
}

func (tb *Toolbox) DiffApplyToolDef() Tool {
	return Tool{
		Name:        "diff_apply",
		Description: DiffApplyToolDef.Description,
		InputSchema: DiffApplyToolDef.InputSchema,
		Function:    tb.DiffApply,
	}
}

func (tb *Toolbox) GlobToolDef() Tool {
	return Tool{
		Name:        "glob",
		Description: GlobToolDef.Description,
		InputSchema: GlobToolDef.InputSchema,
		Function:    tb.Glob,
	}
}

func (tb *Toolbox) GrepToolDef() Tool {
	return Tool{
		Name:        "grep",
		Description: GrepToolDef.Description,
		InputSchema: GrepToolDef.InputSchema,
		Function:    tb.Grep,
	}
}

func (tb *Toolbox) TodoUpdateToolDef() Tool {
	return Tool{
		Name:        "todo_update",
		Description: TodoUpdateToolDef.Description,
		InputSchema: TodoUpdateToolDef.InputSchema,
		Function:    tb.TodoUpdate,
	}
}

func (tb *Toolbox) WebFetchToolDef() Tool {
	return Tool{
		Name:        "web_fetch",
		Description: WebFetchToolDef.Description,
		InputSchema: WebFetchToolDef.InputSchema,
		Function:    tb.WebFetch,
	}
}

func (tb *Toolbox) TUIInputToolDef() Tool {
	return Tool{
		Name:        "tui_input",
		Description: TUIInputToolDef.Description,
		InputSchema: TUIInputToolDef.InputSchema,
		Function:    tb.TUIInput,
	}
}

// PresetTools returns a fresh map of preset tools bound exclusively to this Toolbox.
func (tb *Toolbox) PresetTools() map[string]Tool {
	out := map[string]Tool{
		"bash":        tb.BashToolDef(),
		"glob":        tb.GlobToolDef(),
		"grep":        tb.GrepToolDef(),
		"read_file":   tb.ReadFileToolDef(),
		"edit_file":   tb.EditFileToolDef(),
		"write_file":  tb.WriteFileToolDef(),
		"todo_update": tb.TodoUpdateToolDef(),
		"diff_apply":  tb.DiffApplyToolDef(),
		"web_fetch":   tb.WebFetchToolDef(),
		"tui_input":   tb.TUIInputToolDef(),
	}
	if tb.cfg.SSHManager != nil {
		out["ssh_bash"] = GenerateSSHBashToolDef(tb.cfg.SSHManager)
	}
	return out
}
