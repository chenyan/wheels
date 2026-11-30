package ai

import "testing"

func TestSanitizeToolName(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"read_file", "read_file"},
		{"<tool_call>read_file", "read_file"},
		{"<TOOL_CALL>read_file", "read_file"},
		{"read_file</tool_call>", "read_file"},
		{"<tool_call>bash</tool_call>", "bash"},
		{"  <tool>ls</tool>  ", "ls"},
	}
	for _, c := range cases {
		if got := SanitizeToolName(c.in); got != c.want {
			t.Errorf("SanitizeToolName(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
