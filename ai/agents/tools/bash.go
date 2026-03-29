package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/chenyan/wheels/ai/prompts"
)

var (
	Timeout          = 300 * time.Second
	MaxOutputBytes   = 512 * 1024 // 512KB; tail -f / long output truncated
	GracefulKillWait = 2 * time.Second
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
}

func GenerateBashToolDef() Tool {
	prompt := prompts.LoadString(`Execute a bash command. Common patterns:
- Read: cat/head/tail, find/rg/grep/ls, wc -l
- Write: echo 'content' > file, sed -i 's/old/new/g' file
- Grep first and then use read_file to get the content if needed.
`,
		nil)

	return Tool{
		Name:        "bash",
		Description: prompt,
		InputSchema: GenerateSchema[BashInput](),
		Function:    Bash,
	}
}

// resolveStdin returns the actual stdin string and nil error, or ("", error) if @env:VAR is used but VAR is unset.
// If s is "@env:VAR", the value comes from os.Getenv("VAR") with a trailing newline (for password prompts).
func resolveStdin(s string) (string, error) {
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
	v := os.Getenv(varName)
	if v == "" {
		return "", fmt.Errorf("environment variable %s is not set (required for stdin @env:%s)", varName, varName)
	}
	return v + "\n", nil
}

func Bash(msg json.RawMessage, printMessage func(message string)) (string, error) {
	input, err := ParseInput[BashInput](msg)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	defer cancel()

	printMessage(fmt.Sprintf("Bash(%s)", input.Command))
	cmd := exec.CommandContext(ctx, "bash", "-c", input.Command)
	setProcessGroup(cmd)
	resolvedStdin, errStdin := resolveStdin(input.Stdin)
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

	lw := newLimitWriter(MaxOutputBytes)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { io.Copy(lw, stdoutPipe); wg.Done() }()
	go func() { io.Copy(lw, stderrPipe); wg.Done() }()

	waitDone := make(chan struct{})
	go func() {
		wg.Wait()
		close(waitDone)
	}()

	select {
	case <-ctx.Done():
		killProcessGroup(cmd)
		<-waitDone
		_ = cmd.Wait()
		output := lw.String()
		if output == "" {
			output = "(command timed out or killed)\n"
		}
		return output, ctx.Err()
	case <-waitDone:
		break
	}

	if err := cmd.Wait(); err != nil {
		return lw.String(), err
	}
	output := lw.String()
	if lw.Truncated() {
		output += "\n... (output truncated)\n"
	}
	return output, nil
}

// limitWriter caps total bytes written and implements io.Writer.
type limitWriter struct {
	mu        sync.Mutex
	buf       strings.Builder
	limit     int
	n         int
	truncated bool
}

var errMaxOutput = fmt.Errorf("max output reached")

func newLimitWriter(max int) *limitWriter {
	return &limitWriter{limit: max}
}

func (w *limitWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.n >= w.limit {
		w.truncated = true
		return 0, errMaxOutput
	}
	remain := w.limit - w.n
	if len(p) > remain {
		p = p[:remain]
		w.truncated = true
	}
	n, _ := w.buf.Write(p)
	w.n += n
	if w.n >= w.limit {
		return n, errMaxOutput
	}
	return n, nil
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
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func killProcessGroup(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	if runtime.GOOS == "windows" {
		_ = cmd.Process.Kill()
		return
	}
	pgid, err := syscall.Getpgid(cmd.Process.Pid)
	if err != nil {
		_ = cmd.Process.Kill()
		return
	}
	_ = syscall.Kill(-pgid, syscall.SIGINT)
	time.Sleep(GracefulKillWait)
	_ = syscall.Kill(-pgid, syscall.SIGKILL)
}

func IsCommandExists(cmd string) bool {
	cmd = strings.TrimSpace(cmd)
	if cmd == "" {
		return false
	}
	// Use `type -P` (POSIX-ish) to locate the executable in PATH.
	// Exit code 0 means found; non-zero means not found.
	c := exec.Command("bash", "-lc", "type -P "+shellQuote(cmd)+" >/dev/null 2>&1")
	return c.Run() == nil
}

func shellQuote(s string) string {
	// Minimal safe single-quote escaping for bash.
	// ' -> '\'' pattern
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
