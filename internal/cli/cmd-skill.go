package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/hgn/shall-go/skills"
)

// skillTargets are the files that shall skill install writes, relative to the directory, with /
// between the parts and in ascending order. Many agents look in .agents, Claude Code in .claude.
var skillTargets = []string{
	".agents/skills/shall-writing/SKILL.md",
	".claude/skills/shall-writing/SKILL.md",
}

type skillOutput struct {
	Written []string `json:"written"`
}

// cmdSkill implements `shall skill` and `shall skill install [<directory>] [--json]`. Neither
// opens a repository.
// Ref: gzwhngzvxrthhvkw:d71baa2a998952f5d0d88a34ebd0d3c4707f6ce7f9893d3552e00ad8ce007157, qprtwjmhhxhvyzxv:323c4b51906bef506943ffe43ae3bb0d6f9b701a8569655bccff185ec223ed4d
func (a *App) cmdSkill(args []string) (int, error) {
	p, err := ParseFlags(args, []FlagSpec{
		{Name: "json", IsBool: true},
	}, false, a.Stdin, false)
	if err != nil {
		return 2, err
	}
	if len(p.Args) == 0 {
		if p.Bools["json"] {
			return 2, errors.New("shall skill prints plain text and does not support --json")
		}
		outf(a.Stdout, "%s", skills.Rules)
		return 0, nil
	}
	if p.Args[0] != "install" {
		return 2, fmt.Errorf("unknown skill subcommand %q (run shall --help)", p.Args[0])
	}
	if len(p.Args) > 2 {
		return 2, errors.New("skill install takes at most one directory argument")
	}

	dir := a.WorkDir
	if len(p.Args) == 2 {
		dir = p.Args[1]
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(a.WorkDir, dir)
		}
	}
	written, err := installSkill(dir)
	if err != nil {
		return 2, err
	}

	if p.Bools["json"] {
		return 0, WriteJSON(a.Stdout, skillOutput{Written: written})
	}
	if len(written) == 0 {
		outln(a.Stdout, "The skill is already installed.")
	}
	for _, name := range written {
		outf(a.Stdout, "Wrote %s\n", name)
	}
	return 0, nil
}

// installSkill writes the skill file to every target in dir that does not have it yet, and
// returns those. Nothing is written if one target holds something else.
// Ref: gjmnvwygksyrsjgv:f533d88e8a0e5ebbb13bc4f1cc964dbd33da3ddecf9ee053e1836411a05a277d, tpxkwwwyyvprjpzm:c6a4661d45c0d3373f72659d3f8387d4950b36be36efc600543c714db88cbd56, ywhzhjhnjxntnmkh:794ef8560a20c70745d0ec03bd0e2f018588c701874a4cccd866446d4289d877
func installSkill(dir string) ([]string, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return nil, fmt.Errorf("open directory: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", dir)
	}

	var missing, differing []string
	for _, name := range skillTargets {
		exists, same, err := compareSkillFile(filepath.Join(dir, filepath.FromSlash(name)))
		switch {
		case err != nil:
			return nil, err
		case !exists:
			missing = append(missing, name)
		case !same:
			differing = append(differing, name)
		}
	}
	if len(differing) > 0 {
		return nil, fmt.Errorf("nothing written, these files exist with a different content "+
			"(delete them to get the new one): %s", strings.Join(differing, ", "))
	}

	// all directories first, so that one that cannot be made leaves no file behind
	for _, name := range missing {
		sub := filepath.Join(dir, filepath.FromSlash(path.Dir(name)))
		if err := os.MkdirAll(sub, 0755); err != nil {
			return nil, fmt.Errorf("create directory: %w", err)
		}
	}
	written := []string{}
	for _, name := range missing {
		file := filepath.Join(dir, filepath.FromSlash(name))
		// with a link between the two directories, the first file is the second one too
		if _, same, err := compareSkillFile(file); err != nil {
			return nil, err
		} else if same {
			continue
		}
		if err := writeFileAtomic(file, []byte(skills.SkillFile)); err != nil {
			return nil, fmt.Errorf("write %s: %w", name, err)
		}
		written = append(written, name)
	}
	return written, nil
}

// compareSkillFile says whether something is at file, and whether it is the skill file.
func compareSkillFile(file string) (exists, same bool, err error) {
	info, err := os.Stat(file)
	if errors.Is(err, fs.ErrNotExist) {
		// a link that leads nowhere is there all the same, and is not to be replaced
		_, lerr := os.Lstat(file)
		if errors.Is(lerr, fs.ErrNotExist) {
			return false, false, nil
		}
		return true, false, lerr
	}
	if err != nil {
		return false, false, err
	}
	if !info.Mode().IsRegular() {
		return true, false, nil
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return true, false, err
	}
	return true, string(data) == skills.SkillFile, nil
}

// writeFileAtomic writes data to a temporary file next to file and renames it, so that file is
// never half written.
func writeFileAtomic(file string, data []byte) (err error) {
	tmp, err := os.CreateTemp(filepath.Dir(file), "."+filepath.Base(file)+"-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.Remove(tmp.Name()))
		}
	}()
	_, werr := tmp.Write(data)
	// CreateTemp makes the file private
	cherr := tmp.Chmod(0644)
	if err := errors.Join(werr, cherr, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), file)
}
