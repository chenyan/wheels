package tools

import (
	"context"
	"os/exec"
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
	_, err := Bash(raw, func(string) {})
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
	_, err := Bash(raw, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
}
