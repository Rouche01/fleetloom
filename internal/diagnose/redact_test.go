package diagnose_test

import (
	"strings"
	"testing"

	"github.com/Rouche01/fleetloom/internal/diagnose"
)

func TestRedactKinds(t *testing.T) {
	t.Parallel()

	cases := []struct {
		kind string
		in   string
		want string // substring that must appear; raw secret that must not
		leak string
	}{
		{
			kind: "jwt",
			in:   `auth token eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c ok`,
			want: "[redacted:jwt]",
			leak: "eyJhbGciOiJIUzI1NiJ9",
		},
		{
			kind: "authorization",
			in:   `proxy Authorization: Bearer sk-live-abc123xyz789`,
			want: "Authorization: [redacted:authorization]",
			leak: "sk-live-abc123xyz789",
		},
		{
			kind: "cookie",
			in:   `upstream Cookie: session=abc; Path=/`,
			want: "Cookie: [redacted:cookie]",
			leak: "session=abc",
		},
		{
			kind: "set-cookie",
			in:   `Set-Cookie: sid=deadbeef; HttpOnly`,
			want: "Set-Cookie: [redacted:cookie]",
			leak: "deadbeef",
		},
		{
			kind: "bearer",
			in:   `using Bearer eyJother.notajwt.tokenvaluehere`,
			want: "Bearer [redacted:token]",
			leak: "tokenvaluehere",
		},
		{
			kind: "url-creds-postgres",
			in:   `dsn=postgres://app:s3cret@db.internal:5432/app`,
			want: "[redacted:url-creds]@",
			leak: "s3cret",
		},
		{
			kind: "url-creds-https",
			in:   `fetch https://alice:s3cretPass@api.example.com/v1`,
			want: "[redacted:url-creds]@",
			leak: "s3cretPass",
		},
		{
			kind: "aws-key",
			in:   `using key AKIAIOSFODNN7EXAMPLE for s3`,
			want: "[redacted:aws-key]",
			leak: "AKIAIOSFODNN7EXAMPLE",
		},
		{
			kind: "password=",
			in:   `config password=hunter2 redis up`,
			want: "password=[redacted:secret]",
			leak: "hunter2",
		},
		{
			kind: "secret:",
			in:   `env SECRET: "top-secret-value"`,
			want: "SECRET:[redacted:secret]",
			leak: "top-secret-value",
		},
		{
			kind: "api_key",
			in:   `api_key=sk_test_abcdefghijklmnopqrstuvwxyz`,
			want: "api_key=[redacted:secret]",
			leak: "sk_test_abcdefghijklmnopqrstuvwxyz",
		},
		{
			kind: "private-key-block",
			in:   "-----BEGIN RSA PRIVATE KEY-----\nMIIEowIBAAKCAQEA0Z3VS5JJcds3xfn/ygWyF6PZGFw=\n-----END RSA PRIVATE KEY-----",
			want: "[redacted:private-key]",
			leak: "MIIEowIBAAKCAQEA0Z3VS5JJcds3xfn",
		},
		{
			kind: "email",
			in:   `notify ops@example.com about disk`,
			want: "[redacted:email]",
			leak: "ops@example.com",
		},
		{
			kind: "ipv4",
			in:   `connect to 192.168.10.42:5432 failed`,
			want: "[redacted:ipv4]",
			leak: "192.168.10.42",
		},
		{
			kind: "ipv6",
			in:   `peer [2001:db8::1] timed out`,
			want: "[redacted:ipv6]",
			leak: "2001:db8::1",
		},
		{
			kind: "sshd-invalid-user",
			in:   `sshd[12]: Invalid user admin from 10.0.0.5 port 22`,
			want: "Invalid user [redacted:username]",
			leak: " admin ",
		},
		{
			kind: "sshd-failed-password",
			in:   `sshd[12]: Failed password for root from 10.0.0.5 port 22`,
			want: "Failed password for [redacted:username]",
			leak: " for root ",
		},
		{
			kind: "sshd-failed-invalid-user",
			in:   `sshd[12]: Failed password for invalid user deploy from 10.0.0.5 port 22`,
			want: "Failed password for invalid user [redacted:username]",
			leak: " deploy ",
		},
	}

	for _, tc := range cases {
		t.Run(tc.kind, func(t *testing.T) {
			t.Parallel()
			got := diagnose.Redact(tc.in)
			if !strings.Contains(got, tc.want) {
				t.Fatalf("Redact(%q)=\n%q\nwant substring %q", tc.in, got, tc.want)
			}
			if strings.Contains(got, strings.TrimSpace(tc.leak)) {
				t.Fatalf("Redact(%q)=\n%q\nstill contains leak %q", tc.in, got, tc.leak)
			}
		})
	}
}

func TestRedactLeavesBenignLinesAlone(t *testing.T) {
	t.Parallel()

	benign := []string{
		`Out of memory: Killed process 1234 (postgres) total-vm:2048000kB`,
		`EXT4-fs error (device sda1): ext4_find_entry:1454`,
		`unit postgres.service entered failed state`,
		`No space left on device`,
		`kernel: segfault at 0 ip 00007f8a`,
		`docker: container nginx restarting`,
		`version 1.2.3 released`, // not an IPv4
		`load average: 0.42, 0.38, 0.35`,
	}
	for _, line := range benign {
		if got := diagnose.Redact(line); got != line {
			t.Errorf("benign line changed:\n in=%q\nout=%q", line, got)
		}
	}
}

func TestRedactAllAndEmpty(t *testing.T) {
	t.Parallel()

	if diagnose.RedactAll(nil) != nil {
		t.Fatal("nil in → nil out")
	}
	got := diagnose.RedactAll([]string{
		`password=hunter2`,
		`ok line`,
	})
	if got[0] != "password=[redacted:secret]" {
		t.Fatalf("got[0]=%q", got[0])
	}
	if got[1] != "ok line" {
		t.Fatalf("got[1]=%q", got[1])
	}
}

func TestRedactMultipleSecretsOnOneLine(t *testing.T) {
	t.Parallel()

	in := `user ops@example.com password=hunter2 host=10.1.2.3 Bearer sk-abcdefghijklmnopqrst`
	got := diagnose.Redact(in)
	for _, leak := range []string{"ops@example.com", "hunter2", "10.1.2.3", "sk-abcdefghijklmnopqrst"} {
		if strings.Contains(got, leak) {
			t.Fatalf("leak %q still in %q", leak, got)
		}
	}
	for _, kind := range []string{"email", "secret", "ipv4", "token"} {
		if !strings.Contains(got, "[redacted:"+kind+"]") {
			t.Fatalf("missing [redacted:%s] in %q", kind, got)
		}
	}
}

func TestContainsRedaction(t *testing.T) {
	t.Parallel()
	if !diagnose.ContainsRedaction("x [redacted:email] y") {
		t.Fatal("expected true")
	}
	if diagnose.ContainsRedaction("clean title") {
		t.Fatal("expected false")
	}
}
