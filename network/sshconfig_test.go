package network

import "testing"

func TestParseAndResolveSSHConfig(t *testing.T) {
	cfgText := `
# global
ServerAliveInterval 30
IdentityFile ~/.ssh/id_global

Host *.prod !bastion.prod
  User deploy
  Port 2222
  IdentityFile ~/.ssh/id_prod

Host bastion.prod
  HostName 10.0.0.2
  User jump
  Port 22

Host api.prod
  HostName 10.0.0.10
`
	cfg, err := ParseSSHConfig(cfgText)
	if err != nil {
		t.Fatalf("ParseSSHConfig error: %v", err)
	}

	r := cfg.Resolve("api.prod")
	if got := r.GetFirst("user"); got != "deploy" {
		t.Fatalf("user = %q, want deploy", got)
	}
	if got := r.ResolvePort(); got != 2222 {
		t.Fatalf("port = %d, want 2222", got)
	}
	if got := r.GetFirst("hostname"); got != "10.0.0.10" {
		t.Fatalf("hostname = %q, want 10.0.0.10", got)
	}
	ids := r.Values["identityfile"]
	if len(ids) != 2 {
		t.Fatalf("identityfile count = %d, want 2", len(ids))
	}
}

func TestHostNegationAndFallback(t *testing.T) {
	cfgText := `
Host *.prod !bastion.prod
  User deploy

Host bastion.prod
  User jump
`
	cfg, err := ParseSSHConfig(cfgText)
	if err != nil {
		t.Fatalf("ParseSSHConfig error: %v", err)
	}

	b := cfg.Resolve("bastion.prod")
	if got := b.GetFirst("user"); got != "jump" {
		t.Fatalf("user = %q, want jump", got)
	}
}

func TestSplitSSHDirective(t *testing.T) {
	k, v, ok := splitSSHDirective("Port 2222")
	if !ok || k != "Port" || v != "2222" {
		t.Fatalf("unexpected parse result: ok=%v k=%q v=%q", ok, k, v)
	}
	k, v, ok = splitSSHDirective("Port=22")
	if !ok || k != "Port" || v != "22" {
		t.Fatalf("unexpected parse result: ok=%v k=%q v=%q", ok, k, v)
	}
}

