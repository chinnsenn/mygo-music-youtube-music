//go:build !windows

package sweetcookie

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestPermissionCommandCancellationReapsChild(t *testing.T) {
	old := execCommandContext
	t.Cleanup(func() { execCommandContext = old })
	readyReader, readyWriter, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer readyReader.Close()
	defer readyWriter.Close()
	blockReader, blockWriter, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer blockReader.Close()
	defer blockWriter.Close()
	var command *exec.Cmd
	execCommandContext = func(ctx context.Context, _ string, _ ...string) *exec.Cmd {
		command = exec.CommandContext(ctx, os.Args[0], "-test.run=^TestSyntheticBlockedSecretTool$")
		command.Env = append(os.Environ(), "SWEETCOOKIE_BLOCKED_SECRET_FIXTURE=1")
		command.ExtraFiles = []*os.File{readyWriter, blockReader}
		return command
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	result := make(chan error, 1)
	go func() { _, err := secretCommand(ctx, "synthetic-permission-tool"); result <- err }()
	var ready [1]byte
	if _, err := io.ReadFull(readyReader, ready[:]); err != nil {
		t.Fatal(err)
	}
	cancel()
	if err := <-result; !errors.Is(err, context.Canceled) || command == nil || command.ProcessState == nil || command.ProcessState.Success() {
		t.Fatalf("permission process not reaped: %v", err)
	}
}
func TestSyntheticBlockedSecretTool(t *testing.T) {
	if os.Getenv("SWEETCOOKIE_BLOCKED_SECRET_FIXTURE") != "1" {
		t.Skip("explicit process fixture")
	}
	ready := os.NewFile(3, "fixture-ready")
	block := os.NewFile(4, "fixture-block")
	_, _ = ready.Write([]byte{1})
	_ = ready.Close()
	_, _ = io.Copy(io.Discard, block)
	_ = block.Close()
	os.Exit(0)
}
