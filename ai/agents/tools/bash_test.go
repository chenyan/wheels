package tools

import (
	"testing"
)

func TestIsCommandExists(t *testing.T) {
	if !IsCommandExists("ls") {
		t.Errorf("ls command should be found")
	}
	if IsCommandExists("nonexistent_command") {
		t.Errorf("nonexistent_command should not be found")
	}
}
