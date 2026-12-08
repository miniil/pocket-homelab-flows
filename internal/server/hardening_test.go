package server

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/abjelosevic88/pocket-homelab-flows/internal/config"
	"github.com/abjelosevic88/pocket-homelab-flows/internal/flow"
	"github.com/abjelosevic88/pocket-homelab-flows/internal/store"
)

func TestHTTPResponseHardening(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/large":
				fmt.Fprint(w, strings.Repeat("x", 100<<10))
			case "/oversized":
				fmt.Fprint(w, strings.Repeat("x", 300<<10))
			case "/broken":
				w.Header().Set("Content-Length", "100")
				fmt.Fprint(w, "incomplete")
			case "/unavailable":
				w.WriteHeader(http.StatusServiceUnavailable)
				fmt.Fprint(w, "Unavailable")
			default:
				fmt.Fprint(w, `{"ok":true}`)
			}
		},
	))
	defer srv.Close()

	s := &Server{
		cfg:       &config.Config{},
		httpLocal: srv.Client(),
	}

	u := &store.User{Role: "admin"}
	ctx := context.Background()

	request := func(path string, neverError bool, maxSize string) (
		map[string]any, error,
	) {
		cfg := map[string]string{
			"url":              srv.URL + path,
			"method":           "GET",
			"never_error":      fmt.Sprint(neverError),
			"max_response_kib": maxSize,
		}

		out, _, err := s.stepHTTP(
			ctx, cfg,
			store.Step{Config: cfg},
			flow.Vars{},
			u, store.Settings{},
		)
		return out, err
	}

	t.Run("Complete body beyond old 64 KiB limit", func(t *testing.T) {
		out, err := request("/large", false, "256")
		if err != nil {
			t.Fatal(err)
		}
		if len(out["body"].(string)) != 100<<10 {
			t.Fatal("response was truncated")
		}
	})

	t.Run("Oversized response fails", func(t *testing.T) {
		_, err := request("/oversized", false, "256")
		if err == nil {
			t.Fatal("expected size error")
		}
	})

	t.Run("Oversized response with Never Error", func(t *testing.T) {
		out, err := request("/oversized", true, "256")
		if err != nil {
			t.Fatal(err)
		}
		if out["truncated"] != true || out["error"] == nil {
			t.Fatalf("unexpected result: %v", out)
		}
	})

	t.Run("Configurable response limit", func(t *testing.T) {
		out, err := request("/oversized", false, "512")
		if err != nil {
			t.Fatal(err)
		}
		if len(out["body"].(string)) != 300<<10 {
			t.Fatal("response was truncated")
		}
	})

	t.Run("Incomplete response fails", func(t *testing.T) {
		_, err := request("/broken", false, "256")
		if err == nil {
			t.Fatal("expected read error")
		}
	})

	t.Run("Incomplete response with Never Error", func(t *testing.T) {
		out, err := request("/broken", true, "256")
		if err != nil || out["error"] == nil {
			t.Fatalf("unexpected result: %v %v", out, err)
		}
	})

	t.Run("HTTP error remains retryable", func(t *testing.T) {
		_, err := request("/unavailable", false, "256")
		if err == nil || !retryable(err) {
			t.Fatal("expected retryable HTTP error")
		}
	})

	t.Run("Invalid response limit", func(t *testing.T) {
		_, err := request("/", false, "9999")
		if err == nil {
			t.Fatal("expected configuration error")
		}
	})
}

func TestJavaScriptMemberDenied(t *testing.T) {
	s := &Server{}

	_, _, err := s.doStep(
		context.Background(),
		&store.Run{},
		&store.Flow{},
		store.Step{
			Kind: "javascript",
			Config: map[string]string{
				"code": "return { ok: true };",
			},
		},
		nil,
		flow.Vars{},
		&store.User{Role: "member"},
		store.Settings{},
	)

	if err == nil {
		t.Fatal("member must not execute JavaScript")
	}
}

func TestJavaScriptMemoryRollback(t *testing.T) {
	s := &Server{}

	memory := map[string]any{
		"counter": float64(5),
	}

	_, _, err := s.runJavaScript(
		context.Background(),
		map[string]string{
			"code": `
                memory.counter = 9999;
                throw new Error("rollback");
            `,
		},
		flow.Vars{},
		&memory,
	)

	if err == nil {
		t.Fatal("expected JavaScript error")
	}

	if memory["counter"] != float64(5) {
		t.Fatal("memory changed after failure")
	}
}

func TestLoopStructureHardening(t *testing.T) {
	cases := []struct {
		name  string
		kinds []string
		valid bool
	}{
		{"Simple loop", []string{"foreach", "http", "endloop"}, true},
		{"No loop", []string{"http"}, true},
		{"Sequential loops", []string{"foreach", "endloop", "foreach", "endloop"}, true},
		{"Nested loops", []string{"foreach", "foreach", "endloop", "endloop"}, false},
		{"Missing end", []string{"foreach", "http"}, false},
		{"Missing start", []string{"endloop"}, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var steps []store.Step

			for _, kind := range tc.kinds {
				steps = append(steps, store.Step{Kind: kind})
			}

			err := validateLoops(steps)

			if (err == nil) != tc.valid {
				t.Fatalf("unexpected validation result: %v", err)
			}
		})
	}
}
