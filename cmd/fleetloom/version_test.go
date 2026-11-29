package main

import (
	"bytes"
	"testing"
)

func TestFormatVersionLine(t *testing.T) {
	t.Parallel()

	cases := []struct {
		ver, rev, want string
	}{
		{"0.1.0-dev", "none", "fleetloom 0.1.0-dev\n"},
		{"0.1.0-dev", "", "fleetloom 0.1.0-dev\n"},
		{"0.1.0", "abc1234", "fleetloom 0.1.0 (abc1234)\n"},
	}
	for _, tc := range cases {
		if got := formatVersionLine(tc.ver, tc.rev); got != tc.want {
			t.Fatalf("formatVersionLine(%q, %q) = %q, want %q", tc.ver, tc.rev, got, tc.want)
		}
	}
}

func TestVersionCmdOutput(t *testing.T) {
	t.Parallel()

	prevVer, prevCommit := version, commit
	t.Cleanup(func() {
		version, commit = prevVer, prevCommit
	})

	version = "1.2.3"
	commit = "deadbee"

	cmd := newVersionCmd()
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	want := "fleetloom 1.2.3 (deadbee)\n"
	if got := buf.String(); got != want {
		t.Fatalf("version output = %q, want %q", got, want)
	}
}
