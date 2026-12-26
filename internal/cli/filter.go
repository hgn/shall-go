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
// Ref: 2eadf529, 3e7b890c, 4b379921, 29408e4a, 3ef63d70, 4fe74ffe, e4d2829b, 2a692ee9, f68d0eb1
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
