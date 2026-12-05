package diagnose

import (
	"bytes"
	"strings"
	"testing"
)

func TestLimitedWriterTruncatesAndDrains(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	w := &limitedWriter{limit: 8, buf: &buf}

	n, err := w.Write([]byte("abcdefghij")) // 10 bytes → keep 8
	if err != nil || n != 10 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if !w.truncated || buf.String() != "abcdefgh" {
		t.Fatalf("buf=%q truncated=%v", buf.String(), w.truncated)
	}
	n, err = w.Write([]byte("MORE"))
	if err != nil || n != 4 {
		t.Fatalf("drain n=%d err=%v", n, err)
	}
	if buf.String() != "abcdefgh" {
		t.Fatalf("buf grew after truncate: %q", buf.String())
	}
}

func TestDefaultPullerTimeoutAndCap(t *testing.T) {
	t.Parallel()

	var p Puller
	if p.timeout() != DefaultTimeout {
		t.Fatalf("timeout=%v", p.timeout())
	}
	if p.maxBytes() != MaxOutputBytes {
		t.Fatalf("maxBytes=%d", p.maxBytes())
	}
	p.Timeout = 10
	p.MaxBytes = 100
	if p.timeout() != 10 || p.maxBytes() != 100 {
		t.Fatal("overrides not applied")
	}
	if !strings.Contains(ErrOutputTruncated.Error(), "truncated") {
		t.Fatal(ErrOutputTruncated)
	}
}
