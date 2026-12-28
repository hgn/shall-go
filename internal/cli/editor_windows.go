//go:build windows

package cli

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/hgn/shall-go/internal/gitx"
)

func findGitSh(ctx context.Context) string {
	// Derive Git installation prefix from `git --exec-path`
	// (typically <prefix>/mingw64/libexec/git-core -> <prefix>/bin/sh.exe or <prefix>/usr/bin/sh.exe).
	if out, err := gitx.RunContext(ctx, "", nil, "--exec-path"); err == nil {
		if p := searchGitShFromDir(strings.TrimSpace(out)); p != "" {
			return p
		}
	}
	// Fallback: derive Git installation prefix from git.exe on PATH.
	if gitPath, err := exec.LookPath("git"); err == nil {
		if resolved, rerr := filepath.EvalSymlinks(gitPath); rerr == nil {
			gitPath = resolved
		}
		if p := searchGitShFromDir(filepath.Dir(gitPath)); p != "" {
			return p
		}
	}
	if shPath, err := exec.LookPath("sh"); err == nil {
		return shPath
	}
	return "sh"
}

func searchGitShFromDir(start string) string {
	dir := filepath.Clean(start)
	for range 5 {
		for _, rel := range []string{
			filepath.Join("bin", "sh.exe"),
			filepath.Join("usr", "bin", "sh.exe"),
		} {
			cand := filepath.Join(dir, rel)
			if info, err := os.Stat(cand); err == nil && !info.IsDir() {
				return cand
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return ""
}

func editorCommand(ctx context.Context, editor, tfPath string) *exec.Cmd {
	shPath := findGitSh(ctx)
	cmd := exec.CommandContext(ctx, shPath, "-c", editor+` "$1"`, "--", tfPath)
	shDir := filepath.Dir(shPath)
	if filepath.IsAbs(shDir) {
		cmd.Env = prependPathEnv(os.Environ(), shDir)
	}
	return cmd
}

func prependPathEnv(env []string, dir string) []string {
	out := make([]string, 0, len(env)+1)
	found := false
	for _, kv := range env {
		k, v, ok := strings.Cut(kv, "=")
		if ok && strings.EqualFold(k, "PATH") {
			out = append(out, k+"="+dir+string(os.PathListSeparator)+v)
			found = true
			continue
		}
		out = append(out, kv)
	}
	if !found {
		out = append(out, "PATH="+dir)
	}
	return out
}
