package updater

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

type Result struct {
	Out  string
	Err  string
	Code int
}
type Runner interface {
	Capture(context.Context, string, ...string) Result
	Interactive(context.Context, io.Reader, io.Writer, io.Writer, string, ...string) error
}
type ExecRunner struct{}

func (ExecRunner) Capture(ctx context.Context, name string, args ...string) Result {
	cmd := exec.CommandContext(ctx, name, args...)
	// Do not wait indefinitely for output pipes inherited by subprocesses after
	// cancelling a background check to open the interactive updater.
	cmd.WaitDelay = 2 * time.Second
	cmd.Env = machineEnv()
	var out, stderr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		code = -1
		if e, ok := err.(*exec.ExitError); ok {
			code = e.ExitCode()
		}
		if stderr.Len() == 0 {
			stderr.WriteString(err.Error())
		}
	}
	return Result{out.String(), stderr.String(), code}
}
func (ExecRunner) Interactive(ctx context.Context, in io.Reader, out, stderr io.Writer, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = in
	cmd.Stdout = out
	cmd.Stderr = stderr
	return cmd.Run()
}
func machineEnv() []string {
	var env []string
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "LC_ALL=") && !strings.HasPrefix(v, "LANGUAGE=") && !strings.HasPrefix(v, "LANG=") && !strings.HasPrefix(v, "DNF5_FORCE_INTERACTIVE=") {
			env = append(env, v)
		}
	}
	return append(env, "LC_ALL=C", "LANG=C", "LANGUAGE=C", "DNF5_FORCE_INTERACTIVE=0")
}
func resultError(name string, r Result) error {
	return fmt.Errorf("%s (exit %d): %s", name, r.Code, strings.TrimSpace(r.Err))
}
