package diagnose

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"time"

	"github.com/Rouche01/fleetloom/internal/collect"
	"github.com/Rouche01/fleetloom/internal/inventory"
	"github.com/Rouche01/fleetloom/internal/model"
)

// Runner defaults for diagnose pulls (collector uses 20s / uncapped).
const (
	DefaultTimeout = 60 * time.Second
	MaxOutputBytes = 3 << 20 // 3 MiB Go-side cap
)

// ErrOutputTruncated means stdout hit MaxOutputBytes; partial output may still parse.
var ErrOutputTruncated = errors.New("diagnose SSH output truncated")

const codeTruncatedOutput = "diagnose.truncated.output"

// Puller runs the diagnose script over SSH and parses the result.
type Puller struct {
	// Runner executes the remote script. When nil, CappedSSH is used.
	Runner collect.Runner
	// Timeout for the SSH session (default 60s).
	Timeout time.Duration
	// MaxBytes caps stdout when using CappedSSH (default 3 MiB).
	MaxBytes int64
}

// PullResult is one diagnose SSH pull after parsing.
type PullResult struct {
	Parse  ParseResult
	Script ScriptResult
}

// Pull builds the script, runs it, and parses stdout.
// SSH hard failures return an error. Output truncation still returns a ParseResult
// with a truncation issue so callers can use partial findings.
func (p *Puller) Pull(ctx context.Context, target inventory.SSHTarget, since time.Duration, containers []string, units []string) (PullResult, error) {
	script := BuildScript(since, containers, units)
	runner := p.Runner
	if runner == nil {
		runner = &CappedSSH{
			Timeout:  p.timeout(),
			MaxBytes: p.maxBytes(),
		}
	}

	out, err := runner.Run(ctx, target, script.Script)
	res := PullResult{Script: script}

	if err != nil && !errors.Is(err, ErrOutputTruncated) {
		return res, err
	}

	res.Parse = Parse(out)
	if errors.Is(err, ErrOutputTruncated) {
		res.Parse.Issues = append(res.Parse.Issues, model.NewCollectionIssue(
			codeTruncatedOutput, model.CollectionSeverityWarn,
			"diagnose SSH output hit the local size cap",
			"log window may be incomplete; finding counts are lower bounds",
			"Re-run with a shorter --since window",
			fmt.Sprintf("cap=%d bytes", p.maxBytes()),
		))
	}

	// Surface containers skipped by the script builder as issues.
	for _, name := range script.Skipped {
		res.Parse.Issues = append(res.Parse.Issues, model.NewCollectionIssue(
			"diagnose.container.skipped", model.CollectionSeverityInfo,
			fmt.Sprintf("skipped container %q", name),
			"no docker logs were pulled for this container",
			"Use a valid Docker name ([A-Za-z0-9][A-Za-z0-9_.-]*) or free a slot under the 10-container cap",
			"",
		))
	}
	for _, name := range script.SkippedUnits {
		res.Parse.Issues = append(res.Parse.Issues, model.NewCollectionIssue(
			"diagnose.unit.skipped", model.CollectionSeverityInfo,
			fmt.Sprintf("skipped unit %q", name),
			"no unit-scoped journal was pulled for this unit",
			"Use a valid systemd unit name (*.service|*.timer|*.socket) or free a slot under the 10-unit cap",
			"",
		))
	}

	return res, nil
}

func (p *Puller) timeout() time.Duration {
	if p.Timeout > 0 {
		return p.Timeout
	}
	return DefaultTimeout
}

func (p *Puller) maxBytes() int64 {
	if p.MaxBytes > 0 {
		return p.MaxBytes
	}
	return MaxOutputBytes
}

// CappedSSH is like collect.SystemSSH but with a longer timeout and a stdout byte cap.
// On cap, Run returns partial stdout and ErrOutputTruncated.
type CappedSSH struct {
	Binary   string
	Timeout  time.Duration
	MaxBytes int64
}

// Run implements collect.Runner.
func (s *CappedSSH) Run(ctx context.Context, target inventory.SSHTarget, command string) (string, error) {
	binary := s.Binary
	if binary == "" {
		binary = "ssh"
	}
	timeout := s.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	maxBytes := s.MaxBytes
	if maxBytes <= 0 {
		maxBytes = MaxOutputBytes
	}

	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	args := []string{
		"-o", "BatchMode=yes",
		"-o", "ConnectTimeout=10",
		"-o", "StrictHostKeyChecking=accept-new",
	}
	if target.Port != nil {
		args = append(args, "-p", strconv.Itoa(*target.Port))
	}
	if target.IdentityFile != "" {
		args = append(args, "-i", target.IdentityFile)
	}

	dest := target.Host
	if target.User != "" {
		dest = target.User + "@" + target.Host
	}
	args = append(args, dest, command)

	cmd := exec.CommandContext(runCtx, binary, args...)
	var stdout, stderr bytes.Buffer
	limited := &limitedWriter{limit: maxBytes, buf: &stdout}
	cmd.Stdout = limited
	cmd.Stderr = &stderr

	err := cmd.Run()
	out := stdout.String()

	if limited.truncated {
		return out, fmt.Errorf("%w at %s", ErrOutputTruncated, dest)
	}
	if err != nil {
		detail := stderr.String()
		if detail == "" {
			detail = err.Error()
		}
		if runCtx.Err() == context.DeadlineExceeded {
			return "", fmt.Errorf("ssh timeout to %s: %s", dest, detail)
		}
		return "", fmt.Errorf("ssh to %s failed: %s", dest, detail)
	}
	return out, nil
}

type limitedWriter struct {
	limit     int64
	buf       *bytes.Buffer
	written   int64
	truncated bool
}

func (w *limitedWriter) Write(p []byte) (int, error) {
	if w.truncated {
		return len(p), nil // drain so the remote is not blocked on a short write
	}
	remain := w.limit - w.written
	if remain <= 0 {
		w.truncated = true
		return len(p), nil
	}
	if int64(len(p)) > remain {
		_, _ = w.buf.Write(p[:remain])
		w.written += remain
		w.truncated = true
		return len(p), nil
	}
	n, err := w.buf.Write(p)
	w.written += int64(n)
	return n, err
}

// Ensure limitedWriter satisfies io.Writer.
var _ io.Writer = (*limitedWriter)(nil)
