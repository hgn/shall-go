//go:build windows

package cli

import (
	"context"
	"fmt"
	"os/exec"
	"syscall"
)

func editorCommand(ctx context.Context, editor, tfPath string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "cmd.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CmdLine: fmt.Sprintf(`cmd.exe /C %s "%s"`, editor, tfPath),
	}
	return cmd
}
