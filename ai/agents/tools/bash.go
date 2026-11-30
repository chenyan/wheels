package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/chenyan/wheels/ai/prompts"
)

const (
	// DefaultBashTimeout is used when BashInput.timeout_ms is omitted.
	DefaultBashTimeout = 300 * time.Second
	// MinBashTimeout is the lower bound for effective timeout (after clamping).
	MinBashTimeout = 100 * time.Millisecond
	// MaxBashTimeout is the upper bound for effective timeout (after clamping).
	MaxBashTimeout = 24 * time.Hour
)

var (
	// Timeout is the package default duration when the model omits timeout_ms.
	// It is applied before MinBashTimeout/MaxBashTimeout clamping.
	Timeout = DefaultBashTimeout

	// MaxOutputBytes caps merged stdout+stderr in memory (strings.Builder).
	// There is no spill-to-disk or image special-casing; hosts that need Claude-style
	// overflow files or token budgeting should wrap Bash() or post-process the string.
	MaxOutputBytes   = 512 * 1024 // 512KB; tail -f / long output truncated
	GracefulKillWait = 2 * time.Second

	// AllowedStdinEnvVars restricts which environment variables may be referenced via
	// BashInput.Stdin "@env:VAR". Empty by default to prevent secret exfiltration.
	AllowedStdinEnvVars = map[string]bool{}

	// StripSensitiveEnv strips common secret environment variables (API keys, tokens,
	// passwords) from bash child processes when true (default).
	StripSensitiveEnv = true
)

var BashToolDef = Tool{
	Name:        "bash",
	Description: "Run a bash command",
	InputSchema: GenerateSchema[BashInput](),
	Function:    Bash,
}

type BashInput struct {
	// Command is the shell command to run (e.g. "apt-get install -y foo").
	Command string `json:"command" jsonschema_description:"The command to run."`
	// Stdin is optional input fed to the command. Use "y\n" for confirmations.
	// For passwords, use "@env:VAR" (e.g. "@env:SUDO_PASSWORD"); the user must set VAR in the process environment. Prefer sudo -S for sudo.
	Stdin string `json:"stdin,omitempty" jsonschema_description:"Optional stdin: literal string, or \"@env:VAR\" to use the value of environment variable VAR (for passwords; append newline automatically)."`
	// TimeoutMS overrides the package default Timeout when set (milliseconds).
	TimeoutMS *int `json:"timeout_ms,omitempty" jsonschema_description:"Optional timeout in milliseconds; clamped between server min and max. Omits to use the default (see package Timeout)."`
	// UseSandbox requests sandboxed execution when DefaultBashSandbox is configured.
	UseSandbox bool `json:"use_sandbox,omitempty" jsonschema_description:"If true and a sandbox implementation is registered (DefaultBashSandbox), run via the sandbox. Otherwise ignored."`
}

func GenerateBashToolDef() Tool {
	prompt := prompts.LoadString(`Execute a bash command. Common patterns:
- Read: cat/head/tail, find/rg/grep/ls, wc -l
- Write: echo 'content' > file, sed -i 's/old/new/g' file
- Grep first and then use read_file to get the content if needed.
Optional: timeout_ms for long commands; use_sandbox only when the host enables sandboxing.
`,
		nil)

	return Tool{
		Name:        "bash",
		Description: prompt,
		InputSchema: GenerateSchema[BashInput](),
		Function:    Bash,
	}
}

// resolveStdin returns the actual stdin string and nil error, or ("", error) if @env:VAR is
// not allowlisted in allowedEnv or VAR is unset.
// If s is "@env:VAR", the value comes from os.Getenv("VAR") with a trailing newline (for password prompts).
func resolveStdin(s string, allowedEnv map[string]bool) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", nil
	}
	const prefix = "@env:"
	if !strings.HasPrefix(s, prefix) {
		return s, nil
	}
	varName := strings.TrimSpace(s[len(prefix):])
	if varName == "" {
		return "", nil
	}
	if !allowedEnv[varName] {
		return "", fmt.Errorf("environment variable %s is not allowed for stdin @env:%s (add to AllowedStdinEnvVars to permit)", varName, varName)
	}
	v := os.Getenv(varName)
	if v == "" {
		return "", fmt.Errorf("environment variable %s is not set (required for stdin @env:%s)", varName, varName)
	}
	return v + "\n", nil
}

func isSensitiveEnvKey(key string) bool {
	upper := strings.ToUpper(strings.TrimSpace(key))
	if upper == "" {
		return false
	}
	switch upper {
	case "OPENAI_API_KEY",
		"ANTHROPIC_API_KEY",
		"GEMINI_API_KEY",
		"GOOGLE_API_KEY",
		"DEEPSEEK_API_KEY",
		"OPENROUTER_API_KEY",
		"AWS_SECRET_ACCESS_KEY",
		"AWS_SESSION_TOKEN",
		"GITHUB_TOKEN",
		"GH_TOKEN",
		"GITLAB_TOKEN",
		"NPM_TOKEN",
		"PYPI_TOKEN",
		"SUDO_PASSWORD":
		return true
	}
	for _, suffix := range []string{"_API_KEY", "_SECRET_KEY", "_SECRET_ACCESS_KEY", "_PRIVATE_KEY", "_PASSWORD", "_SECRET"} {
		if strings.HasSuffix(upper, suffix) {
			return true
		}
	}
	return false
}

func filterSensitiveEnv(environ []string) []string {
	out := make([]string, 0, len(environ))
	for _, kv := range environ {
		k, _, ok := strings.Cut(kv, "=")
		if ok && isSensitiveEnvKey(k) {
			continue
		}
		out = append(out, kv)
	}
	return out
}

// effectiveBashTimeout returns the duration for this invocation, clamped to [MinBashTimeout, MaxBashTimeout].
func effectiveBashTimeout(input *BashInput) time.Duration {
	return effectiveBashTimeoutWithDefault(Timeout, input)
}

func effectiveBashTimeoutWithDefault(defaultTimeout time.Duration, input *BashInput) time.Duration {
	d := defaultTimeout
	if d <= 0 {
		d = DefaultBashTimeout
	}
	if input != nil && input.TimeoutMS != nil && *input.TimeoutMS > 0 {
		d = time.Duration(*input.TimeoutMS) * time.Millisecond
	}
	if d < MinBashTimeout {
		d = MinBashTimeout
	}
	if d > MaxBashTimeout {
		d = MaxBashTimeout
	}
	return d
}

func newBashCommand(ctx context.Context, sandbox BashSandbox, script string, workDir string, input *BashInput) (*exec.Cmd, error) {
	use := sandbox != nil && input != nil && input.UseSandbox
	if use {
		return sandbox.NewCommand(ctx, script, workDir)
	}
	cmd := exec.CommandContext(ctx, "bash", "-c", script)
	cmd.Dir = workDir
	return cmd, nil
}

func Bash(ctx context.Context, msg json.RawMessage, onData func(data string)) (string, error) {
	return defaultToolbox().Bash(ctx, msg, onData)
}

func (tb *Toolbox) Bash(ctx context.Context, msg json.RawMessage, onData func(data string)) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	input, err := ParseInput[BashInput](msg)
	if err != nil {
		return "", err
	}
	workDir := filepath.Clean(tb.cfg.Workdir)
	dur := effectiveBashTimeoutWithDefault(tb.cfg.BashTimeout, input)
	runCtx, cancel := context.WithTimeout(ctx, dur)
	defer cancel()

	var dataMu sync.Mutex
	safeOnData := func(data string) {
		if onData == nil {
			return
		}
		dataMu.Lock()
		defer dataMu.Unlock()
		onData(data)
	}

	safeOnData(fmt.Sprintf("Bash(%s)", input.Command))
	cmd, err := newBashCommand(runCtx, tb.cfg.Sandbox, input.Command, workDir, input)
	if err != nil {
		return "", err
	}
	if tb.stripSensitiveEnv() && cmd.Env == nil {
		cmd.Env = filterSensitiveEnv(os.Environ())
	}
	setProcessGroup(cmd)
	resolvedStdin, errStdin := resolveStdin(input.Stdin, tb.cfg.AllowedStdinEnvVars)
	if errStdin != nil {
		return "", errStdin
	}
	if resolvedStdin != "" {
		cmd.Stdin = strings.NewReader(resolvedStdin)
	}

	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		return "", err
	}

	if err := cmd.Start(); err != nil {
		return "", err
	}

	maxOut := tb.cfg.MaxOutputBytes
	if maxOut <= 0 {
		maxOut = MaxOutputBytes
	}
	lw := newLimitWriter(maxOut)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		streamPipe(stdoutPipe, lw, safeOnData)
		wg.Done()
	}()
	go func() {
		streamPipe(stderrPipe, lw, safeOnData)
		wg.Done()
	}()

	waitErr := make(chan error, 1)
	go func() {
		wg.Wait()
		waitErr <- cmd.Wait()
	}()

	graceWait := tb.cfg.GracefulKillWait
	if graceWait <= 0 {
		graceWait = GracefulKillWait
	}
	select {
	case <-runCtx.Done():
		killProcessGroup(cmd, graceWait)
		<-waitErr
		output := lw.String()
		if output == "" {
			output = "(command timed out or killed)\n"
		}
		return output, runCtx.Err()
	case err := <-waitErr:
		if err != nil {
			output := lw.String()
			if lw.Truncated() {
				safeOnData("... (output truncated)")
				output += "\n... (output truncated)\n"
			}
			return output, err
		}
	}

	output := lw.String()
	if lw.Truncated() {
		safeOnData("... (output truncated)")
		output += "\n... (output truncated)\n"
	}
	return output, nil
}

func streamPipe(r io.Reader, w *limitWriter, onData func(data string)) {
	buf := make([]byte, 4096)
	for {
		nRead, err := r.Read(buf)
		if nRead > 0 {
			chunk := buf[:nRead]
			kept := w.WriteChunk(chunk)
			if kept > 0 && onData != nil {
				onData(string(chunk[:kept]))
			}
		}
		if err != nil {
			return
		}
	}
}

// limitWriter caps total bytes buffered in memory while continuing to drain
// writes (returning len(p), nil) so child processes never block on a full pipe.
type limitWriter struct {
	mu        sync.Mutex
	buf       strings.Builder
	limit     int
	n         int
	truncated bool
}

func newLimitWriter(max int) *limitWriter {
	return &limitWriter{limit: max}
}

// WriteChunk stores up to the remaining capacity of p and returns the number of
// bytes actually stored (0 once truncated).
func (w *limitWriter) WriteChunk(p []byte) int {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.n >= w.limit {
		if len(p) > 0 {
			w.truncated = true
		}
		return 0
	}
	remain := w.limit - w.n
	kept := p
	if len(p) > remain {
		kept = p[:remain]
		w.truncated = true
	}
	n, _ := w.buf.Write(kept)
	w.n += n
	return n
}

func (w *limitWriter) Write(p []byte) (int, error) {
	w.WriteChunk(p)
	return len(p), nil
}

func (w *limitWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.String()
}

func (w *limitWriter) Truncated() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.truncated
}

func setProcessGroup(cmd *exec.Cmd) {
	if runtime.GOOS == "windows" {
		return
	}
	// If a sandbox implementation already set SysProcAttr, do not override.
	if cmd.SysProcAttr != nil {
		return
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func killProcessGroup(cmd *exec.Cmd, graceWait time.Duration) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	if runtime.GOOS == "windows" {
		// No process-group kill on Windows here (no Setpgid); only the root process is killed.
		// Child processes may survive; tree-kill / taskkill /T is left to the host if needed.
		_ = cmd.Process.Kill()
		return
	}
	pgid, err := syscall.Getpgid(cmd.Process.Pid)
	if err != nil {
		_ = cmd.Process.Kill()
		return
	}
	_ = syscall.Kill(-pgid, syscall.SIGINT)
	if graceWait > 0 {
		time.Sleep(graceWait)
	}
	_ = syscall.Kill(-pgid, syscall.SIGKILL)
}

func IsCommandExists(cmd string) bool {
	cmd = strings.TrimSpace(cmd)
	if cmd == "" {
		return false
	}
	_, err := exec.LookPath(cmd)
	return err == nil
}
