//go:build !windows

package cli

import (
	"context"
	"os/exec"
)

func editorCommand(ctx context.Context, editor, tfPath string) *exec.Cmd {
	return exec.CommandContext(ctx, "sh", "-c", editor+` "$1"`, "--", tfPath)
}
