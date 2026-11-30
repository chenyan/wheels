# `wheels/ai` 简明使用手册（Agent / 开发者速查）

> **Module**：`github.com/chenyan/wheels`（Go 1.26）
> 本文面向后续开发或使用 `wheels/ai` 的 Agent 与工程师，提供最简接入范式、核心 API 速查及关键不变量（已涵盖 Phase 1–4 全部最新变更）。

---

## 1. 包结构速览

| Import Path（前缀 `github.com/chenyan/wheels/`） | 职责 |
|---|---|
| `ai` | 核心模型协议：`Provider`、`Gen`/`GenOut`、`ModelMessage`、`ContentPart`、`StreamReader`、`LLM`/`LLM2`、UTF-8 截断辅助函数 |
| `ai/providers` | Provider 工厂（`NewProviderWithOptions`）、模型名解析（`ParseModelRef`）、`env(VAR)` 展开、重试中间件（`WithRetry`）、脱敏 HTTP Debug 日志 |
| `ai/providers/anthropic` | Anthropic Messages API 适配（流式/非流式、Extended Thinking、Prompt Caching、Base64 图片、自动合并连续同角色） |
| `ai/providers/openai` | OpenAI Chat Completions & Images API 适配（流式自动采集尾包 `Usage`、`ReasoningEffort`、缓存/推理 Token） |
| `ai/agents` | `Agent` 运行循环（`RunLoop`）、上下文压缩（`DefaultCompactor`）、HITL 标记、SubAgent 委派、异步记忆提取与 Dream |
| `ai/agents/tools` | 实例化 `Toolbox`、`os.OpenRoot` 沙箱文件工具、`grep`/`glob`/`bash`/`ssh_bash`/`todo`/`tui_input`/`web_fetch`/`skill`/`task` |
| `ai/agents/memory` | 工作区记忆目录 `.agx/memory`、注入模式（`InjectSplit`/`InjectCombined`）、安全路径校验、截断与原子跨平台 Dream 锁 |
| `ai/agents/skills` | Progressive Disclosure `SKILL.md` 加载器（确定性排序，兼容绝对路径与软链接目录） |
| `ai/session` | 会话模型、编解码（含 `ThinkingPart`/`CacheControl`）、`FileStore`（JSONL）、`SQLStore` |
| `ai/prompts` | `text/template` + `{{include}}` 渲染（`RenderString`/`IncludeRoot`）与 YAML/TOML Frontmatter 解析（`ParseDoc`） |

---

## 2. 创建 Provider 与调用模型

### 2.1 构造 Provider（推荐 `NewProviderWithOptions`）

```go
import (
    "net/http"
    "os"
    "time"

    "github.com/chenyan/wheels/ai"
    "github.com/chenyan/wheels/ai/providers"
)

kind, modelID := providers.ParseModelRef("openai/gpt-4.1") // 无 "/" 默认 "anthropic"
apiKey := providers.ResolveAgxValue("env(OPENAI_API_KEY)") // 展开 env(VAR)

p, err := providers.NewProviderWithOptions(providers.ProviderOptions{
    APIBase:          "https://api.openai.com/v1", // 本地 http://localhost:11434/v1 等回环地址自动免 APIKey
    APIKey:           apiKey,
    Kind:             kind, // "anthropic" | "openai"
    AllowEmptyAPIKey: false,
    HTTPClient:       &http.Client{Timeout: 120 * time.Second},
    DebugWriter:      os.Stderr, // 自动脱敏 Authorization / x-api-key / api-key / Cookie；nil 且 Verbose=true 时默认打 stderr
    Retry:            providers.DefaultRetryConfig(), // 3 次指数退避+抖动，自动识别 429/5xx/529/Retry-After，不重试 4xx/取消
})
```

> 若仅需单次快速调用，可用 `ai.LLM(ctx, p, modelID, prompt, stream, onText)` 或 `ai.LLM2(ctx, p, modelID, system, prompt, stream, onText)`（流式正常结束返回 `nil` 并自动 `Close()`）。

### 2.2 流式调用与 `StreamReader` 契约

**规则：调用 `p.Stream(...)` 后必须 `defer reader.Close()`**，防止提前中止或异常路径泄漏 HTTP 连接。

```go
reader, err := p.Stream(ctx, &ai.Gen{
    Model:           modelID,
    System:          "You are a helpful coding assistant.",
    Messages:        []ai.ModelMessage{ai.UserText("解释一下 Go os.Root")},
    CacheSystem:     true,            // Anthropic: 缓存 System 块
    CacheTools:      true,            // Anthropic: 缓存工具定义尾部断点
    ReasoningEffort: "medium",        // OpenAI: "low" | "medium" | "high"
    // ThinkingBudget: ptrInt64(4096), // Anthropic: 启用 Extended Thinking
})
if err != nil {
    return err
}
defer reader.Close()

for {
    ev, err := reader.Next(ctx)
    if errors.Is(err, io.EOF) {
        break
    }
    if err != nil {
        return err
    }
    switch ev.Kind {
    case ai.StreamKindThinkingDelta:
        // ev.Thinking
    case ai.StreamKindTextDelta:
        // ev.Text
    case ai.StreamKindToolCallStart:
        // ev.ToolCallID, ev.ToolName（已自动 SanitizeToolName）
    case ai.StreamKindToolCallDelta:
        // ev.ToolCallID, ev.ToolArgsDelta
    case ai.StreamKindToolCallEnd:
        // ev.ToolCallID（OpenAI 按索引排序确定性触发）
    case ai.StreamKindFinish:
        // ev.Finish.Reason, ev.Finish.Usage, ev.Finish.Out（完整聚合消息，含 tool_calls / thinking）
    case ai.StreamKindError:
        return ev.Err
    }
}
```

### 2.3 消息与 `Usage` 关键约定

- **工具结果角色统一为 `ai.RoleTool`**：单条 `RoleTool` 消息可包含多个并行 `ai.ToolResultPart`。Anthropic 适配器会自动把相邻 `RoleTool` 合并为 Anthropic `user` 消息；OpenAI 适配器会拆分为多条 `tool` 消息。
- **图片输入 `ai.ImagePart`**：Anthropic 与 OpenAI 均支持公网 URL 及 `data:image/png;base64,...` Data URL。
- **思考块 `ai.ThinkingPart`**：Anthropic 返回的 `ThinkingBlock` / `RedactedThinkingBlock` 会保留 `Signature`/`Redacted` 字段以便多轮工具调用原样回传；OpenAI 适配器在发送历史时会自动忽略 `ThinkingPart`，保证跨 Provider 切换会话不报错。
- **`Usage` 跨 Provider 归一化**：
  - `PromptTokens` 始终代表**总输入 Token**（Anthropic 已自动加总 `InputTokens + CacheCreationInputTokens + CacheReadInputTokens`，与 OpenAI 口径一致）。
  - 细分字段：`CacheCreationInputTokens`、`CacheReadInputTokens`、`ReasoningTokens`。
  - OpenAI 流式默认开启 `stream_options.include_usage=true`；若对接不支持该字段的老代理，可设置 `openaiClient.DisableStreamUsage = true`。

---

## 3. 使用 `tools.Toolbox`（推荐，替代全局状态）

**强烈建议**在并发或多 Agent 场景下使用 `tools.NewToolbox`，不要直接修改包级全局变量（如 `tools.Workdir`、`tools.Todos`）。

```go
import "github.com/chenyan/wheels/ai/agents/tools"

tb := tools.NewToolbox(tools.ToolboxConfig{
    Workdir:              "/path/to/repo", // 文件工具内部使用 os.OpenRoot 强沙箱，阻断 .. 与符号链接逃逸
    BashTimeout:          60 * time.Second,
    MaxOutputBytes:       512 * 1024,      // 超限后持续排空 pipe，不会导致子进程死锁
    AllowedStdinEnvVars:  map[string]bool{"SUDO_PASSWORD": true}, // 默认空，禁止 @env:VAR 任意读环境变量
    AllowPrivateWebFetch: false,           // 默认阻断回环/私网/云元数据 SSRF
    InputHandler: func(ctx context.Context, in tools.TUIInputInput) (string, error) {
        // 注入宿主 UI / Web / 测试交互，解耦终端 huh
        return "yes", nil
    },
    // SSHManager: sshMgr, // 可选：配置后 PresetTools() 自动包含 "ssh_bash"
})

preset := tb.PresetTools() // 返回独立副本，含 bash/glob/grep/read_file/edit_file/write_file/diff_apply/todo_update/web_fetch/tui_input
```

### 内置工具行为要点

| 工具名 | 关键行为与安全特性 |
|---|---|
| `read_file` | 基于 `os.OpenRoot`；使用 `bufio.Reader` **无 64KB 单行限制**；自动拒读目录与二进制文件；支持 `offset`/`limit` 分页 |
| `write_file` | 基于 `os.OpenRoot` + 原子临时文件替换；**允许空内容**；自动建父目录；保留已有文件权限；拒绝通过逃逸/悬空符号链接写入 |
| `edit_file` | 基于 `os.OpenRoot` + 原子替换；**默认要求 `old_str` 唯一匹配**（多处匹配报错，传 `replace_all: true` 才全部替换）；新建自动建目录并返回 `"Ok"` |
| `diff_apply` | 基于 `os.OpenRoot` 校验路径与符号链接 + 原子写回；保留文件权限；自动关闭源句柄 |
| `glob` | 默认扫描 `Toolbox.Workdir`（不再误扫进程 CWD）；基于 `os.Root.FS()`；默认跳过 `.git`/`node_modules`；响应 `ctx` 取消 |
| `grep` | 支持 Go 正则、`glob` 过滤、`case_insensitive`、`max_results`（默认 100 上限 500）；跳过二进制/`.git`/`node_modules`；响应 `ctx` |
| `bash` | 响应 `ctx` 取消（进程组 `SIGINT` → `SIGKILL`）；超 `MaxOutputBytes` 自动截断并持续排空 pipe 防死锁；默认过滤子进程敏感密钥 env（`StripSensitiveEnv=true`） |
| `ssh_bash` | `SSHManager` 按 `host:port:username` 索引；短锁建连/开 Session，命令执行期不持连接锁（支持多路复用与无阻塞 `Close`）；`ctx` 取消发 `SIGTERM` |
| `todo_update` | 线程安全（`sync.RWMutex`）；返回**纯文本 `Render()`**（不再把 ANSI 颜色码塞进模型历史）；UI 展示可单独调用 `tb.Todos().RenderTUI()` |
| `tui_input` | 优先调用 `ToolboxConfig.InputHandler`（或 `DefaultInputHandler`），未配置时才回退终端 `huh` |
| `web_fetch` | 仅允许 `http`/`https`；`validateFetchURL` + `net.Dialer.Control` + `CheckRedirect` 防 SSRF；`Fetcher == nil` 时自动降级到安全 HTTP 抓取（带超时与 `WebFetchMaxBytes` 限制） |
| `skill` / `task` | `tools.GenerateSkillToolDef(loader)`（未知技能返回 `error`）；`ag.TaskToolDef()` / `tools.GenerateTaskToolDefWithRunner` 委派子 Agent |

### 自定义工具签名

```go
myTool := tools.Tool{
    Name:        "my_tool",
    Description: "Do something",
    InputSchema: tools.GenerateSchema[MyInput](),
    Function: func(ctx context.Context, input json.RawMessage, onData func(string)) (string, error) {
        if err := ctx.Err(); err != nil {
            return "", err
        }
        in, err := tools.ParseInput[MyInput](input)
        if err != nil {
            return "", err
        }
        if onData != nil {
            onData("working...")
        }
        return "done", nil
    },
}
```

---

## 4. 构建与运行 `agents.Agent`

### 4.1 组装 Agent、压缩器、SubAgent、记忆与会话

```go
import (
    "github.com/chenyan/wheels/ai"
    "github.com/chenyan/wheels/ai/agents"
    "github.com/chenyan/wheels/ai/agents/memory"
    "github.com/chenyan/wheels/ai/session"
)

// 1. 注册自定义模型上下文窗口（可选；内置已覆盖 gpt-4.1/gemini-2 1M、gpt-5 400K、claude/o3 200K 等）
agents.RegisterModelContextSize("my-private-model", 256000)

// 2. 创建主 Agent 并挂载独立 Toolbox 工具
tb := tools.NewToolbox(tools.ToolboxConfig{Workdir: workdir})
var toolList []tools.Tool
for _, t := range tb.PresetTools() {
    toolList = append(toolList, t)
}
ag := agents.New(p, "main", modelID, 8192, systemPrompt, toolList)
ag.Config.CacheSystem = true
ag.Config.CacheTools = true

// 3. 配置安全压缩器（绝不切开 tool_call/tool_result 配对，UTF-8 安全截断）
ag.SetCompactor(agents.NewDefaultCompactor(agents.CompactConfig{
    Micro: agents.MicroCompactConfig{Enabled: true, ThresholdChars: 4000, KeepHeadChars: 400, KeepTailChars: 300},
    Auto:  agents.AutoCompactConfig{Enabled: true, TriggerUsageRatio: 0.72, KeepRecentMessages: 8, MaxSourceChars: 120000},
}))

// 4. 挂载 SubAgent（可选）
sub := agents.New(p, "researcher", modelID, 4096, "Research subagent", []tools.Tool{tb.GlobToolDef(), tb.GrepToolDef(), tb.ReadFileToolDef()})
ag.AddSubAgent("researcher", sub)
ag.AddTool(ag.TaskToolDef())

// 5. 启用工作区记忆与异步后台整理（可选）
ag.AsyncMemory = true // 不阻塞 RunLoop 返回；退出进程前调用 ag.WaitMemory()
_ = ag.SyncMemoryFromWorkdirWithConfig(workdir, memory.DefaultSyncConfig()) // 默认 InjectSplit 保 Prompt Cache

// 6. 绑定会话持久化并执行 RunLoop
store := &session.FileStore{Dir: filepath.Join(workdir, ".agx", "session")}
sess := session.New()
sess.Title = "重构任务"

userIn := ai.UserText("帮我搜索并重构 foo.go")
res, err := ag.RunLoop(ctx, agents.LoopOptions{
    Input:              &userIn,
    History:            sess.HistoryPtr(),
    MaxTurns:           24,
    MaxToolCalls:       64,    // 命中上限时自动为同轮剩余 tool_call 补齐错误 tool_result，保持历史合法
    MaxToolResultChars: 16000, // 按 Unicode rune 截断，不破坏中文 UTF-8
    OnThinkingDelta:    func(d string) { /* 可选展示思考流 */ },
    OnTextDelta:        func(d string) { fmt.Print(d) },
    OnToolCall:         func(name string, args json.RawMessage) {},
    OnToolData:         func(name, data string) {},
    OnToolError:        func(name, content string) {},
    OnToolDone:         func(name, content string, isErr bool) {},
})
sess.Touch()
_ = store.Save(ctx, sess)
defer ag.WaitMemory()
```

### 4.2 从 Markdown/TOML 文件加载 Agent

- `agents.NewFromFile(path, vars)` / `agents.NewFromToml(tomlStr, vars)` / `agents.NewAgentLoader(dir, vars).Load()`
- 内部已切换为 `prompts.RenderString`，模板语法错误会返回 `error` 而不是 `panic`。

---

## 5. 会话持久化（`ai/session`）与 Prompt 模板（`ai/prompts`）

### 5.1 `session` 注意事项
- **ID 规则**：`session.ValidateID` 仅允许 `^[A-Za-z0-9_-]{1,128}$`，防止路径穿越与 Glob 注入；默认由 `session.New()` 生成 32 位十六进制 ID。
- **`FileStore`**：
  - 权限为目录 `0o700`、文件 `0o600`；内置 `sync.Mutex` 线程安全；采用 `bufio.Reader` **无 4MB 单行上限**。
  - 仅尾部追加新消息时走 `O_APPEND`；一旦修改元数据（`Title`/`UID`/`AgentName`/`Workdir`）或历史发生压缩/原地修改（`AutoCompact`/`SetMessages`/HITL 剥离），自动回退原子全量重写。
  - `Messages()` / `SetMessages()` / `Fork()` 均为**深拷贝**（含 `Parts` 与 `ToolCallPart.Arguments`）。
- **`SQLStore`**：时间戳采用固定宽度 9 位纳秒 UTC 格式（`"2006-01-02T15:04:05.000000000Z"`），确保 `ORDER BY updated_at DESC` 严格准确；运行 SQL 集成测试使用 `go test -race -tags=sqlsession ./ai/session/...`。

### 5.2 `prompts` 模板与文档解析
- **库代码请使用 `prompts.RenderString` / `prompts.RenderStringWithOptions`**（返回 `error`），避免使用会 `panic` 的旧版 `prompts.LoadString`。
- 若模板来自外部/用户目录且启用了 `{{include ...}}`，务必传入 `prompts.RenderOptions{IncludeRoot: baseDir}`，内部通过 `os.OpenRoot` 阻止 `../` 越界读取。
- `prompts.ParseDoc[T](text, prompts.MetaYAMLParser[T])` 已兼容 `\r\n` 并严格逐行匹配 `---` 分隔线。

---

## 6. 给后续 Agent 的硬规则清单（Do / Don't）

1. **DO** 在 `p.Stream(...)` 后始终 `defer reader.Close()`。
2. **DO** 将工具执行结果以 `ai.RoleTool` 写入 `[]ai.ModelMessage`，不要再放进 `ai.RoleUser`。
3. **DO** 在新代码与测试中使用 `tools.NewToolbox(...)` 隔离工作目录和状态，**DON'T** 修改全局 `tools.Workdir` / `tools.Todos`。
4. **DO** 在截断包含中文或任意用户文本的字符串时使用 `ai.TruncateRunes` / `ai.TruncateTailRunes` / `ai.TruncateBytesUTF8`，**DON'T** 直接 `s[:n]` 字节切片。
5. **DO** 在自定义工具中尊重传入的 `ctx`（`ctx.Err()` / `exec.CommandContext` / `http.NewRequestWithContext`），并对 `onData` 做 nil 判断。
6. **DO** 对需要读取工作区文件的新工具使用 `os.OpenRoot`（参考 `tools/fs_root.go`），确保防符号链接逃逸。
7. **DO** 开启 `ag.AsyncMemory = true` 后在优雅退出或测试断言前调用 `ag.WaitMemory()`。
8. **DON'T** 将 ANSI 终端转义码（如 `lipgloss` 渲染结果）作为 `ToolResultPart.Content` 返回给模型；展示样式留给宿主 UI 层。
9. **DON'T** 在 `prompts` 渲染失败路径依赖 `LoadString`（会 panic），请使用 `RenderString`。
10. **DO** 修改 `wheels/ai` 后运行完整验收命令：
    ```bash
    cd wheels && go test -count=1 -race ./ai/... && go test -count=1 -race -tags=sqlsession ./ai/session/... && go vet ./ai/...
    ```
