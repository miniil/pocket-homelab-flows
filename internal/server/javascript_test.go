package server

import (
	"context"
	"testing"

	"github.com/abjelosevic88/pocket-homelab-flows/internal/flow"
)

func TestJavaScriptBasic(t *testing.T) {
	s := &Server{}

	cfg := map[string]string{
		"code": `return { result: 2 + 3 };`,
	}

	out, _, err := s.stepJavaScript(
		context.Background(), cfg, flow.Vars{},
	)

	if err != nil {
		t.Fatal(err)
	}

	if out["result"] != float64(5) {
		t.Fatalf("unexpected result: %v", out)
	}
}

func TestJavaScriptInput(t *testing.T) {
	s := &Server{}

	cfg := map[string]string{
		"code": `return {
            available: steps.http1.status === 200
        };`,
	}

	vars := flow.Vars{
		"steps": map[string]any{
			"http1": map[string]any{
				"status": 200,
			},
		},
	}

	out, _, err := s.stepJavaScript(
		context.Background(), cfg, vars,
	)

	if err != nil {
		t.Fatal(err)
	}

	if out["available"] != true {
		t.Fatalf("unexpected result: %v", out)
	}
}

func TestJavaScriptTimeout(t *testing.T) {
	s := &Server{}

	cfg := map[string]string{
		"code": `while (true) {}`,
	}

	_, _, err := s.stepJavaScript(
		context.Background(), cfg, flow.Vars{},
	)

	if err == nil {
		t.Fatal("expected timeout error")
	}
}
