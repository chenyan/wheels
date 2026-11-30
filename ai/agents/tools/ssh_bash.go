package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/chenyan/wheels/network"
	"github.com/chenyan/wheels/ai/prompts"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// SSHBashConfig 在创建 [SSHClient] 时注入：主机、认证、（可选）每命令的超时与输出上限。
// 零值按 [NewSSHBashClient] 中说明填充为服务默认值，无需在应用层再写死。
type SSHBashConfig struct {
	Alias    string
	Host     string
	Port     int
	Username string
	// Password 与 私钥 二选一（或只配私钥）；私钥优先。
	Password             string
	PrivateKey           string
	PrivateKeyPath       string
	PrivateKeyPassphrase string
	// InsecureIgnoreHostKey 为 true 时跳过主机公钥校验（不安全）。
	InsecureIgnoreHostKey bool
	KnownHostsPath        string
	// TimeoutMS 为拨号与单条命令执行总超时，毫秒；0 表示使用 DefaultSSHBashTimeout。
	TimeoutMS int
	// MaxOutputBytes 为单条命令 stdout+stderr 合计上限；0 表示使用 DefaultSSHBashOutputSize。
	MaxOutputBytes int
}

// SSHClient 复用一条 SSH 长连接；每次 Bash 在连接上打开独立 Session 执行命令。
// 连接参数在构造 [NewSSHBashClient] 时固定，与单次工具入参 [SSHBashInput] 解耦。
type SSHClient struct {
	mu      sync.Mutex
	client  *ssh.Client
	profile sshBashConnProfile
	config  SSHBashConfig
}

// SSHManager 管理多个 SSHClient：按 host:user 建立索引，惰性创建连接，并维护当前活跃连接。
type SSHManager struct {
	mu         sync.Mutex
	configs    map[string]SSHBashConfig
	clients    map[string]*SSHClient
	currentKey string
	current    *SSHClient
}

// SSHClientInfo 为 SSHManager 列表视图。
type SSHClientInfo struct {
	Key       string
	Alias     string
	Host      string
	Username  string
	Port      int
	IsCurrent bool
	Connected bool
}

func NewSSHManager() *SSHManager {
	return &SSHManager{
		configs: map[string]SSHBashConfig{},
		clients: map[string]*SSHClient{},
	}
}

func sshManagerClientKey(host string, port int, username string) string {
	if port <= 0 {
		port = 22
	}
	return fmt.Sprintf("%s:%d:%s", strings.TrimSpace(host), port, strings.TrimSpace(username))
}

func (m *SSHManager) AddClient(cfg SSHBashConfig) (string, error) {
	if err := validateSSHBashConfig(&cfg); err != nil {
		return "", err
	}
	applySSHBashConfigDefaults(&cfg)
	key := sshManagerClientKey(cfg.Host, cfg.Port, cfg.Username)
	m.mu.Lock()
	oldClient := m.clients[key]
	m.configs[key] = cfg
	m.clients[key] = nil
	if m.currentKey == "" {
		m.currentKey = key
		m.current = nil
	} else if m.currentKey == key {
		m.current = nil
	}
	m.mu.Unlock()
	if oldClient != nil {
		_ = oldClient.Close()
	}
	return key, nil
}

// LoadFromSSHConfig 从 OpenSSH 风格配置加载连接模板（懒创建 Client）。
func (m *SSHManager) LoadFromSSHConfig(path string) error {
	var (
		cfg *network.SSHConfig
		err error
	)
	if strings.TrimSpace(path) == "" {
		cfg, err = network.LoadDefaultSSHConfig()
	} else {
		cfg, err = network.LoadSSHConfig(path)
	}
	if err != nil {
		return err
	}
	if cfg == nil {
		return fmt.Errorf("ssh config is empty")
	}
	userFallback := strings.TrimSpace(os.Getenv("USER"))
	var firstErr error
	for _, hb := range cfg.Hosts {
		for _, pattern := range hb.Patterns {
			p := strings.TrimSpace(pattern)
			if p == "" || strings.HasPrefix(p, "!") || strings.ContainsAny(p, "*?[]") {
				continue
			}
			resolved := cfg.Resolve(p)
			host := strings.TrimSpace(resolved.GetFirst("hostname"))
			if host == "" {
				host = p
			}
			username := strings.TrimSpace(resolved.GetFirst("user"))
			if username == "" {
				username = userFallback
			}
			clientCfg := SSHBashConfig{
				Alias:                 p,
				Host:                  host,
				Port:                  resolved.ResolvePort(),
				Username:              username,
				PrivateKeyPath:        strings.TrimSpace(resolved.GetFirst("identityfile")),
				InsecureIgnoreHostKey: false,
				KnownHostsPath:        "~/.ssh/known_hosts",
			}
			if _, err := m.AddClient(clientCfg); err != nil && firstErr == nil {
				firstErr = fmt.Errorf("load host %q: %w", p, err)
			}
		}
	}
	if firstErr != nil && m.ClientCount() == 0 {
		return firstErr
	}
	return nil
}

func (m *SSHManager) ClientCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.configs)
}

func (m *SSHManager) ListClients() []SSHClientInfo {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]SSHClientInfo, 0, len(m.configs))
	for key, cfg := range m.configs {
		out = append(out, SSHClientInfo{
			Key:       key,
			Alias:     strings.TrimSpace(cfg.Alias),
			Host:      cfg.Host,
			Username:  cfg.Username,
			Port:      effectiveSSHBashPortFromConfig(&cfg),
			IsCurrent: key == m.currentKey,
			Connected: m.clients[key] != nil,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

func (m *SSHManager) SwitchClient(key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return fmt.Errorf("client key is required")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.configs[key]; !ok {
		return fmt.Errorf("ssh client %q not found", key)
	}
	m.currentKey = key
	m.current = m.clients[key]
	return nil
}

func (m *SSHManager) CurrentClient() (*SSHClient, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.currentKey == "" {
		return nil, "", fmt.Errorf("no ssh client configured")
	}
	client, err := m.ensureClientLocked(m.currentKey)
	if err != nil {
		return nil, "", err
	}
	m.current = client
	return client, m.currentKey, nil
}

func (m *SSHManager) ensureClientLocked(key string) (*SSHClient, error) {
	if cl := m.clients[key]; cl != nil {
		return cl, nil
	}
	cfg, ok := m.configs[key]
	if !ok {
		return nil, fmt.Errorf("ssh client %q not found", key)
	}
	cl, err := NewSSHBashClient(cfg)
	if err != nil {
		return nil, err
	}
	m.clients[key] = cl
	return cl, nil
}

func (m *SSHManager) CloseClient(key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return fmt.Errorf("client key is required")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	cl := m.clients[key]
	if cl == nil {
		return nil
	}
	if err := cl.Close(); err != nil {
		return err
	}
	m.clients[key] = nil
	if m.currentKey == key {
		m.current = nil
	}
	return nil
}

func (m *SSHManager) CloseAll() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	var firstErr error
	for key, cl := range m.clients {
		if cl == nil {
			continue
		}
		if err := cl.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
		m.clients[key] = nil
	}
	m.current = nil
	return firstErr
}

// NewSSHBashClient 校验 [SSHBashConfig]（必填 host、username 与一种认证方式），
// 对 port、TimeoutMS、MaxOutputBytes 的零/无效值写入明确默认值（22、60s、256KiB 等），便于在内存中读回实际使用值。
func NewSSHBashClient(cfg SSHBashConfig) (*SSHClient, error) {
	if err := validateSSHBashConfig(&cfg); err != nil {
		return nil, err
	}
	applySSHBashConfigDefaults(&cfg)
	return &SSHClient{config: cfg}, nil
}

// sshBashConnProfile 描述建连身份（不含每命令的 timeout、输出上限）。
type sshBashConnProfile struct {
	Host                  string
	Port                  int
	Username              string
	PrivateKey            string
	PrivateKeyPath        string
	PrivateKeyPassphrase  string
	Password              string
	InsecureIgnoreHostKey bool
	KnownHostsPath        string
}

func (c *SSHClient) connProfile() sshBashConnProfile {
	return connProfileFromConfig(&c.config)
}

func connProfileFromConfig(cfg *SSHBashConfig) sshBashConnProfile {
	if cfg == nil {
		return sshBashConnProfile{}
	}
	return sshBashConnProfile{
		Host:                  strings.TrimSpace(cfg.Host),
		Port:                  effectiveSSHBashPortFromConfig(cfg),
		Username:              strings.TrimSpace(cfg.Username),
		PrivateKey:            cfg.PrivateKey,
		PrivateKeyPath:        strings.TrimSpace(cfg.PrivateKeyPath),
		PrivateKeyPassphrase:  cfg.PrivateKeyPassphrase,
		Password:              cfg.Password,
		InsecureIgnoreHostKey: cfg.InsecureIgnoreHostKey,
		KnownHostsPath:        strings.TrimSpace(cfg.KnownHostsPath),
	}
}

func (a sshBashConnProfile) equal(b sshBashConnProfile) bool {
	return a.Host == b.Host &&
		a.Port == b.Port &&
		a.Username == b.Username &&
		a.PrivateKey == b.PrivateKey &&
		a.PrivateKeyPath == b.PrivateKeyPath &&
		a.PrivateKeyPassphrase == b.PrivateKeyPassphrase &&
		a.Password == b.Password &&
		a.InsecureIgnoreHostKey == b.InsecureIgnoreHostKey &&
		a.KnownHostsPath == b.KnownHostsPath
}

// SSHBashInput 为单次 [SSHClient.Bash] 的入参，仅包含在远端执行的 shell 命令行。
type SSHBashInput struct {
	Command string `json:"command" jsonschema_description:"The command to run on the remote server (host and credentials are fixed when the tool is registered)."`
}

const (
	DefaultSSHBashTimeout    = 60 * time.Second
	MinSSHBashTimeout        = 500 * time.Millisecond
	MaxSSHBashTimeout        = 24 * time.Hour
	DefaultSSHBashOutputSize = 256 * 1024
	MaxSSHBashOutputSize     = 10 * 1024 * 1024
)

func GenerateSSHBashToolDef(manager *SSHManager) Tool {
	prompt := prompts.LoadString(`Run a single shell command on the pre-configured remote host over SSH. Only the command string is required.`, nil)
	return Tool{
		Name:        "ssh_bash",
		Description: prompt,
		InputSchema: GenerateSchema[SSHBashInput](),
		Function:    manager.Bash,
	}
}

func (m *SSHManager) Bash(ctx context.Context, msg json.RawMessage, onData func(data string)) (string, error) {
	client, key, err := m.CurrentClient()
	if err != nil {
		return "", err
	}
	emitData(onData, fmt.Sprintf("Using SSH client %s", key))
	return client.Bash(ctx, msg, onData)
}

func (c *SSHClient) Bash(ctx context.Context, msg json.RawMessage, onData func(data string)) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	input, err := ParseInput[SSHBashInput](msg)
	if err != nil {
		return "", err
	}
	if err := validateSSHBashInput(input); err != nil {
		return "", err
	}

	timeout := effectiveSSHBashTimeoutFromConfig(&c.config)
	maxOutput := effectiveSSHBashMaxOutputFromConfig(&c.config)
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	profile := c.connProfile()
	addr := net.JoinHostPort(profile.Host, strconv.Itoa(profile.Port))

	// Only hold c.mu while ensuring connection and opening an SSH session.
	// Release c.mu before running the remote command so concurrent sessions can multiplex
	// and Close()/CloseAll() never deadlock waiting on a long-running remote command.
	session, err := c.openSession(runCtx, profile, addr, timeout, onData)
	if err != nil {
		return "", err
	}
	defer session.Close()

	stdoutPipe, err := session.StdoutPipe()
	if err != nil {
		return "", err
	}
	stderrPipe, err := session.StderrPipe()
	if err != nil {
		return "", err
	}

	if err := session.Start(strings.TrimSpace(input.Command)); err != nil {
		return "", err
	}
	emitData(onData, fmt.Sprintf("SSH(%s): %s", addr, input.Command))

	lw := newLimitWriter(maxOutput)
	var dataMu sync.Mutex
	safeOnData := func(data string) {
		if onData == nil {
			return
		}
		dataMu.Lock()
		defer dataMu.Unlock()
		onData(data)
	}

	var streamWG sync.WaitGroup
	streamWG.Add(2)
	go func() {
		defer streamWG.Done()
		streamPipe(stdoutPipe, lw, safeOnData)
	}()
	go func() {
		defer streamWG.Done()
		streamPipe(stderrPipe, lw, safeOnData)
	}()

	waitErr := make(chan error, 1)
	go func() {
		waitErr <- session.Wait()
	}()

	select {
	case err := <-waitErr:
		streamWG.Wait()
		output := lw.String()
		if lw.Truncated() {
			safeOnData("... (output truncated)")
			output += "\n... (output truncated)\n"
		}
		if err != nil {
			return output, err
		}
		return output, nil
	case <-runCtx.Done():
		_ = session.Signal(ssh.SIGTERM)
		_ = session.Close()
		<-waitErr
		streamWG.Wait()
		output := lw.String()
		if output == "" {
			output = "(remote command timed out or cancelled)\n"
		}
		return output, runCtx.Err()
	}
}

func (c *SSHClient) openSession(
	ctx context.Context,
	profile sshBashConnProfile,
	addr string,
	timeout time.Duration,
	onData func(string),
) (*ssh.Session, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c.client != nil && c.profile.equal(profile) {
		if sess, err := c.client.NewSession(); err == nil {
			return sess, nil
		}
		// Existing connection is stale; close and redial once.
		_ = c.client.Close()
		c.client = nil
		c.profile = sshBashConnProfile{}
	}

	emitData(onData, fmt.Sprintf("Connecting SSH %s as %s", addr, profile.Username))
	authMethod, err := buildSSHBashAuthMethod(&c.config)
	if err != nil {
		return nil, err
	}
	hostKeyCallback, err := buildSSHHostKeyCallback(&c.config)
	if err != nil {
		return nil, err
	}
	if err := c.dialLocked(ctx, profile, authMethod, hostKeyCallback, timeout); err != nil {
		return nil, err
	}
	sess, err := c.client.NewSession()
	if err != nil {
		return nil, fmt.Errorf("after dial: %w", err)
	}
	return sess, nil
}

func (c *SSHClient) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.client == nil {
		return nil
	}
	err := c.client.Close()
	c.client = nil
	c.profile = sshBashConnProfile{}
	return err
}

// dialLocked 在已持有 c.mu 时调用。若当前 client 与 profile 一致则复用；否则关闭旧连接并重新拨号。
func (c *SSHClient) dialLocked(
	ctx context.Context,
	profile sshBashConnProfile,
	authMethod ssh.AuthMethod,
	hostKeyCallback ssh.HostKeyCallback,
	timeout time.Duration,
) error {
	if c.client != nil && c.profile.equal(profile) {
		return nil
	}
	if c.client != nil {
		_ = c.client.Close()
		c.client = nil
	}
	c.profile = sshBashConnProfile{}

	addr := net.JoinHostPort(profile.Host, strconv.Itoa(profile.Port))
	clientConfig := &ssh.ClientConfig{
		User:            profile.Username,
		Auth:            []ssh.AuthMethod{authMethod},
		HostKeyCallback: hostKeyCallback,
		Timeout:         timeout,
	}
	dialer := &net.Dialer{Timeout: timeout}
	rawConn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	sshConn, chans, reqs, err := ssh.NewClientConn(rawConn, addr, clientConfig)
	if err != nil {
		_ = rawConn.Close()
		return err
	}
	c.client = ssh.NewClient(sshConn, chans, reqs)
	c.profile = profile
	return nil
}

func validateSSHBashConfig(cfg *SSHBashConfig) error {
	if cfg == nil {
		return fmt.Errorf("ssh config is required")
	}
	if strings.TrimSpace(cfg.Host) == "" {
		return fmt.Errorf("host is required")
	}
	if strings.TrimSpace(cfg.Username) == "" {
		return fmt.Errorf("username is required")
	}
	_, err := buildSSHBashAuthMethod(cfg)
	return err
}

func applySSHBashConfigDefaults(cfg *SSHBashConfig) {
	if cfg.Port <= 0 {
		cfg.Port = 22
	}
	d := effectiveSSHBashTimeoutFromConfig(cfg)
	cfg.TimeoutMS = int(d / time.Millisecond)
	cfg.MaxOutputBytes = effectiveSSHBashMaxOutputFromConfig(cfg)
}

func validateSSHBashInput(input *SSHBashInput) error {
	if input == nil || strings.TrimSpace(input.Command) == "" {
		return fmt.Errorf("command is required")
	}
	return nil
}

func effectiveSSHBashPortFromConfig(cfg *SSHBashConfig) int {
	if cfg == nil || cfg.Port <= 0 {
		return 22
	}
	return cfg.Port
}

func effectiveSSHBashTimeoutFromConfig(cfg *SSHBashConfig) time.Duration {
	d := DefaultSSHBashTimeout
	if cfg != nil && cfg.TimeoutMS > 0 {
		d = time.Duration(cfg.TimeoutMS) * time.Millisecond
	}
	if d < MinSSHBashTimeout {
		d = MinSSHBashTimeout
	}
	if d > MaxSSHBashTimeout {
		d = MaxSSHBashTimeout
	}
	return d
}

func effectiveSSHBashMaxOutputFromConfig(cfg *SSHBashConfig) int {
	limit := DefaultSSHBashOutputSize
	if cfg != nil && cfg.MaxOutputBytes > 0 {
		limit = cfg.MaxOutputBytes
	}
	if limit > MaxSSHBashOutputSize {
		limit = MaxSSHBashOutputSize
	}
	return limit
}

func buildSSHBashAuthMethod(cfg *SSHBashConfig) (ssh.AuthMethod, error) {
	keyContent, err := loadSSHBashPrivateKey(cfg)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(keyContent) != "" {
		var signer ssh.Signer
		passphrase := strings.TrimSpace(cfg.PrivateKeyPassphrase)
		if passphrase != "" {
			signer, err = ssh.ParsePrivateKeyWithPassphrase([]byte(keyContent), []byte(passphrase))
		} else {
			signer, err = ssh.ParsePrivateKey([]byte(keyContent))
		}
		if err != nil {
			return nil, err
		}
		return ssh.PublicKeys(signer), nil
	}

	if strings.TrimSpace(cfg.Password) != "" {
		return ssh.Password(cfg.Password), nil
	}
	return nil, fmt.Errorf("authentication required: provide private_key/private_key_path or password")
}

func loadSSHBashPrivateKey(cfg *SSHBashConfig) (string, error) {
	if cfg == nil {
		return "", nil
	}
	if strings.TrimSpace(cfg.PrivateKey) != "" {
		return cfg.PrivateKey, nil
	}
	if strings.TrimSpace(cfg.PrivateKeyPath) == "" {
		return "", nil
	}
	p := expandHomePath(strings.TrimSpace(cfg.PrivateKeyPath))
	data, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func buildSSHHostKeyCallback(cfg *SSHBashConfig) (ssh.HostKeyCallback, error) {
	if cfg != nil && cfg.InsecureIgnoreHostKey {
		return ssh.InsecureIgnoreHostKey(), nil
	}
	path := ""
	if cfg != nil {
		path = strings.TrimSpace(cfg.KnownHostsPath)
	}
	if path == "" {
		path = "~/.ssh/known_hosts"
	}
	return knownhosts.New(expandHomePath(path))
}

func expandHomePath(path string) string {
	if path == "" || path[0] != '~' {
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
