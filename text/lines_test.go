package text

import "testing"

func TestCountLines(t *testing.T) {
	tests := []struct {
		name string
		s    string
		want int
	}{
		{"empty", "", 0},
		{"empty with trailing newline", "\n", 0},
		{"single", "hello", 1},
		{"single with trailing newline", "hello\n", 1},
		{"multiple", "hello\nworld", 2},
		{"multiple with trailing newline", "hello\nworld\n", 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CountLines(tt.s)
			if got != tt.want {
				t.Errorf("CountLines(%q) = %d, want %d", tt.s, got, tt.want)
			}
		})
	}
}
