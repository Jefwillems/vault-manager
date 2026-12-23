package agent

import (
	"io"
	"log/slog"
	"testing"

	copilot "github.com/microsoft/copilot-sdk/go/v2"
	"github.com/microsoft/copilot-sdk/go/v2/rpc"

	"vault-manager/internal/config"
)

func TestClientOptions(t *testing.T) {
	cfg := &config.Config{VaultPath: t.TempDir(), GitHubToken: "test-token", LogLevel: "warn"}
	opts := clientOptions(cfg)
	runtime, ok := opts.Runtime.(copilot.SpawnedStdioConnection)
	if !ok || runtime.WorkingDirectory != cfg.VaultPath {
		t.Fatalf("unexpected runtime configuration: %#v", opts.Runtime)
	}
	if opts.Mode != copilot.ModeCodingAgent || opts.GitHub.Token != cfg.GitHubToken || opts.Observability.LogLevel != "warning" {
		t.Fatal("client options do not reflect config")
	}
	copilot.NewClient(opts)
}

func TestSessionConfig(t *testing.T) {
	cfg := &config.Config{
		Model:           "test-model",
		ReasoningEffort: "high",
		VaultPath:       t.TempDir(),
	}
	sc := sessionConfig(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if sc.Model != cfg.Model || sc.Inference.ReasoningEffort != cfg.ReasoningEffort || sc.WorkingDirectory != cfg.VaultPath {
		t.Fatalf("session configuration does not reflect config: %+v", sc)
	}
	if sc.SystemMessage == nil || sc.SystemMessage.Content != systemPrompt {
		t.Fatal("session system prompt is missing or incorrect")
	}
	if sc.Permissions.OnRequest == nil {
		t.Fatal("session permission handler is missing")
	}
}

func TestPermissionPolicy(t *testing.T) {
	handler := newPermissionPolicy(slog.New(slog.NewTextHandler(io.Discard, nil)))
	tests := []struct {
		name    string
		request copilot.PermissionRequest
		approve bool
	}{
		{"read", &copilot.PermissionRequestRead{Path: "note.md"}, true},
		{"write", &copilot.PermissionRequestWrite{FileName: "note.md"}, true},
		{"shell", &copilot.PermissionRequestShell{FullCommandText: "echo test"}, false},
		{"url", &copilot.PermissionRequestURL{URL: "https://example.com"}, false},
		{"other", &copilot.PermissionRequestMCP{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			decision, err := handler(tt.request, copilot.PermissionInvocation{})
			if err != nil {
				t.Fatal(err)
			}
			if tt.approve {
				if _, ok := decision.(*rpc.PermissionDecisionApproveOnce); !ok {
					t.Fatalf("got %T, want approve once", decision)
				}
			} else if reject, ok := decision.(*rpc.PermissionDecisionReject); !ok || reject.Feedback == nil || *reject.Feedback == "" {
				t.Fatalf("got %#v, want rejection with feedback", decision)
			}
		})
	}
}
