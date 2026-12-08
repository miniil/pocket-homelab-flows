package server

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/abjelosevic88/pocket-homelab-flows/internal/flow"
	"github.com/dop251/goja"
)

const (
	jsTimeout       = 5 * time.Second
	jsMaxSourceSize = 64 << 10
	jsMaxOutputSize = 128 << 10
)

func (s *Server) stepJavaScript(
	ctx context.Context,
	cfg map[string]string,
	v flow.Vars,
) (map[string]any, string, error) {

	code := strings.TrimSpace(cfg["code"])

	if code == "" {
		return nil, "", permanent("JavaScript code is empty")
	}

	if len(code) > jsMaxSourceSize {
		return nil, "", permanent("JavaScript code is too large")
	}

	// Create an isolated JavaScript runtime.
	vm := goja.New()
	vm.SetMaxCallStackSize(512)

	// Limit execution time.
	ctx, cancel := context.WithTimeout(ctx, jsTimeout)
	defer cancel()

	stop := context.AfterFunc(ctx, func() {
		vm.Interrupt("JavaScript execution timed out")
	})
	defer stop()

	// Expose workflow variables as JSON data.
	data, err := json.Marshal(v)
	if err != nil {
		return nil, "", permanent("cannot encode workflow variables: %v", err)
	}

	if err := vm.Set("__input", string(data)); err != nil {
		return nil, "", permanent("%v", err)
	}

	_, err = vm.RunString(`
		const input = JSON.parse(__input);
		const trigger = input.trigger;
		const steps = input.steps;
	`)

	if err != nil {
		return nil, "", permanent("%v", err)
	}

	// Execute the user script and serialize its result.
	result, err := vm.RunString(
		`JSON.stringify((function() {
			"use strict";
			` + code + `
		})())`,
	)

	if err != nil {
		return nil, "", permanent("JavaScript error: %v", err)
	}

	if ctx.Err() != nil {
		return nil, "", permanent("JavaScript execution timed out")
	}

	if goja.IsUndefined(result) {
		return nil, "", permanent("script must return a JSON object")
	}

	raw := result.String()

	if len(raw) > jsMaxOutputSize {
		return nil, "", permanent("JavaScript output is too large")
	}

	var out map[string]any

	if err := json.Unmarshal([]byte(raw), &out); err != nil || out == nil {
		return nil, "", permanent("script must return a JSON object")
	}

	return out, "JavaScript executed successfully", nil
}
