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
	jsMaxMemorySize = 64 << 10
)

func (s *Server) stepJavaScript(
	ctx context.Context,
	cfg map[string]string,
	v flow.Vars,
) (map[string]any, string, error) {
	return s.runJavaScript(ctx, cfg, v, nil)
}

func (s *Server) runJavaScript(
	ctx context.Context,
	cfg map[string]string,
	v flow.Vars,
	memory *map[string]any,
) (map[string]any, string, error) {

	code := strings.TrimSpace(cfg["code"])

	if code == "" {
		return nil, "", permanent("JavaScript code is empty")
	}

	if len(code) > jsMaxSourceSize {
		return nil, "", permanent("JavaScript code is too large")
	}

	vm := goja.New()
	vm.SetMaxCallStackSize(512)

	ctx, cancel := context.WithTimeout(ctx, jsTimeout)
	defer cancel()

	stop := context.AfterFunc(ctx, func() {
		vm.Interrupt("JavaScript execution timed out")
	})
	defer stop()

	input := make(map[string]any)

	for k, value := range v {
		input[k] = value
	}

	input["memory"] = map[string]any{}

	if memory != nil && *memory != nil {
		input["memory"] = *memory
	}

	data, err := json.Marshal(input)

	if err != nil {
		return nil, "", permanent(
			"cannot encode workflow variables: %v", err,
		)
	}

	if err := vm.Set("__input", string(data)); err != nil {
		return nil, "", permanent("%v", err)
	}

	_, err = vm.RunString(`
        const input = JSON.parse(__input);
        const trigger = input.trigger;
        const steps = input.steps;
        const memory = input.memory;
    `)

	if err != nil {
		return nil, "", permanent("%v", err)
	}

	result, err := vm.RunString(
		`JSON.stringify({
            output: (function() {
                "use strict";
                ` + code + `
            })(),
            memory: memory
        })`,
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

	if len(raw) > jsMaxOutputSize+jsMaxMemorySize+128 {
		return nil, "", permanent("JavaScript result is too large")
	}

	var resultData struct {
		Output json.RawMessage `json:"output"`
		Memory json.RawMessage `json:"memory"`
	}

	if err := json.Unmarshal([]byte(raw), &resultData); err != nil {
		return nil, "", permanent("invalid JavaScript result")
	}

	if len(resultData.Output) > jsMaxOutputSize {
		return nil, "", permanent("JavaScript output is too large")
	}

	if len(resultData.Memory) > jsMaxMemorySize {
		return nil, "", permanent("workflow memory exceeds 64 KiB")
	}

	var out map[string]any

	if err := json.Unmarshal(resultData.Output, &out); err != nil || out == nil {
		return nil, "", permanent("script must return a JSON object")
	}

	var updatedMemory map[string]any

	if err := json.Unmarshal(resultData.Memory, &updatedMemory); err != nil || updatedMemory == nil {
		return nil, "", permanent("memory must be a JSON object")
	}

	if ctx.Err() != nil {
		return nil, "", permanent("JavaScript execution timed out")
	}

	if memory != nil {
		*memory = updatedMemory
	}

	return out, "JavaScript executed successfully", nil
}
