package ui

import (
	"bytes"
	"os"
	"testing"
)

func TestEnabled_nonFileWriter(t *testing.T) {
	if Enabled(&bytes.Buffer{}) {
		t.Fatal("Expected Enabled(bytes.Buffer) == false")
	}
}

func TestEnabled_NO_COLOR(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	t.Setenv("FORCE_COLOR", "")
	if Enabled(os.Stdout) {
		t.Fatal("Expected Enabled=false when NO_COLOR is set")
	}
}

func TestEnabled_FORCE_COLOR_zero(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("FORCE_COLOR", "0")
	if Enabled(os.Stdout) {
		t.Fatal("Expected Enabled=false when FORCE_COLOR=0")
	}
}

func TestStyle_disabledIsPlain(t *testing.T) {
	s := Style{enabled: false}
	in := "hello"
	if got := s.Bold(in); got != in {
		t.Fatalf("Bold: got %q want %q", got, in)
	}
	if got := s.Dim(in); got != in {
		t.Fatalf("Dim: got %q want %q", got, in)
	}
	if got := s.Success(in); got != in {
		t.Fatalf("Success: got %q want %q", got, in)
	}
	if got := s.Warn(in); got != in {
		t.Fatalf("Warn: got %q want %q", got, in)
	}
	if got := s.Error(in); got != in {
		t.Fatalf("Error: got %q want %q", got, in)
	}
	if got := s.Accent(in); got != in {
		t.Fatalf("Accent: got %q want %q", got, in)
	}
}

func TestStyle_enabledWrapsANSI(t *testing.T) {
	s := Style{enabled: true}
	cases := []struct {
		name string
		got  string
		code string
	}{
		{"Bold", s.Bold("x"), "1"},
		{"Dim", s.Dim("x"), "2"},
		{"Success", s.Success("x"), "32"},
		{"Warn", s.Warn("x"), "33"},
		{"Error", s.Error("x"), "31"},
		{"Accent", s.Accent("x"), "36"},
	}
	for _, tc := range cases {
		want := "\x1b[" + tc.code + "m" + "x" + "\x1b[0m"
		if tc.got != want {
			t.Fatalf("%s: got %q want %q", tc.name, tc.got, want)
		}
	}
}

func TestStyle_emptyPassthrough(t *testing.T) {
	s := Style{enabled: true}
	if got := s.Bold(""); got != "" {
		t.Fatalf("Bold empty: got %q", got)
	}
}

func TestFor_bufferDisabled(t *testing.T) {
	s := For(&bytes.Buffer{})
	if s.enabled {
		t.Fatal("For(buffer) should be disabled")
	}
	if got := s.Error("fail"); got != "fail" {
		t.Fatalf("got %q want plain", got)
	}
}
