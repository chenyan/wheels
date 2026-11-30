package network

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

var (
	ErrSSHConfigNotFound = errors.New("ssh config not found")
)

// SSHDirective is a single "key value" entry in ssh_config.
type SSHDirective struct {
	Key   string
	Value string
	Line  int
}

// SSHHostBlock represents one Host section and its directives.
type SSHHostBlock struct {
	Patterns   []string
	Directives []SSHDirective
}

// SSHConfig stores parsed ssh_config content.
type SSHConfig struct {
	Path    string
	Global  []SSHDirective
	Hosts   []SSHHostBlock
	Include []string
}

// SSHResolvedConfig is the merged result for a target host.
// Values keeps all resolved values by key (already lowercased), preserving order.
type SSHResolvedConfig struct {
	TargetHost string
	Values     map[string][]string
}

// GetFirst returns the first resolved value for a key.
func (r SSHResolvedConfig) GetFirst(key string) string {
	key = strings.ToLower(strings.TrimSpace(key))
	if key == "" {
		return ""
	}
	vs := r.Values[key]
	if len(vs) == 0 {
		return ""
	}
	return vs[0]
}

// Flatten returns a key->first-value view.
func (r SSHResolvedConfig) Flatten() map[string]string {
	out := map[string]string{}
	keys := make([]string, 0, len(r.Values))
	for k := range r.Values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if len(r.Values[k]) == 0 {
			continue
		}
		out[k] = r.Values[k][0]
	}
	return out
}

// Resolve merges global + matched host blocks for target host.
// For most directives we keep the first value ("first obtained wins").
// For list-like directives (e.g. IdentityFile), values are appended.
func (c *SSHConfig) Resolve(targetHost string) SSHResolvedConfig {
	res := SSHResolvedConfig{
		TargetHost: targetHost,
		Values:     map[string][]string{},
	}
	if c == nil {
		return res
	}
	for _, d := range c.Global {
		appendDirectiveValue(res.Values, d.Key, d.Value)
	}
	for _, hb := range c.Hosts {
		if !matchHostBlock(targetHost, hb.Patterns) {
			continue
		}
		for _, d := range hb.Directives {
			appendDirectiveValue(res.Values, d.Key, d.Value)
		}
	}
	return res
}

// LoadDefaultSSHConfig loads ~/.ssh/config.
func LoadDefaultSSHConfig() (*SSHConfig, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	return LoadSSHConfig(filepath.Join(home, ".ssh", "config"))
}

// LoadSSHConfig reads and parses one ssh config file.
func LoadSSHConfig(path string) (*SSHConfig, error) {
	path = expandHomePath(path)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrSSHConfigNotFound
		}
		return nil, err
	}
	cfg, err := ParseSSHConfig(string(data))
	if err != nil {
		return nil, err
	}
	cfg.Path = path
	return cfg, nil
}

// ParseSSHConfig parses OpenSSH style config (subset).
func ParseSSHConfig(content string) (*SSHConfig, error) {
	cfg := &SSHConfig{
		Global:  []SSHDirective{},
		Hosts:   []SSHHostBlock{},
		Include: []string{},
	}
	sc := bufio.NewScanner(strings.NewReader(content))
	var current *SSHHostBlock
	for lineNo := 1; sc.Scan(); lineNo++ {
		raw := sc.Text()
		line := strings.TrimSpace(stripInlineComment(raw))
		if line == "" {
			continue
		}
		key, value, ok := splitSSHDirective(line)
		if !ok {
			return nil, fmt.Errorf("invalid ssh_config at line %d: %q", lineNo, raw)
		}
		lkey := strings.ToLower(key)
		switch lkey {
		case "host":
			patterns := splitFieldsKeepNonEmpty(value)
			if len(patterns) == 0 {
				return nil, fmt.Errorf("invalid host section at line %d: %q", lineNo, raw)
			}
			cfg.Hosts = append(cfg.Hosts, SSHHostBlock{Patterns: patterns})
			current = &cfg.Hosts[len(cfg.Hosts)-1]
		case "include":
			// Keep Include entries for caller-side recursive loading if needed.
			values := splitFieldsKeepNonEmpty(value)
			cfg.Include = append(cfg.Include, values...)
			if current == nil {
				cfg.Global = append(cfg.Global, SSHDirective{Key: lkey, Value: value, Line: lineNo})
			} else {
				current.Directives = append(current.Directives, SSHDirective{Key: lkey, Value: value, Line: lineNo})
			}
		default:
			d := SSHDirective{Key: lkey, Value: value, Line: lineNo}
			if current == nil {
				cfg.Global = append(cfg.Global, d)
			} else {
				current.Directives = append(current.Directives, d)
			}
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return cfg, nil
}

func splitSSHDirective(line string) (key string, value string, ok bool) {
	if strings.Contains(line, "=") {
		parts := strings.SplitN(line, "=", 2)
		k := strings.TrimSpace(parts[0])
		v := strings.TrimSpace(parts[1])
		if k == "" || v == "" {
			return "", "", false
		}
		return k, v, true
	}
	parts := strings.Fields(line)
	if len(parts) < 2 {
		return "", "", false
	}
	return parts[0], strings.TrimSpace(strings.TrimPrefix(line, parts[0])), true
}

func splitFieldsKeepNonEmpty(s string) []string {
	fields := strings.Fields(strings.TrimSpace(s))
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		if f == "" {
			continue
		}
		out = append(out, f)
	}
	return out
}

func stripInlineComment(s string) string {
	var b strings.Builder
	inSingle := false
	inDouble := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch == '\'' && !inDouble {
			inSingle = !inSingle
		}
		if ch == '"' && !inSingle {
			inDouble = !inDouble
		}
		if ch == '#' && !inSingle && !inDouble {
			break
		}
		b.WriteByte(ch)
	}
	return b.String()
}

func matchHostBlock(host string, patterns []string) bool {
	host = strings.TrimSpace(host)
	if host == "" || len(patterns) == 0 {
		return false
	}
	hasPositive := false
	positiveMatch := false
	for _, p := range patterns {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		negate := strings.HasPrefix(p, "!")
		if negate {
			p = strings.TrimSpace(strings.TrimPrefix(p, "!"))
		} else {
			hasPositive = true
		}
		matched := wildcardMatch(p, host)
		if negate && matched {
			return false
		}
		if !negate && matched {
			positiveMatch = true
		}
	}
	if !hasPositive {
		return false
	}
	return positiveMatch
}

func wildcardMatch(pattern, host string) bool {
	pattern = strings.TrimSpace(pattern)
	if pattern == "" {
		return false
	}
	ok, err := filepath.Match(pattern, host)
	if err != nil {
		return false
	}
	return ok
}

func appendDirectiveValue(values map[string][]string, key, value string) {
	key = strings.ToLower(strings.TrimSpace(key))
	value = strings.TrimSpace(value)
	if key == "" || value == "" {
		return
	}
	if isAppendDirective(key) {
		values[key] = append(values[key], value)
		return
	}
	if _, exists := values[key]; !exists {
		values[key] = []string{value}
	}
}

func isAppendDirective(key string) bool {
	switch key {
	case "identityfile", "certificatefile", "localforward", "remoteforward", "sendenv", "setenv":
		return true
	default:
		return false
	}
}

// ResolvePort parses resolved "port" field, returns 0 when not set/invalid.
func (r SSHResolvedConfig) ResolvePort() int {
	p := strings.TrimSpace(r.GetFirst("port"))
	if p == "" {
		return 0
	}
	n, err := strconv.Atoi(p)
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

func expandHomePath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" || !strings.HasPrefix(path, "~") {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return path
	}
	if path == "~" {
		return home
	}
	return filepath.Join(home, strings.TrimPrefix(path, "~/"))
}

