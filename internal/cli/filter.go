package cli

import (
	"errors"
	"fmt"

	"cel.dev/cel-go/cel"
)

const (
	maxFilterLength = 4096
	maxFilterCost   = 100000
)

// compileCELFilter compiles a CEL expression operating on variable `req` (dyn map).
// Ref: jytxznjsrxxsskpr:6a319a5a5646613a917b7935ca6eaff8585331f3ae7634e57d84d3d3a94bd462, kyqvrsgwgxhqxwqw:fee1da178e4880a4a6daf3d079bee4aba2f889c30ceb494d9a6270eda6ee79ff, mvkqssjhszypxxwh:fff8a69ac9180ecbcd1c3d9f8ed81200faaf119efcda6157ba013a5e6648aafe, jsmgrymtmkmwkyqv:09fd69184ce825eae96c093117cd3172419d62c11bcaf9046167171a65cbd355, kyzpkxqgxrzsrxjs:68f16321f5b91d1ed5b19be989138d4ccac9aa9cd9f9c0e5f0967226b7d02c75, mzyqmzzyhxrqkspm:69d5d3a22a0585270501cb83bd4beffc4c90667c2b0de6bb0c0b67d8273cf749, ymxjrjsvvmjrjmrw:70e1433f4608958704980f3a5c388e14ddcc062fc85fabdc8fb9868c3dd6bd13, jtpsjyysnsmxrkyx:55c528f95a1d4203c661936607ba03753d14892e998e2bead05e4f7b22299216, zprxgyvhpwtnswvm:b14de2b5b4cde49183eea126edd95941e25851c23a6a18bb69387fe64b6aaeb5
func compileCELFilter(expr string) (func(map[string]any) (bool, error), error) {
	if len(expr) > maxFilterLength {
		return nil, fmt.Errorf("filter expression exceeds maximum length of %d characters", maxFilterLength)
	}
	env, err := cel.NewEnv(
		cel.Variable("req", cel.DynType),
	)
	if err != nil {
		return nil, fmt.Errorf("CEL init: %w", err)
	}
	ast, iss := env.Compile(expr)
	if iss.Err() != nil {
		return nil, fmt.Errorf("invalid filter: %w", iss.Err())
	}
	prg, err := env.Program(ast, cel.CostLimit(maxFilterCost))
	if err != nil {
		return nil, fmt.Errorf("compile filter: %w", err)
	}
	return func(req map[string]any) (bool, error) {
		out, _, err := prg.Eval(map[string]any{"req": req})
		if err != nil {
			return false, fmt.Errorf("filter evaluation error: %w", err)
		}
		b, ok := out.Value().(bool)
		if !ok {
			return false, errors.New("filter expression did not evaluate to a boolean")
		}
		return b, nil
	}, nil
}
