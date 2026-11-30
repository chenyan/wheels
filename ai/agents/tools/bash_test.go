package tools

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestIsCommandExists(t *testing.T) {
	if !IsCommandExists("ls") {
		t.Errorf("ls command should be found")
	}
	if IsCommandExists("nonexistent_command") {
		t.Errorf("nonexistent_command should not be found")
	}
}

func TestEffectiveBashTimeout(t *testing.T) {
	old := Timeout
	defer func() { Timeout = old }()
	Timeout = 30 * time.Second

	t.Run("default", func(t *testing.T) {
		d := effectiveBashTimeout(&BashInput{})
		if d != 30*time.Second {
			t.Fatalf("got %v", d)
		}
	})
	t.Run("override", func(t *testing.T) {
		ms := 5000
		d := effectiveBashTimeout(&BashInput{TimeoutMS: &ms})
		if d != 5*time.Second {
			t.Fatalf("got %v", d)
		}
	})
	t.Run("clamp_min", func(t *testing.T) {
		ms := 1
		d := effectiveBashTimeout(&BashInput{TimeoutMS: &ms})
		if d != MinBashTimeout {
			t.Fatalf("got %v want %v", d, MinBashTimeout)
		}
	})
	t.Run("clamp_max", func(t *testing.T) {
		ms := int(MaxBashTimeout/time.Millisecond) + 999999
		d := effectiveBashTimeout(&BashInput{TimeoutMS: &ms})
		if d != MaxBashTimeout {
			t.Fatalf("got %v want %v", d, MaxBashTimeout)
		}
	})
}

func TestDefaultBashSandboxNil(t *testing.T) {
	if DefaultBashSandbox != nil {
		t.Fatal("DefaultBashSandbox should be nil by default")
	}
}

type recordingSandbox struct {
	called bool
}

func (r *recordingSandbox) NewCommand(ctx context.Context, script, workDir string) (*exec.Cmd, error) {
	r.called = true
	return exec.CommandContext(ctx, "bash", "-c", script), nil
}

func TestUseSandboxCallsInterface(t *testing.T) {
	old := DefaultBashSandbox
	defer func() { DefaultBashSandbox = old }()

	rs := &recordingSandbox{}
	DefaultBashSandbox = rs

	raw := []byte(`{"command":"true","use_sandbox":true}`)
	_, err := Bash(context.Background(), raw, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	if !rs.called {
		t.Fatal("expected sandbox NewCommand to be called")
	}
}

func TestUseSandboxFalseDoesNotRequireSandbox(t *testing.T) {
	old := DefaultBashSandbox
	defer func() { DefaultBashSandbox = old }()
	DefaultBashSandbox = nil

	raw := []byte(`{"command":"true","use_sandbox":false}`)
	_, err := Bash(context.Background(), raw, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
}

func TestBash_LargeOutputDoesNotDeadlock(t *testing.T) {
	oldMax := MaxOutputBytes
	oldTimeout := Timeout
	defer func() {
		MaxOutputBytes = oldMax
		Timeout = oldTimeout
	}()
	MaxOutputBytes = 4096
	Timeout = 5 * time.Second

	// Produce ~256KB (> 64KB kernel pipe buffer and >> MaxOutputBytes).
	// Before the limitWriter fix, streamPipe stopped reading and child deadlocked until Timeout.
	start := time.Now()
	out, err := Bash(context.Background(), []byte(`{"command":"head -c 262144 /dev/zero | tr '\\0' 'A'"}`), nil)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("unexpected error (elapsed %v): %v", elapsed, err)
	}
	if elapsed > 3*time.Second {
		t.Fatalf("command took too long (%v), possible pipe stall", elapsed)
	}
	if !strings.Contains(out, "... (output truncated)") {
		t.Fatalf("expected truncation marker in output (len=%d)", len(out))
	}
}

func TestBash_StdinEnvAllowlist(t *testing.T) {
	t.Setenv("TEST_SECRET_TOKEN_XYZ", "super-secret")
	oldAllow := AllowedStdinEnvVars
	defer func() { AllowedStdinEnvVars = oldAllow }()
	AllowedStdinEnvVars = map[string]bool{}

	if _, err := Bash(context.Background(), []byte(`{"command":"cat","stdin":"@env:TEST_SECRET_TOKEN_XYZ"}`), nil); err == nil {
		t.Fatal("expected @env:TEST_SECRET_TOKEN_XYZ to be rejected by default")
	}

	AllowedStdinEnvVars = map[string]bool{"TEST_SECRET_TOKEN_XYZ": true}
	out, err := Bash(context.Background(), []byte(`{"command":"cat","stdin":"@env:TEST_SECRET_TOKEN_XYZ"}`), nil)
	if err != nil {
		t.Fatalf("expected allowlisted @env to succeed, got %v", err)
	}
	if strings.TrimSpace(out) != "super-secret" {
		t.Fatalf("unexpected output: %q", out)
	}
}

func TestBash_StripsSensitiveEnvFromChild(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "sk-test-secret-value")
	t.Setenv("CUSTOM_SAFE_VAR", "visible-value")

	out, err := Bash(context.Background(), []byte(`{"command":"printf '%s|%s' \"$OPENAI_API_KEY\" \"$CUSTOM_SAFE_VAR\""}`), nil)
	if err != nil {
		t.Fatalf("bash failed: %v", err)
	}
	if out != "|visible-value" {
		t.Fatalf("expected OPENAI_API_KEY to be stripped, got %q", out)
	}
}
