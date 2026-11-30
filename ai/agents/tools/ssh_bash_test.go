package tools

import (
	"testing"
	"time"
)

func TestEffectiveSSHBashPortFromConfig(t *testing.T) {
	t.Run("default port", func(t *testing.T) {
		if got := effectiveSSHBashPortFromConfig(&SSHBashConfig{}); got != 22 {
			t.Fatalf("got %d want 22", got)
		}
	})
	t.Run("custom port", func(t *testing.T) {
		if got := effectiveSSHBashPortFromConfig(&SSHBashConfig{Port: 2222}); got != 2222 {
			t.Fatalf("got %d want 2222", got)
		}
	})
}

func TestEffectiveSSHBashTimeoutFromConfig(t *testing.T) {
	t.Run("default", func(t *testing.T) {
		if got := effectiveSSHBashTimeoutFromConfig(&SSHBashConfig{}); got != DefaultSSHBashTimeout {
			t.Fatalf("got %v want %v", got, DefaultSSHBashTimeout)
		}
	})
	t.Run("override", func(t *testing.T) {
		if got := effectiveSSHBashTimeoutFromConfig(&SSHBashConfig{TimeoutMS: 3000}); got != 3*time.Second {
			t.Fatalf("got %v want %v", got, 3*time.Second)
		}
	})
	t.Run("clamp min", func(t *testing.T) {
		if got := effectiveSSHBashTimeoutFromConfig(&SSHBashConfig{TimeoutMS: 1}); got != MinSSHBashTimeout {
			t.Fatalf("got %v want %v", got, MinSSHBashTimeout)
		}
	})
	t.Run("clamp max", func(t *testing.T) {
		ms := int(MaxSSHBashTimeout/time.Millisecond) + 1
		if got := effectiveSSHBashTimeoutFromConfig(&SSHBashConfig{TimeoutMS: ms}); got != MaxSSHBashTimeout {
			t.Fatalf("got %v want %v", got, MaxSSHBashTimeout)
		}
	})
}

func TestEffectiveSSHBashMaxOutputFromConfig(t *testing.T) {
	t.Run("default", func(t *testing.T) {
		if got := effectiveSSHBashMaxOutputFromConfig(&SSHBashConfig{}); got != DefaultSSHBashOutputSize {
			t.Fatalf("got %d want %d", got, DefaultSSHBashOutputSize)
		}
	})
	t.Run("custom", func(t *testing.T) {
		if got := effectiveSSHBashMaxOutputFromConfig(&SSHBashConfig{MaxOutputBytes: 2048}); got != 2048 {
			t.Fatalf("got %d want %d", got, 2048)
		}
	})
	t.Run("clamp", func(t *testing.T) {
		if got := effectiveSSHBashMaxOutputFromConfig(&SSHBashConfig{MaxOutputBytes: MaxSSHBashOutputSize + 1024}); got != MaxSSHBashOutputSize {
			t.Fatalf("got %d want %d", got, MaxSSHBashOutputSize)
		}
	})
}

func TestValidateSSHBashInput(t *testing.T) {
	if err := validateSSHBashInput(&SSHBashInput{Command: "echo ok"}); err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	if err := validateSSHBashInput(&SSHBashInput{}); err == nil {
		t.Fatal("expected error for empty command")
	}
}

func TestSSHBashConnProfileEqual(t *testing.T) {
	a := connProfileFromConfig(&SSHBashConfig{
		Host: "h", Port: 22, Username: "u", Password: "p",
	})
	b := connProfileFromConfig(&SSHBashConfig{
		Host: "h", Port: 22, Username: "u", Password: "p",
	})
	if !a.equal(b) {
		t.Fatal("expected equal profiles")
	}
	b2 := connProfileFromConfig(&SSHBashConfig{
		Host: "h2", Port: 22, Username: "u", Password: "p",
	})
	if a.equal(b2) {
		t.Fatal("expected host change to make profiles unequal")
	}
}

func TestNewSSHBashConfigApplyDefaults(t *testing.T) {
	c, err := NewSSHBashClient(SSHBashConfig{
		Host:     "h",
		Username: "u",
		Password: "p",
	})
	if err != nil {
		t.Fatal(err)
	}
	if c.config.Port != 22 {
		t.Fatalf("port: got %d want 22", c.config.Port)
	}
	if c.config.TimeoutMS != int(DefaultSSHBashTimeout/time.Millisecond) {
		t.Fatalf("timeout ms: %d", c.config.TimeoutMS)
	}
	if c.config.MaxOutputBytes != DefaultSSHBashOutputSize {
		t.Fatalf("max out: %d", c.config.MaxOutputBytes)
	}
}
