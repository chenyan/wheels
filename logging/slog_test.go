package logging

import (
	"log/slog"
	"os"
	"strings"
	"testing"
)

func TestNewSFDailyJSONLogger(t *testing.T) {
	tempFile, err := os.CreateTemp("", "log")
	if err != nil {
		t.Fatalf("Failed to create temp file: %v", err)
	}
	defer os.Remove(tempFile.Name())

	logger, closer, err := NewSFDailyJSONLogger(tempFile.Name(), slog.LevelInfo)
	if err != nil {
		t.Fatalf("Failed to create logger: %v", err)
	}
	defer closer.Close()

	if logger == nil {
		t.Fatal("Expected logger to be not nil")
	}

	testLog := "This is a test log"
	logger.Info(testLog)

	content, err := os.ReadFile(tempFile.Name())
	if err != nil {
		t.Fatalf("Failed to read log file: %v", err)
	}

	if !strings.Contains(string(content), testLog) {
		t.Fatalf("Expected log file to contain: %s", testLog)
	}
}

func TestNewSFDailyTextLogger(t *testing.T) {
	tempFile, err := os.CreateTemp("", "log")
	if err != nil {
		t.Fatalf("Failed to create temp file: %v", err)
	}
	defer os.Remove(tempFile.Name())

	logger, closer, err := NewSFDailyTextLogger(tempFile.Name(), slog.LevelInfo)
	if err != nil {
		t.Fatalf("Failed to create logger: %v", err)
	}
	defer closer.Close()

	if logger == nil {
		t.Fatal("Expected logger to be not nil")
	}

	testLog := "This is a text test log"
	logger.Info(testLog)

	content, err := os.ReadFile(tempFile.Name())
	if err != nil {
		t.Fatalf("Failed to read log file: %v", err)
	}

	if !strings.Contains(string(content), testLog) {
		t.Fatalf("Expected log file to contain: %s", testLog)
	}
}

func TestShortpath(t *testing.T) {
	tests := []struct {
		path string
		n    uint
		want string
	}{
		{"a/b/c/d.go", 2, "c/d.go"},
		{"a/b/c/d.go", 1, "d.go"},
		{"a/b/c/d.go", 10, "a/b/c/d.go"}, // n > len(elements)
		{"single.go", 2, "single.go"},     // n > len(elements)
		{"", 2, ""},                        // empty path
	}
	for _, tt := range tests {
		got := Shortpath(tt.path, tt.n)
		if got != tt.want {
			t.Errorf("Shortpath(%q, %d) = %q, want %q", tt.path, tt.n, got, tt.want)
		}
	}
}
