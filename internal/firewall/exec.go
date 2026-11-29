package firewall

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const cmdTimeout = 8 * time.Second

// execCmd runs one command and returns its combined output. Tests replace it.
var execCmd = func(ctx context.Context, timeout time.Duration, stdin, name string, args ...string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(cctx, name, args...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// look finds a system tool. Tests replace it.
var look = func(name string) string {
	for _, dir := range []string{"/usr/sbin", "/sbin", "/usr/bin", "/bin"} {
		path := filepath.Join(dir, name)
		if st, err := os.Stat(path); err == nil && !st.IsDir() {
			return path
		}
	}
	if path, err := exec.LookPath(name); err == nil {
		return path
	}
	return ""
}

func run(ctx context.Context, name string, args ...string) error {
	return runFor(ctx, cmdTimeout, "", name, args...)
}

func runStdin(ctx context.Context, name, script string, args ...string) error {
	return runFor(ctx, cmdTimeout, script, name, args...)
}

func runFor(ctx context.Context, timeout time.Duration, stdin, name string, args ...string) error {
	out, err := execCmd(ctx, timeout, stdin, name, args...)
	if err != nil {
		msg := strings.TrimSpace(out)
		if msg == "" {
			return err
		}
		return fmt.Errorf("%s", msg)
	}
	return nil
}

func runQuiet(ctx context.Context, name string, args ...string) {
	_ = run(ctx, name, args...)
}

func output(ctx context.Context, name string, args ...string) (string, error) {
	return execCmd(ctx, cmdTimeout, "", name, args...)
}
