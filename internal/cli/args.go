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

	readStdin := func() (string, error) {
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

	endOfFlags := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if endOfFlags {
			p.Args = append(p.Args, arg)
			continue
		}
		if arg == "--" {
			endOfFlags = true
			continue
		}
		if arg == "-" {
			if resolveStdinForArgs {
				val, err := readStdin()
				if err != nil {
					return nil, err
				}
				p.Args = append(p.Args, val)
			} else {
				p.Args = append(p.Args, arg)
			}
			continue
		}
		if !strings.HasPrefix(arg, "-") {
			p.Args = append(p.Args, arg)
			continue
		}

		// Parse flag name and optional "=value"
		var name, val string
		hasEq := false
		if strings.HasPrefix(arg, "--") {
			rest := arg[2:]
			if eq := strings.IndexByte(rest, '='); eq >= 0 {
				name = rest[:eq]
				val = rest[eq+1:]
				hasEq = true
			} else {
				name = rest
			}
		} else {
			// Short flag like -m or -h
			rest := arg[1:]
			if eq := strings.IndexByte(rest, '='); eq >= 0 {
				name = rest[:eq]
				val = rest[eq+1:]
				hasEq = true
			} else {
				name = rest
			}
		}

		if spec, ok := specMap[name]; ok {
			if spec.IsBool {
				if p.Bools[name] {
					return nil, fmt.Errorf("option --%s given twice", name)
				}
				if hasEq {
					return nil, fmt.Errorf("boolean option --%s does not take a value", name)
				}
				p.Bools[name] = true
				continue
			}
			if !spec.Repeatable {
				if _, dup := p.Flags[name]; dup {
					return nil, fmt.Errorf("option --%s given twice", name)
				}
			}
			if !hasEq {
				if i+1 >= len(args) {
					return nil, fmt.Errorf("option %s requires a value", arg)
				}
				i++
				val = args[i]
			}
			if val == "-" {
				s, err := readStdin()
				if err != nil {
					return nil, err
				}
				val = s
			}
			if spec.Repeatable {
				p.MultiFlags[name] = append(p.MultiFlags[name], val)
			}
			p.Flags[name] = val
			continue
		}

		if allowCustom && core.IsValidCustomFieldName(name) {
			if _, dup := p.CustomFlags[name]; dup {
				return nil, fmt.Errorf("option --%s given twice", name)
			}
			if !hasEq {
				if i+1 >= len(args) {
					return nil, fmt.Errorf("option --%s requires a value", name)
				}
				i++
				val = args[i]
			}
			if val == "-" {
				s, err := readStdin()
				if err != nil {
					return nil, err
				}
				val = s
			}
			p.CustomFlags[name] = val
			continue
		}

		return nil, fmt.Errorf("unknown option %s", arg)
	}

	return p, nil
}
