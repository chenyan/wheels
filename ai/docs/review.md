# `wheels/ai` 包代码审查与改进建议报告

> **审查范围**：`wheels/ai` 全量代码（共 8 个子包，约 8,814 行 Go 代码），并结合下游消费方（`agx`、`tools/llm`、`tools/dlm`）做端到端核验。
> **Go 版本**：`go 1.26`（`wheels/go.mod`）
> **基线检查**：`go test -race ./ai/...`、`go vet ./ai/...`

---

## 一、现状总览与基线评估

### 1.1 模块构成

| 子包 | 职责 | 代码量（含测试） | 测试状态（Phase 1–4 全部完成后） |
|------|------|------------------|----------------------------------|
| `ai` | 核心模型抽象（`Provider`、`Gen`、`ModelMessage`、`ThinkingPart`、`CacheControl`、`StreamReader`、`LLM/LLM2`、UTF-8 截断） | ~560 行 | PASS（覆盖 `Prepare`、`SanitizeToolName`、`LLM2`、UTF-8 截断） |
| `ai/providers` | Provider 工厂（`ProviderOptions`、本地无 Key、脱敏 Debug 日志）、`RetryProvider` 重试中间件 | ~500 行 | PASS（已补 `provider_test.go` 覆盖本地无 Key、脱敏日志与重试策略） |
| `ai/providers/anthropic` | Anthropic Messages API 适配（非流式/流式、Extended Thinking、Prompt Caching、Base64 图片） | ~800 行 | PASS（覆盖 `convert_test.go`、`stream_test.go`） |
| `ai/providers/openai` | OpenAI Chat Completions & Images API 适配（流式 `Usage` 尾包、`ReasoningEffort`、缓存/推理 Token） | ~770 行 | PASS（覆盖 `convert_test.go`、`stream_test.go`） |
| `ai/prompts` | `text/template` + `IncludeRoot` 受限 `include` 加载器、YAML/TOML Frontmatter 解析 | ~290 行 | PASS（覆盖 `RenderString`/`IncludeRoot`/CRLF 单测） |
| `ai/session` | 会话模型、消息编解码（含 `ThinkingPart`/`CacheControl`）、`FileStore`（JSONL）、`SQLStore` | ~1,650 行 | PASS（含 `-tags=sqlsession`，覆盖大行/权限/深拷贝/排序/Thinking 往返） |
| `ai/agents` | `Agent` 运行循环、HITL 标记、自动压缩、SubAgent 委派、异步记忆与 Dream、可扩展上下文窗口注册表 | ~2,060 行 | PASS（覆盖 `agent_loop_test.go`、`compact_test.go` 等） |
| `ai/agents/skills` | Progressive Disclosure Skill 加载与解析 | ~400 行 | PASS（覆盖绝对路径与确定性排序） |
| `ai/agents/memory` | 工作区记忆目录、安全路径校验、截断、扫描、原子跨平台 Dream 锁与合并 | ~1,620 行 | PASS（含 `GOOS=windows` 交叉编译通过与原子锁测试） |
| `ai/agents/tools` | 实例化 `Toolbox`、`os.Root` 沙箱文件工具、`grep`/`bash`/`ssh_bash`/`todo`/`tui_input`/`web_fetch`/`task` | ~3,600 行 | PASS（覆盖并发隔离/取消/符号链接/`grep`/`edit`/`todo`/`tui_input`/`ssh`/`web_fetch`） |

### 1.2 基线检查结果

- `go vet ./ai/...`：通过，无告警。
- `go test -count=1 -race ./ai/...`（全 10 个子包全部含单测且全绿，含 `-tags=sqlsession`）、`GOOS=windows GOARCH=amd64 go build ./ai/agents/memory/...` 与下游 `agx` / `tools/llm` / `tools/dlm`：**全部通过（Phase 1–4 全部落地完成）**。

### 1.3 设计亮点

在展开问题之前，先肯定当前实现中值得保留的设计：
- **核心抽象克制清晰**：`ai.Provider` 通过 `TextGenerator` / `TextStreamer` / `ImageGenerator` 组合，`ContentPart` 用 sealed interface（`isPart()`）保持类型安全。
- **记忆子系统设计成熟**：`agents/memory` 的双阶段注入（`InjectSplit` 保 Prompt Cache）、`TruncateEntrypointContent` 行/字节双阈值保护、以及 `security.go` 对 dangling symlink / `ELOOP` 的防御思路很扎实。
- **持久化演进意识**：`session` 引入了 `CurrentSchemaVersion`、JSONL 追加写、以及旧版 `.json` 兼容回退。
- **进程组超时清理**：`tools/bash.go` 使用 `Setpgid: true` 配合 `SIGINT` → `GracefulKillWait` → `SIGKILL` 清理整组子进程，避免了孤儿进程残留。

---

## 二、问题清单与改进建议（按优先级排序）

### P0：阻断性 Bug、安全漏洞与现存红测（✅ Phase 1 已全部修复）

#### 1. ✅ [已修复] `RunLoop` 用 `RoleUser` 存工具结果，导致 OpenAI 工具调用彻底失效 & `agx` 回放丢失结果
- **位置**：
  - `wheels/ai/agents/agent.go:565`
  - `wheels/ai/providers/openai/convert.go:161-162`
  - `wheels/ai/providers/anthropic/convert.go:123-148`
  - 下游影响：`agx/ui/session_display.go:74-85`
- **问题分析**：
  - `Agent.RunLoop` 执行完工具后，将 `toolParts` 追加为 `ai.ModelMessage{Role: ai.RoleUser, Parts: toolParts}`。
  - `openai/convert.go:161-162` 明确拒绝 `RoleUser` 中包含 `ToolResultPart`：返回错误 `openai: ToolResultPart must use role tool, not user`。**这意味着所有基于 OpenAI 协议的模型在 `RunLoop` 中只要触发一次工具调用就会直接失败。**
  - 下游 `agx/ui/session_display.go:83-84` 同样只在 `case ai.RoleTool:` 时渲染工具结果，`RoleUser` 仅提取 `TextPart`，导致历史会话回放时所有工具执行结果被静默跳过。
  - 另一方面，`anthropic/convert.go:125-133` 的 `case ai.RoleTool:` 调用了 `toolResultFromParts(msgs[i].Parts)`，该函数遇到**第一个** `ToolResultPart` 就直接返回，如果单条 `RoleTool` 消息里包含多个并行工具调用结果，**其余结果会被静默丢弃**。
- **修复状态（已完成）**：
  - `agents/agent.go` 已改为写入 `Role: ai.RoleTool`；
  - `providers/anthropic/convert.go` 已改为 `toolResultsFromParts` 遍历并保留同一 `RoleTool` 及连续 `RoleTool` 中的所有 `ToolResultPart`；
  - 已补充 `providers/anthropic/convert_test.go`、`providers/openai/convert_test.go` 与 `agents/agent_loop_test.go`。

#### 2. ✅ [已修复] `DiffApply` 缺少路径越界校验（高危漏洞）且泄漏文件句柄
- **位置**：`wheels/ai/agents/tools/diff_apply.go:38-61`
- **问题分析**：
  - 与 `read_file`/`write_file`/`edit_file` 不同，`DiffApply` 直接对入参执行 `os.Open(diffApplyInput.Path)` 和 `os.WriteFile(diffApplyInput.Path, ...)`，**完全未调用 `files.SafePath(..., Workdir)`**，也没有处理相对路径与 `Workdir` 的关系。
  - LLM 或恶意 Prompt 注入可传入 `../../.ssh/authorized_keys` 或绝对路径，读写工作区外任意文件。
  - 第 46 行 `src, err := os.Open(...)` 从未 `Close()`，存在 FD 泄漏；在 Windows 上还会阻止后续写回。
  - 第 38 行 `if len(files) != 1` 在 `len(files) == 0` 时也报 `"diff contains multiple files"`，错误信息误导。
- **修复状态（已完成）**：
  - 已接入 `files.SafePath(diffApplyInput.Path, Workdir)` 拦截越界路径，并在写回前显式关闭 `src`、保留原文件权限；
  - 已区分 `len(patchFiles) == 0` 与 `> 1` 的错误提示，对 `onData` 做 nil 保护，并补充 `diff_apply_test.go`（后续 Phase 3 随全部文件工具统一升级至 `os.OpenRoot`）。

#### 3. ✅ [已修复] `Bash` 与 `SSHBash` 输出超限时停止读取 Pipe 导致子进程死锁/卡死
- **位置**：
  - `wheels/ai/agents/tools/bash.go:185-207, 210-263`
  - `wheels/ai/agents/tools/ssh_bash.go:424-461`
- **问题分析**：
  - 当命令输出超过 `MaxOutputBytes`（默认 512KB）时，`limitWriter.Write` 返回 `errMaxOutput`，导致 `streamPipe` 直接 `return` 并**停止从 `stdoutPipe`/`stderrPipe` 读取**。
  - 随后两个读协程结束、`waitDone` 关闭，进入第 199 行 `cmd.Wait()`（此时已脱离 `select` 的超时监控逻辑）。
  - 在 Unix 下，读端未关闭且不再读取时，子进程写满内核 64KB Pipe 缓冲区即永久阻塞于 `write()`；在 SSH 下远端 channel 窗口耗尽同样阻塞。最终命令被迫卡满整个超时周期（默认 300 秒，最长可达 24 小时）才被强杀。
- **修复状态（已完成）**：
  - 已重构 `limitWriter`（`WriteChunk` + 始终返回 `len(p), nil` 的 `Write`）与 `streamPipe`，截断后继续排空 stdout/stderr 且不再重复回调 `onData`，同时将 `wg.Wait() + cmd.Wait()` 纳入超时 `select` 监控；
  - 已在 `bash_test.go` 补充 `TestBash_LargeOutputDoesNotDeadlock` 验证 256KB 输出在 4KB 上限下快速结束无卡死。

#### 4. ✅ [已修复] `session.FileStore` 存在路径穿越/Glob 注入、元数据更新丢失与压缩后数据损坏
- **位置**：`wheels/ai/session/file_store.go:24-54, 216-261`、`wheels/ai/session/session.go:100-105`
- **问题分析**：
  1. **路径穿越 & Glob 注入**：`Session.Validate()` 仅检查 `s.ID == ""`，未限制 `ID` 字符集。若 `id` 含 `../`、`/`、`*`、`?`、`[`，则 `filepath.Join(f.Dir, id+".jsonl")` 与 `filepath.Glob(filepath.Join(f.Dir, "*_"+id+".jsonl"))` 会越界或误匹配多个文件。
  2. **元数据更新静默丢失**：`appendNewMessages`（216–261 行）只在 `existing > len(msgs)` 时重写文件；当 `existing == len(msgs)` 时直接 `return nil`，当 `len(msgs) > existing` 时只追加消息行，**从不更新首行 `meta`**。因此会话创建后修改 `Title`、`UID`、`AgentName`、`Workdir` 均无法落盘。
  3. **压缩后追加导致 JSONL 损坏**：`appendNewMessages` 仅比较 `len(existingMsgs)` 与 `len(msgs)`。若对话经过 `AutoCompact` 替换了前缀消息，随后又新增了足够多消息使得 `len(msgs) >= existing`，`FileStore` 会误以为前缀一致而直接把新消息追加到未压缩的旧文件尾部，造成**历史消息严重错乱/损坏**。
- **修复状态（已完成）**：
  - 已新增 `session.ValidateID`（正则 `^[A-Za-z0-9_-]{1,128}$`），并在 `Session.Validate` 与 `FileStore.Load/Delete` 入口统一校验；
  - `FileStore.appendNewMessages` 现检测元数据变更、长度收缩以及 `messagesPrefixEqual` 前缀一致性，任一变化均触发原子全量重写；
  - 已在 `file_store_test.go` 补充非法 ID、元数据修改、压缩后增长重写三个回归单测。

#### 5. ✅ [已修复] `Glob` 省略 `path` 时忽略 `tools.Workdir` 扫描进程 CWD
- **位置**：`wheels/ai/agents/tools/glob.go:64-72, 102`
- **问题分析**：
  - 当调用方未传 `in.Path` 时，第 64 行硬编码 `root := "."` 而非 `filepath.Clean(Workdir)`。
  - 这导致工具在 `Workdir != "."` 时完全脱离工作目录；更严重的是 `memory_dream.go` 试图通过 `tools.Workdir = memRoot` 限制 Dream Agent 只读记忆目录，但模型调用 `glob({"pattern": "*.md"})` 时仍会扫描整个进程工作目录！
  - 此外，第 102 行 `filepath.Rel(Workdir, absPath)` 当 `Workdir` 为绝对路径而 `root` 为相对路径 `"."` 时必然报错回退。
  - `doublestar.Glob` 无忽略规则（`.git`、`node_modules`）且全量加载所有匹配项到内存后再截断到 100 条，在大仓库中易产生显著延迟与内存峰值。
- **修复状态（已完成核心修复）**：
  - 已改为基于 `filepath.Abs(Workdir)` 定位默认根目录与 `filepath.Rel` 计算，并保护 `onData != nil`，补充 `glob_test.go`；（忽略规则与流式遍历留待后续 Phase 优化）。

#### 6. ✅ [已修复] `WebFetch` 存在 Nil Panic、SSRF 漏洞及后缀解析错误
- **位置**：`wheels/ai/agents/tools/web_fetch.go:34-63`
- **问题分析**：
  - **Nil Pointer Panic**：`Fetcher` 默认为 `nil`（需显式调 `InitWebFetch`），但 `WebFetchToolDef` 已注册在 `PresetTools` 中。若宿主未初始化即命中非 API 路径，第 62 行直接 panic。
  - **SSRF 风险**：未校验 URL scheme（未限制仅允许 `http`/`https`），也未阻断回环/私网/链路本地地址（`127.0.0.1`、`::1`、`10.0.0.0/8`、`169.254.169.254` 云元数据接口等），且 `reqs.Get(url)` 无响应体大小上限与上下文超时。
  - **后缀解析 Bug**：第 51 行 `strings.Split(url_, ".")[len(...)-1]` 对整条 URL 拆分，遇到带查询参数（如 `https://example.com/a.json?v=1`）或无扩展名域名（如 `https://a.md`）时会误判，应解析 `path.Ext(u.Path)`。
- **修复状态（已完成）**：
  - 已实现 `validateFetchURL` + `newSafeHTTPClient`（校验 `http`/`https` scheme、阻断回环/私网/链路本地/CGNAT/IPv4-mapped IPv6/元数据地址，在 `net.Dialer.Control` 与 `CheckRedirect` 双层防 DNS Rebinding 与跳转绕过）；
  - `Fetcher == nil` 时安全降级到带 `WebFetchTimeout` 与 `WebFetchMaxBytes`（默认 2MiB）限制的 HTTP 抓取；修正扩展名解析为 `path.Ext(u.Path)`；补充 `web_fetch_test.go`。

#### 7. ✅ [已修复] `Bash` 的 `@env:VAR` 机制允许模型任意窃取进程环境变量
- **位置**：`wheels/ai/agents/tools/bash.go:79-97`
- **问题分析**：
  - `resolveStdin` 允许工具入参 `stdin: "@env:ANY_VAR"` 从进程环境读取任意变量送入命令标准输入。
  - 模型（或被 Prompt 注入后）只需执行 `{"command": "cat", "stdin": "@env:OPENAI_API_KEY"}` 即可将任意密钥明文回显到工具输出中。
- **修复状态（已完成）**：
  - 已新增 `AllowedStdinEnvVars` 白名单（默认空），未授权的 `@env:VAR` 一律拒绝；
  - 已新增 `StripSensitiveEnv`（默认 `true`），在未显式指定 `cmd.Env` 时自动过滤子进程环境中的常见 API Key / Secret / Token / Password 变量，并在 `bash_test.go` 补充回归测试。

#### 8. ✅ [已修复] 两个现存单元测试失败
1. **`StripHitlMarkers` 未清理前导换行**（`wheels/ai/agents/hitl_marker.go:29-35`）：
   - 已修复为 `strings.TrimRight(..., " \t\r\n")` 与 `strings.TrimLeft(..., " \t\r\n")`，`TestStripHitlMarkers` 通过。
2. **`skills.Loader.Load` 对绝对路径错误拼接 CWD**（`wheels/ai/agents/skills/loader.go:68, 75, 125-130`）：
   - 已修复绝对路径判断逻辑并统一使用解析后的 `dir`（同时兼容软链接目录与跳过权限受限的外部目录），并将 `TestLoadExternalSkills` 改造为隔离 `HOME` 的可复现单测，测试全部通过。

---

### P1：核心正确性、协议一致性与可靠性问题（✅ Phase 2–3 已全部修复）

#### 9. ✅ [已修复] `OpenAI` 流式调用永远丢失 `Usage` 且存在多处边界缺陷
- **位置**：`wheels/ai/providers/openai/stream.go`、`convert.go`、`generate.go`、`image.go`、`client.go`
- **问题分析**：
  1. **流式 `Usage` 恒为 0**：OpenAI Chat Completions 流式接口默认不返回 `usage`，必须在请求中设置 `StreamOptions: {IncludeUsage: true}`。
  2. **提前终结丢失尾包**：OpenAI 在 `FinishReason != ""` 之后单独发送 `Choices == []` 且带 `Usage` 的尾包；旧实现提前发 `StreamKindFinish` 跳过了尾包。
  3. **Nil Pointer Panic / 乱序 / 空参数**：空 `Choices` 时 `Generate` 返回 `(nil, nil)` 且流式可能解引用 nil；`StreamKindToolCallEnd` 遍历 map 顺序随机；`ToolName` 未做 `SanitizeToolName`；空 `Arguments` 未默认 `"{}"`；`GenerateImage` 未检查 `req == nil`。
- **修复状态（已完成）**：
  - `openai.Client.Stream` 默认附带 `StreamOptions.IncludeUsage = true`（支持通过 `DisableStreamUsage` 关闭以兼容老代理）；
  - 重构 `streamReader` 尾包状态机：收到 `FinishReason` 先按排序后的 `idx` 发射 `StreamKindToolCallEnd`，继续消费尾包 `Usage` 后统一发一次 `StreamKindFinish`；
  - `Generate` 空 `Choices` 返回明确错误，`GenerateImage` 判空 `req`，空工具参数默认 `"{}"`，`ToolCallStart` 对 `ToolName` 做 `SanitizeToolName`；已补 `openai/stream_test.go`。

#### 10. ✅ [已修复] `StreamReader` 缺少 `Close()`，存在 HTTP 连接泄漏与错误状态不一致
- **位置**：`wheels/ai/api.go`、`providers/anthropic/stream.go`、`providers/openai/stream.go`、`agents/agent.go`
- **修复状态（已完成）**：
  - `ai.StreamReader` 已新增 `Close() error`，`Agent.PostStreaming` 与 `ai.LLM2` 均已 `defer reader.Close()`；
  - Anthropic 与 OpenAI 的 `streamReader` 在 `Close()`、`ctx.Done()`、流错误、`Accumulate` 失败、正常结束路径下均幂等关闭底层 `ssestream.Stream`；
  - Anthropic `Accumulate` 失败时已置 `r.finished = true`，且 `ToolCallStart` 已做 `ai.SanitizeToolName`；已补 `anthropic/stream_test.go`。

#### 11. ✅ [已修复] `DefaultCompactor` 与 `MaxToolCalls` 可能破坏 `tool_use` / `tool_result` 配对不变量
- **位置**：`wheels/ai/agents/compact.go`、`wheels/ai/agents/agent.go`
- **修复状态（已完成）**：
  - `DefaultCompactor` 新增 `safeCompactPivot`（绝不切在 `assistant(tool_call)` 与 `RoleTool` 之间）、`RoleUser` 衔接桥接消息、`MaxSourceChars` 摘要源文预算保护、压缩 token 累计至 `TotalInputTokens`/`TotalOutputTokens`、`sync.Mutex` 与 `Reset()`（`ResetHistory` 自动调用）；
  - `RunLoop` 命中 `MaxToolCalls` 时对同轮剩余 `ToolCallPart` 补写 `IsError: true` 的 `ToolResultPart` 并整体写入 `RoleTool`，确保历史配对不变量始终成立；已补 `agents/compact_test.go`。

#### 12. ✅ [已修复] `ai.LLM2` 流式正常结束返回 `io.EOF` 且漏处理错误事件
- **位置**：`wheels/ai/shortcuts.go`
- **修复状态（已完成）**：
  - `LLM2` 流式遇 `io.EOF` 返回 `nil`，遇 `StreamKindError` 返回 `event.Err`，对 `onText` 判空并 `defer reader.Close()`；已补 `ai/shortcuts_test.go`。

#### 13. ✅ [已修复] 多处按字节切片截断字符串，破坏中文等多字节 UTF-8 编码
- **位置**：`wheels/ai/text.go`、`agents/agent.go`、`agents/compact.go`、`agents/memory_extract.go`、`agents/memory/dream_runner.go`、`agents/memory/truncate.go`
- **修复状态（已完成）**：
  - 在 `package ai` 新增 `TruncateRunes`、`TruncateTailRunes`、`TruncateBytesUTF8`、`TruncateTailBytesUTF8`；
  - 全面替换 `MaxToolResultChars`、`CompactToolResult`、`autoMemoryConversationMaxChars`、`TruncateEntrypointContent` 单长行截断，并在 `dream_runner.go` 新增 `capIndexLine` 保护 UTF-8 与 `](path)` 链接完整性；已补全对应单测。

#### 14. ✅ [已修复] `SQLStore` 使用可变长 `RFC3339Nano` 字符串排序存在顺序 Bug
- **位置**：`wheels/ai/session/sql_store.go`
- **修复状态（已完成）**：
  - 改为固定宽度 9 位纳秒 UTC 格式 `"2006-01-02T15:04:05.000000000Z"` 存储，读取时兼容旧 `RFC3339Nano`/`RFC3339` 行，并在 `Load`/`Delete` 增加 `ValidateID` 校验；已补 `TestSQLStore_ListOrderingWholeVsFractionalSecond`（`-tags=sqlsession` 通过）。

#### 15. ✅ [已修复] `SyncMemoryFromWorkdirWithConfig` 在 `InjectCombined` 模式静默关闭自动提取与 Dream
- **位置**：`wheels/ai/agents/agent.go:272-289`
- **修复状态（已完成）**：已将 `a.memoryWorkdir = workdir` 提前至 `InjectCombined` 分支之前，并补单测覆盖。

#### 16. ✅ [已修复] 自动记忆提取与 Dream 存在数据污染与同步阻塞
- **位置**：`wheels/ai/agents/agent.go`、`memory_extract.go`、`memory_dream.go`、`memory/dream_runner.go`
- **修复状态（已完成）**：
  - `RunLoop` `defer` 现仅在 `runErr == nil && ctx.Err() == nil` 时触发，并支持通过 `Agent.AsyncMemory = true`（配 `MemoryAsyncTimeout` + `WaitMemory()` + 历史快照 + 串行锁）后台异步执行，不再阻塞交互主路径；
  - `memory_extract.go` 改用 `yaml.Marshal(memory.MemoryFrontmatter{...})` 序列化 frontmatter，并引入增量消息游标 `lastExtractedMsgCount` 避免重复分析未变历史；
  - `dream_runner.go` 改用内部 `truncateEntrypointBody` 落盘，不再将面向模型的 `> WARNING:` 写回磁盘上的 `MEMORY.md`；
  - `memory_dream.go` 修复 `MaxOutputTokens == 0` 上限计算，并改用独立 `tools.Toolbox` 彻底移除 `dreamToolsMu` 全局变量切换。

#### 17. ✅ [已修复] `Anthropic` 消息转换未合并连续同角色消息且不支持 Base64 图片
- **位置**：`wheels/ai/providers/anthropic/convert.go`、`client.go`、`generate.go`、`stream.go`
- **修复状态（已完成）**：
  - `messagesToAnthropic` 已自动合并连续相同角色（`user`+`user`、`assistant`+`assistant`、`tool`+`user`）；
  - `ImagePart` 支持识别 `data:<mime>;base64,<data>` 转为 `Base64ImageSourceParam`；
  - `anthropic.Client` 新增可配置 `DefaultMaxTokens` 字段；已补 `anthropic/convert_test.go`。

---

### P2：架构解耦、并发安全与工具质量（✅ Phase 3 已全部完成）

#### 18. ✅ [已修复] `tools.Tool.Function` 接入 `context.Context`
- **位置**：`wheels/ai/agents/tools/definition.go`、`agents/agent.go`、`agx/ui/bridge.go`、`agx/ui/main_win.go`
- **修复状态（已完成）**：
  - 定义 `tools.ToolFunc = func(ctx context.Context, input json.RawMessage, onData func(data string)) (string, error)` 并升级全部内置工具与 `Agent.ExecTool(ctx, ...)`；
  - 下游 `agx/ui.HostBridge.Ask` / `AskHitlFallback` 同步接入 `ctx` 监听 `<-ctx.Done()`；`Bash` 取消测试验证在 200ms 超时后迅速终止子进程。

#### 19. ✅ [已修复] 引入 `tools.Toolbox` 消除全局状态依赖
- **位置**：`wheels/ai/agents/tools/toolbox.go`、`agents/memory_dream.go`
- **修复状态（已完成）**：
  - 新增 `tools.ToolboxConfig` / `tools.NewToolbox` 持有实例级 `Workdir`、`Todos`、`Sandbox`、`Fetcher`、`InputHandler`、`SSHManager` 及超时/输出上限配置；顶层包函数通过 `defaultToolbox()` 保持向后兼容；
  - `memory_dream.go` 已彻底删除 `dreamToolsMu` 与全局 `tools.Workdir = memRoot` 切换，改为绑定独立 `Toolbox`；并发 `-race` 隔离单测通过。

#### 20. ✅ [已修复] `tools` 解耦终端 UI 与厂商 SDK
- **位置**：`wheels/ai/agents/tools/todo.go`、`tui_input.go`、`definition.go`
- **修复状态（已完成）**：
  - `definition.go` 已删除未使用的 `anthropic-sdk-go` 依赖与 `toolParam` 字段；
  - `TodoList` 已加 `sync.RWMutex`、修复 `len > maxItems` off-by-one，`Update` 改回纯文本 `Render()`（不再将 ANSI 转义码送进模型上下文），保留 `RenderTUI()` 供 TUI 宿主按需使用；
  - `tui_input.go` 抽象出可注入的 `InputHandler`（支持在 `Toolbox` 与 `DefaultInputHandler` 覆盖），解耦 `huh`。

#### 21. ✅ [已修复] 基于 `os.OpenRoot` 升级文件工具并补齐 `grep` / `task`
- **位置**：`tools/fs_root.go`、`read_file.go`、`write_file.go`、`edit_file.go`、`diff_apply.go`、`glob.go`、`grep.go`、`task.go`、`web_search.go`、`skill.go`、`agents/agent.go`
- **修复状态（已完成）**：
  - 全量文件工具统一升级至 Go `os.OpenRoot` + `writeRootFileAtomic`（内核级防符号链接逃逸、自动建父目录、保留文件权限、原子替换）；
  - `ReadFile` 改用 `bufio.Reader` 突破 64KB 单行限制；`WriteFile` 允许空内容；`EditFile` 默认要求唯一匹配并新增 `replace_all` 参数、新建文件统一返回 `"Ok"`；`Glob` 跳过 `.git`/`node_modules` 并响应 `ctx`；
  - 完整实现 `grep` 工具并注册到 `PresetTools`；实现 `Agent.AddSubAgent`、`GetSubAgentDescriptions`、`TaskToolDef` 与 `tools.GenerateTaskToolDefWithRunner`；修复 `web_search` 默认条数 `n` 与 `skill` 找不到时返回 `error`；统一 `emitData` 保护 `onData != nil`。

#### 22. ✅ [已修复] `SSHBash` 锁粒度优化、端口纳入索引与延迟加载认证
- **位置**：`wheels/ai/agents/tools/ssh_bash.go`
- **修复状态（已完成）**：
  - `SSHClient.Bash` 拆出短锁 `openSession`，拿到 `*ssh.Session` 后即释放 `c.mu`，不再阻塞并发多路复用与 `Close()`/`CloseAll()`；
  - `sshManagerClientKey` 改为 `host:port:username`，`AddClient` 覆盖配置时主动关闭旧连接；私钥与 `known_hosts` 仅在拨号时加载；拨号与命令执行全程透传 `ctx` 并在取消时发 `ssh.SIGTERM`。

#### 23. ✅ [已修复] `prompts` 非 Panic 渲染、目录受限 `include` 与严格 Frontmatter 解析
- **位置**：`wheels/ai/prompts/loader.go`、`docparse.go`、`agents/agent.go`
- **修复状态（已完成）**：
  - 新增返回 `error` 的 `RenderString` 与带 `IncludeRoot`（基于 `os.OpenRoot` 防越界）的 `RenderStringWithOptions`；`agents.newFromLoadedSpec` 已切换至 `RenderString`；
  - `ParseDoc` 规范化 `\r\n` 并逐行精确匹配 `---` 边界，补充单测覆盖。

#### 24. ✅ [已修复] Prompt Cache 失效风险与 `session` 存储健壮性细节
- **位置**：
  - `wheels/ai/agents/skills/loader.go`、`skill.go`
  - `wheels/ai/session/file_store.go`、`session.go`、`codec.go`
- **修复状态（已完成）**：
  - `skills/loader.go` 的 `List()` / `GetDescriptions()` 已按名称排序，`skills/skill.go` 资源列举已按固定顺序遍历，保证 Prompt 稳定；
  - `FileStore` 改用 `bufio.Reader.ReadBytes('\n')` 消除 4MB 行上限、增加实例互斥锁、目录/文件收紧为 `0o700`/`0o600`、`List()` 对 `.jsonl`/`.json` 去重并响应 `ctx.Err()`；
  - `Session.Messages()` / `SetMessages()` / `Fork()` 改为深拷贝 `Parts` 与 `ToolCallPart.Arguments`；
  - `codec.go` 空工具参数反序列化默认改为 `"{}"` 而非 `"null"`；上述各项均已补齐单测。

---

### P3：能力演进、可观测性与工程规范（✅ Phase 4 已全部完成）

#### 25. ✅ [已实现] 现代 LLM 核心能力字段与 Provider 可配置性
- **位置**：`wheels/ai/api.go`、`session/codec.go`、`providers/anthropic/`、`providers/openai/`、`providers/provider.go`、`providers/retry.go`、`agents/agent.go`
- **实现状态（已完成）**：
  1. **扩展 `Usage` 并跨 Provider 归一化**：新增 `CacheCreationInputTokens`、`CacheReadInputTokens`、`ReasoningTokens`；统一 `PromptTokens` 为总输入 Token（Anthropic 自动加总缓存写入/读取 Token，OpenAI 对齐 `PromptTokensDetails.CachedTokens` 与 `CompletionTokensDetails.ReasoningTokens`），`Agent` 同步累计统计；
  2. **支持 `ThinkingPart` & `StreamKindThinkingDelta`**：Anthropic 双向编解码 `ThinkingBlock` / `RedactedThinkingBlock`（含 `Signature` 保真）及 `ThinkingDelta` 流式推送；OpenAI 对历史中 Anthropic `ThinkingPart` 自动跳过实现跨 Provider 会话迁移；`session/codec.go` 完整支持 JSONL/SQL 持久化往返；`LoopOptions.OnThinkingDelta` 暴露给宿主；
  3. **Prompt Cache & 推理配置**：`Gen` 新增 `CacheSystem`、`CacheTools`、`ThinkingBudget`、`ReasoningEffort`，`ModelMessage` 新增 `CacheControl`；
  4. **Provider 工厂与重试中间件**：新增 `NewProviderWithOptions(ProviderOptions)`（支持 `AllowEmptyAPIKey` 及自动识别 `localhost`/`127.0.0.1`/`::1` 本地无 Key 端点、自定义 `HTTPClient`、`DebugWriter`、`Retry`），新增 `WithRetry` 指数退避 + 抖动重试中间件（自动识别 429/5xx/529/网络超时与 `Retry-After`，不重试 4xx/取消）。

#### 26. ✅ [已修复] `dream_lock.go` 跨平台兼容性与锁原子性
- **位置**：`wheels/ai/agents/memory/dream_lock.go`、`dream_proc_unix.go`、`dream_proc_windows.go`、`dream_runner.go`
- **修复状态（已完成）**：
  - `TryAcquireConsolidationLock` 改用 `os.O_CREATE|os.O_EXCL` 原子创建活动锁文件 `.consolidate-lock.active`（含过期锁回收）；
  - 新增 `ReleaseConsolidationLock` 在合并完成后清理活动锁并更新完成时间戳（修复 `MinHours < 1h` 自锁问题）；
  - 进程存活检测按 `//go:build !windows` 与 `//go:build windows` 拆分，已验证 `GOOS=windows GOARCH=amd64 go build` 通过；移除手写 `strconvItoa` 改用标准库 `strconv.Itoa`。

#### 27. ✅ [已修复] 日志、可观测性与工具杂项清理
- ✅ **`agents/agent.go`**：`Logger.Debug("exec tool", ...)` 参数错位与函数指针打印已修正。
- ✅ **`providers/provider.go`**：`VerboseLog` 默认输出改为 `os.Stderr`；新增 `redactingDebugTransport` 自动对 `Authorization`、`x-api-key`、`api-key`、`Cookie` 等敏感 Header 脱敏并支持注入自定义 `DebugWriter`；错误前缀统一为 `"providers: ..."`。
- ✅ **`tools/bash.go`**：`IsCommandExists` 已改用标准库 `exec.LookPath(cmd)`。
- ✅ **`agents/agent.go`**：`inferModelContextSize` 已升级为规则表驱动（更新 `gpt-4.1`/`gemini-2` 1M、`o1`/`o3`/`o4` 200K 等）并提供 `RegisterModelContextSize` 允许外部注册/覆盖。

---

## 三、架构级改进蓝图

结合 `wheels/ai` 作为可复用 Go 基础库的定位，建议做以下 4 项核心架构演进：

### 3.1 引入 `Toolbox` 与带 `context.Context` 的工具签名
消除所有包级可变全局变量（`Workdir`、`Todos`、`Fetcher`、`DefaultBashSandbox`），让每个 `Agent`（包括 SubAgent 与 Dream Agent）拥有完全隔离的运行时环境：

```go
type ToolFunc func(ctx context.Context, input json.RawMessage, onData func(data string)) (string, error)

type ToolboxConfig struct {
    Workdir         string        // 内部转换为 os.Root 做强沙箱约束
    BashTimeout     time.Duration
    MaxOutputBytes  int
    Sandbox         BashSandbox
    Fetcher         webfetch.Fetcher
    AllowedEnvVars  []string      // @env: 白名单，默认空
    InputHandler    InputHandler  // 可选 HITL 交互回调，解耦 huh
    SSHManager      *SSHManager
}

type Toolbox struct { /* 持有实例级状态：root *os.Root, todos *TodoList, ... */ }
func NewToolbox(cfg ToolboxConfig) (*Toolbox, error)
func (tb *Toolbox) PresetTools() map[string]Tool
```

### 3.2 统一内核级路径沙箱（Go 1.24+ `os.OpenRoot`）
当前 `wheels/files.SafePath` 缺乏符号链接检查，`agents/memory/security.go` 手写了 200 行 `evalDeepestExisting` 仍有 TOCTOU 窗口。项目已采用 **Go 1.26**，建议：
- 文件工具（`read_file`、`write_file`、`edit_file`、`diff_apply`、`glob`）与 `memory` 模块统一基于 `os.OpenRoot` 封装文件读写，由操作系统内核保证不可通过 `..` 或符号链接逃逸目录。

### 3.3 生命周期钩子与异步记忆管线
将 `RunLoop` 中的 `maybeExtractSessionMemory` 和 `maybeAutoDream` 从硬编码的同步 `defer` 抽离为显式生命周期钩子（如 `AfterTurn` / `OnSessionEnd`），默认异步执行（带独立超时、并发限流与增量消息游标），避免阻塞用户交互且便于宿主（如 `agx`）在状态栏展示后台整理进度。

### 3.4 规范 `ai` 协议层与流式契约
```go
type StreamReader interface {
    Next(ctx context.Context) (StreamEvent, error)
    Close() error
}
```
统一两条不变量并纳入 Provider 契约测试（Contract Test Suite）：
1. 工具调用结果**始终**使用 `ai.RoleTool`；Anthropic 适配器负责在出站时合并相邻 `RoleTool` 为 Anthropic `user` 消息，OpenAI 适配器展开为多条 `tool` 消息。
2. 流式与非流式输出保持**强一致**：均返回完整 `GenOut`（含非零 `Usage`、经过 `SanitizeToolName` 的 `ToolCallPart`、正确的 `FinishReason`），且异常或提前 `Close()` 不泄漏连接。

---

## 四、分阶段实施路线图

| 阶段 | 目标 | 核心事项 | 验收标准 |
|------|------|----------|----------|
| **Phase 1：止血与安全**（✅ 已完成） | 修复所有阻断性 Bug、安全漏洞与红测 | 1. ✅ 修 `RunLoop` `RoleTool` + Anthropic 多 `ToolResultPart`<br>2. ✅ 修 `DiffApply` 路径校验与 FD 泄漏、`Glob` 默认 `Workdir`<br>3. ✅ 修 `Bash`/`SSHBash` `limitWriter` pipe 死锁<br>4. ✅ 修 `WebFetch` nil panic 与 SSRF 校验<br>5. ✅ 限制 `Bash` `@env:` 白名单并清理子进程敏感 env<br>6. ✅ 修 `TestStripHitlMarkers` 与 `skills.Loader.Load` 红测<br>7. ✅ 修 `FileStore` ID 校验、元数据更新与重写判断 | `go test -race ./ai/...`（含 `sqlsession`）、`go vet ./ai/...` 与 `agx` 全绿；已补齐多工具调用、大输出不卡死、越界/SSRF/ID 校验与压缩重写单测 |
| **Phase 2：稳定性与协议一致性**（✅ 已完成） | 补齐流式/压缩/编码/存储的边界正确性 | 1. ✅ `StreamReader` 增加 `Close()`；修复 OpenAI 流式 `Usage` 与尾包状态机及 Anthropic 合并/Base64<br>2. ✅ 修复 `DefaultCompactor` 安全切分点 & `MaxToolCalls` 孤立 `tool_use`<br>3. ✅ 全面替换字节截断为 UTF-8 安全截断；修 `ai.LLM2` `io.EOF`<br>4. ✅ 修 `SQLStore` 固定宽度时间戳、`FileStore` 无行长限制与 `0o600` 权限、`Session.Fork` 深拷贝、`codec` 空参数<br>5. ✅ 修 `InjectCombined` `memoryWorkdir`、`memory_extract` YAML 序列化、`dream_runner` 不写回 Warning<br>6. ✅ 排序 `skills` 输出保证 Prompt Cache 稳定 | `go test -count=1 -race ./ai/...`（含 `sqlsession`）、`go vet` 与 `agx` 全绿；已补齐 `shortcuts`/`providers/anthropic`/`providers/openai`/`compact`/`RunLoop`/`session`/`memory`/`skills` 核心单测 |
| **Phase 3：架构解耦**（✅ 已完成） | 消除全局状态，打通取消与多 Agent 并发 | 1. ✅ `Tool.Function` 接入 `context.Context`（含 `agx` `HostBridge` 取消）<br>2. ✅ 引入 `tools.Toolbox` 消除全局状态依赖，彻底移除 `dreamToolsMu` 临时切换<br>3. ✅ `TodoList.Update` 改回纯文本 `Render()`；`tui_input` 抽象 `InputHandler`；移除 `tools` 对 `anthropic-sdk-go` 的依赖<br>4. ✅ 基于 Go `os.OpenRoot` 升级文件工具安全沙箱；改进 `EditFile`/`ReadFile`/`WriteFile`/`Glob`<br>5. ✅ 补齐 `grep` 工具与 SubAgent `task` 实现；优化 `SSHBash` 锁粒度与端口索引<br>6. ✅ 异步化记忆提取与 Dream 调度，`prompts` 提供返回 `error` 且支持 `IncludeRoot` 的 `RenderString` | 多 `Toolbox` 并发与异步记忆 `-race` 零竞争；`Bash` 取消 <2s 生效；符号链接逃逸全拦截；`go test -count=1 -race ./ai/...` 与 `agx` 全绿 |
| **Phase 4：能力扩展**（✅ 已完成） | 对齐现代模型特性与生产可观测性 | 1. ✅ 支持 `ThinkingPart`/`StreamKindThinkingDelta`、`Usage` 缓存与推理 Token、`CacheControl`/`ThinkingBudget`/`ReasoningEffort`<br>2. ✅ 新增 `WithRetry` 指数退避重试中间件、`NewProviderWithOptions`（自定义 `HTTPClient`、本地无 Key 模型支持）<br>3. ✅ 敏感 Header 脱敏调试日志、stderr 日志隔离与可扩展 `RegisterModelContextSize`<br>4. ✅ 原子 `O_CREATE\|O_EXCL` 跨平台 `dream_lock` 实现 | 全 10 个子包单测在 `-count=1 -race` 下全绿，`GOOS=windows` 交叉编译通过，支持 Claude Extended Thinking / Prompt Caching 与本地 Ollama 无缝接入 |
