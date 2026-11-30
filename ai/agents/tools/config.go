package tools

var (
	Workdir = "."
)

var (
	PresetTools = map[string]Tool{
		"bash":        BashToolDef,
		"glob":        GlobToolDef,
		"grep":        GrepToolDef,
		"read_file":   ReadFileToolDef,
		"edit_file":   EditFileToolDef,
		"write_file":  WriteFileToolDef,
		"todo_update": TodoUpdateToolDef,
		"diff_apply":  DiffApplyToolDef,
		"web_fetch":   WebFetchToolDef,
		"tui_input":   TUIInputToolDef,
	}
)
