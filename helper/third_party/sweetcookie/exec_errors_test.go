//go:build !windows

package sweetcookie

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestSecretToolMissingIsNotPermissionDenial(t *testing.T) {
	old := execCommandContext
	t.Cleanup(func() { execCommandContext = old })
	execCommandContext = func(ctx context.Context, _ string, _ ...string) *exec.Cmd {
		return exec.CommandContext(ctx, filepath.Join(t.TempDir(), "missing-tool"))
	}
	_, err := secretCommand(context.Background(), "not-real-keyring")
	var fault *Error
	if !errors.As(err, &fault) || fault.Code != "keyringUnavailable" {
		t.Fatalf("tool missing reported as permission denial: %v", err)
	}
}
func TestSecretToolUnknownExitDoesNotInventPermissionDenial(t *testing.T) {
	old := execCommandContext
	t.Cleanup(func() { execCommandContext = old })
	execCommandContext = func(ctx context.Context, _ string, _ ...string) *exec.Cmd {
		command := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestSecretExitFixture$")
		command.Env = append(os.Environ(), "SWEETCOOKIE_EXIT_FIXTURE=1")
		return command
	}
	_, err := secretCommand(context.Background(), "not-real-keyring")
	var fault *Error
	if !errors.As(err, &fault) || fault.Code != "cookieUnavailable" {
		t.Fatalf("unknown tool exit reported as user denial: %v", err)
	}
}
func TestSecretExitFixture(t *testing.T) {
	if os.Getenv("SWEETCOOKIE_EXIT_FIXTURE") != "1" {
		t.Skip("explicit test process")
	}
	os.Exit(7)
}
