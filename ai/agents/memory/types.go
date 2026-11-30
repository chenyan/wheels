package memory

// MemoryType is one of the four taxonomy values for memory files (frontmatter type:).
type MemoryType string

const (
	TypeUser       MemoryType = "user"
	TypeFeedback   MemoryType = "feedback"
	TypeProject    MemoryType = "project"
	TypeReference  MemoryType = "reference"
)

var allowedTypes = map[string]MemoryType{
	"user":       TypeUser,
	"feedback":   TypeFeedback,
	"project":    TypeProject,
	"reference":  TypeReference,
}

// ParseMemoryType returns the MemoryType if raw matches, else empty string.
func ParseMemoryType(raw string) MemoryType {
	if t, ok := allowedTypes[raw]; ok {
		return t
	}
	return ""
}

// MemoryFrontmatter is the minimal YAML front matter for a topic memory file.
type MemoryFrontmatter struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
	Type        string `yaml:"type"`
}
