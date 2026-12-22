//go:build !windows

package sweetcookie

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"time"
)

var execCommandContext = exec.CommandContext

type secretBuffer struct{ bytes.Buffer }

func (b *secretBuffer) Write(p []byte) (int, error) {
	if b.Len()+len(p) > 32768 {
		return 0, &Error{Code: "cookieUnavailable"}
	}
	return b.Buffer.Write(p)
}

func secretCommand(ctx context.Context, name string, args ...string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	// 给权限子进程取消后的管道关闭/Wait 留出时间，不延长请求期限。
	if deadline, ok := ctx.Deadline(); ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(ctx, deadline.Add(-250*time.Millisecond))
		defer cancel()
		if err := ctx.Err(); err != nil {
			return "", err
		}
	}
	command := execCommandContext(ctx, name, args...)
	command.WaitDelay = 250 * time.Millisecond
	var output secretBuffer
	command.Stdout = &output
	command.Stderr = io.Discard
	if err := command.Run(); err != nil {
		clear(output.Bytes())
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if errors.Is(err, exec.ErrNotFound) || os.IsNotExist(err) {
			return "", &Error{Code: "keyringUnavailable"}
		}
		if os.IsPermission(err) {
			return "", &Error{Code: "permissionDenied"}
		}
		return "", &Error{Code: "cookieUnavailable"}
	}
	result := output.String()
	clear(output.Bytes())
	return result, nil
}
