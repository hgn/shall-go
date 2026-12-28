package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/hgn/shall-go/internal/core"
)

// FlagSpec defines an expected CLI flag.
type FlagSpec struct {
	Name       string // without leading dashes, e.g. "text", "json", "m"
	IsBool     bool
	Repeatable bool // only true for --mine-term and --theirs-term (zvkmsngpvmjqgsww:49531fe3443203f8fccdf80f4c599006a998cc66c4991f397e2622676b9f144e)
}

// ParsedArgs holds parsed options and positional arguments.
type ParsedArgs struct {
	Flags       map[string]string   // value flags
	MultiFlags  map[string][]string // repeatable value flags
	Bools       map[string]bool     // boolean flags
	CustomFlags map[string]string   // --x-... flags
	Args        []string            // positional arguments
	StdinUsed   bool
}

// HasFlag returns true if a value flag was explicitly provided.
func (p *ParsedArgs) HasFlag(name string) bool {
	_, ok := p.Flags[name]
	return ok
}

// decides reports whether an option decides a conflict.
func (p *ParsedArgs) decides() bool {
	return p.HasFlag("mine") || p.HasFlag("theirs") ||
		len(p.MultiFlags["mine-term"]) > 0 || len(p.MultiFlags["theirs-term"]) > 0
}

// withoutDecisions returns the arguments without the options that decide conflicts.
func (p *ParsedArgs) withoutDecisions() *ParsedArgs {
	kept := &ParsedArgs{Flags: map[string]string{}, Bools: p.Bools, Args: p.Args}
	if m, ok := p.Flags["m"]; ok {
		kept.Flags["m"] = m
	}
	return kept
}

// ParseFlags parses args in any order, supporting --name value, --name=value, -m value, -m=value,
// rejecting unknown or duplicate flags (zvkmsngpvmjqgsww:49531fe3443203f8fccdf80f4c599006a998cc66c4991f397e2622676b9f144e), and supporting "-" from stdin at most once (txnmskzhphhxspsp:e10d6541845185f4f1400b1085d167f838663f4c28f26c86fca9fc42d2b4e28f).
// Ref: jnvnmshzkmsqqzrz, zvkmsngpvmjqgsww, txnmskzhphhxspsp
func ParseFlags(args []string, specs []FlagSpec, allowCustom bool, stdin io.Reader, resolveStdinForArgs bool) (*ParsedArgs, error) {
	specMap := make(map[string]FlagSpec, len(specs))
	for _, s := range specs {
		specMap[s.Name] = s
	}

	p := &ParsedArgs{
		Flags:       make(map[string]string),
		MultiFlags:  make(map[string][]string),
		Bools:       make(map[string]bool),
		CustomFlags: make(map[string]string),
	}

	endOfFlags := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if endOfFlags || (!strings.HasPrefix(arg, "-") && arg != "-") {
			p.Args = append(p.Args, arg)
			continue
		}
		if arg == "--" {
			endOfFlags = true
			continue
		}
		if arg == "-" {
			if err := appendStdinArg(p, stdin, resolveStdinForArgs); err != nil {
				return nil, err
			}
			continue
		}
		nextIdx, err := parseOneFlag(p, args, i, specMap, allowCustom, stdin)
		if err != nil {
			return nil, err
		}
		i = nextIdx
	}
	return p, nil
}

func readStdinOnce(p *ParsedArgs, stdin io.Reader) (string, error) {
	if p.StdinUsed {
		return "", errors.New("standard input (-) can only be used once per command")
	}
	p.StdinUsed = true
	if stdin == nil {
		return "", errors.New("no standard input available")
	}
	b, err := io.ReadAll(stdin)
	if err != nil {
		return "", fmt.Errorf("reading standard input: %w", err)
	}
	return string(b), nil
}

func appendStdinArg(p *ParsedArgs, stdin io.Reader, resolve bool) error {
	if !resolve {
		p.Args = append(p.Args, "-")
		return nil
	}
	val, err := readStdinOnce(p, stdin)
	if err != nil {
		return err
	}
	p.Args = append(p.Args, val)
	return nil
}

func splitFlagToken(arg string) (name, val string, hasEq bool) {
	rest := arg[1:]
	if strings.HasPrefix(arg, "--") {
		rest = arg[2:]
	}
	if eq := strings.IndexByte(rest, '='); eq >= 0 {
		return rest[:eq], rest[eq+1:], true
	}
	return rest, "", false
}

func consumeFlagValue(p *ParsedArgs, args []string, idx int, argName, val string, hasEq bool, stdin io.Reader) (string, int, error) {
	if !hasEq {
		if idx+1 >= len(args) {
			return "", idx, fmt.Errorf("option %s requires a value", argName)
		}
		idx++
		val = args[idx]
	}
	if val == "-" {
		s, err := readStdinOnce(p, stdin)
		if err != nil {
			return "", idx, err
		}
		val = s
	}
	return val, idx, nil
}

func parseOneFlag(p *ParsedArgs, args []string, i int, specMap map[string]FlagSpec, allowCustom bool, stdin io.Reader) (int, error) {
	arg := args[i]
	name, val, hasEq := splitFlagToken(arg)

	if spec, ok := specMap[name]; ok {
		if spec.IsBool {
			if p.Bools[name] {
				return i, fmt.Errorf("option --%s given twice", name)
			}
			if hasEq {
				return i, fmt.Errorf("boolean option --%s does not take a value", name)
			}
			p.Bools[name] = true
			return i, nil
		}
		if !spec.Repeatable {
			if _, dup := p.Flags[name]; dup {
				return i, fmt.Errorf("option --%s given twice", name)
			}
		}
		v, nextIdx, err := consumeFlagValue(p, args, i, arg, val, hasEq, stdin)
		if err != nil {
			return i, err
		}
		if spec.Repeatable {
			p.MultiFlags[name] = append(p.MultiFlags[name], v)
		}
		p.Flags[name] = v
		return nextIdx, nil
	}

	if allowCustom && core.IsValidCustomFieldName(name) {
		if _, dup := p.CustomFlags[name]; dup {
			return i, fmt.Errorf("option --%s given twice", name)
		}
		v, nextIdx, err := consumeFlagValue(p, args, i, "--"+name, val, hasEq, stdin)
		if err != nil {
			return i, err
		}
		p.CustomFlags[name] = v
		return nextIdx, nil
	}

	return i, fmt.Errorf("unknown option %s", arg)
}
