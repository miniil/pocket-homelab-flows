package server

import (
	"encoding/json"
	"fmt"

	"github.com/abjelosevic88/pocket-homelab-flows/internal/store"
)

const maxLoopItems = 100

// LoopState represents the current position in a loop.
type LoopState struct {
	Start int   `json:"start"`
	End   int   `json:"end"`
	Index int   `json:"index"`
	Items []any `json:"items"`
}

// Vars exposes the current item to workflow steps.
func (l *LoopState) Vars() map[string]any {
	if l.Index < 0 || l.Index >= len(l.Items) {
		return nil
	}

	return map[string]any{
		"item":  l.Items[l.Index],
		"index": l.Index,
		"total": len(l.Items),
		"first": l.Index == 0,
		"last":  l.Index == len(l.Items)-1,
	}
}

// parseLoopItems reads a JSON array.
func parseLoopItems(raw string) ([]any, error) {
	if len(raw) > 1<<20 {
		return nil, fmt.Errorf("loop collection exceeds 1 MiB")
	}

	var items []any

	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		return nil, fmt.Errorf("loop items must be a JSON array")
	}

	if items == nil {
		return nil, fmt.Errorf("loop items must be a JSON array")
	}

	if len(items) > maxLoopItems {
		return nil, fmt.Errorf("a loop supports at most %d items", maxLoopItems)
	}

	return items, nil
}

// validateLoops checks the structure of all loops in a flow.
func validateLoops(steps []store.Step) error {
	start := -1

	for i, step := range steps {
		switch step.Kind {
		case "foreach":
			if start >= 0 {
				return fmt.Errorf("nested loops are not supported")
			}

			start = i

		case "endloop":
			if start < 0 {
				return fmt.Errorf("End Loop without For Each")
			}

			start = -1
		}
	}

	if start >= 0 {
		return fmt.Errorf("For Each without End Loop")
	}

	return nil
}

// findLoopEnd finds the matching End Loop step.
func findLoopEnd(steps []store.Step, start int) (int, error) {
	for i := start + 1; i < len(steps); i++ {
		switch steps[i].Kind {
		case "foreach":
			return -1, fmt.Errorf("nested loops are not supported")
		case "endloop":
			return i, nil
		}
	}

	return -1, fmt.Errorf("For Each without End Loop")
}
