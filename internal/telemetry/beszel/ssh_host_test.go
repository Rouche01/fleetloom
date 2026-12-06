package beszel

import "testing"

func TestParseSSHGHostname(t *testing.T) {
	t.Parallel()
	out := "user ubuntu\nhostname thinkpad.tail988bc1.ts.net\nport 22\n"
	got := parseSSHGHostname(out)
	if got != "thinkpad.tail988bc1.ts.net" {
		t.Fatalf("got %q", got)
	}
	if parseSSHGHostname("") != "" {
		t.Fatal("expected empty")
	}
	if parseSSHGHostname("Hostname EXAMPLE.COM\n") != "EXAMPLE.COM" {
		t.Fatalf("case-insensitive key: %q", parseSSHGHostname("Hostname EXAMPLE.COM\n"))
	}
}
