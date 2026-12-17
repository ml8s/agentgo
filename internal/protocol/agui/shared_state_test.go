package agui_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	agentdeployment "github.com/ml8s/agentgo/internal/deployment"
	"github.com/ml8s/agentgo/internal/execution"
	"github.com/ml8s/agentgo/internal/protocol/agui"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/session"
	"google.golang.org/genai"
)

func TestAGUIStandardSharedState(t *testing.T) {
	runtime := &scriptedRuntime{
		sharedState: &agentdeployment.SharedStateDefinition{
			InitialState: json.RawMessage(`{"schemaVersion":1,"charts":{},"forms":{}}`),
			ToolProjections: []agentdeployment.SharedStateToolProjection{{
				Tool:         "chart_tool",
				Target:       "/charts/natal",
				ValuePointer: "/output",
			}},
		},
		events: []*session.Event{{LLMResponse: model.LLMResponse{Content: &genai.Content{
			Parts: []*genai.Part{{FunctionResponse: &genai.FunctionResponse{
				ID:   "call_1",
				Name: "chart_tool",
				Response: map[string]any{
					"output": map[string]any{"status": "ready", "revision": json.Number("7")},
				},
			}}},
		}}}},
		result: execution.RunResult{Text: "ready"},
	}
	handler, err := agui.New(runtime, agui.Config{RunTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	body := `{
		"threadId":"t",
		"runId":"r",
		"state":{"schemaVersion":1,"charts":{"natal":{"status":"stale"}},"forms":{}},
		"messages":[{"id":"m","role":"user","content":"hi"}]
	}`
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, authenticatedRequest(t, body))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
	sse := response.Body.String()
	snapshotIndex := strings.Index(sse, `"type":"STATE_SNAPSHOT"`)
	resultIndex := strings.Index(sse, `"type":"TOOL_CALL_RESULT"`)
	deltaIndex := strings.Index(sse, `"type":"STATE_DELTA"`)
	if snapshotIndex < 0 || resultIndex < 0 || deltaIndex < 0 {
		t.Fatalf("missing state/tool events in SSE: %s", sse)
	}
	if snapshotIndex > resultIndex || resultIndex > deltaIndex {
		t.Fatalf("state event order invalid: snapshot=%d result=%d delta=%d", snapshotIndex, resultIndex, deltaIndex)
	}
	for _, fragment := range []string{
		`"snapshot":{`,
		`"schemaVersion":1`,
		`"status":"stale"`,
	} {
		if !strings.Contains(sse, fragment) {
			t.Fatalf("snapshot missing %s: %s", fragment, sse)
		}
	}
	if strings.Contains(sse, `"status":"ready","revision":7`) && !strings.Contains(sse, `"path":"/charts/natal"`) {
		t.Fatalf("snapshot did not preserve consumer state: %s", sse)
	}
	if !strings.Contains(sse, `"path":"/charts/natal"`) || !strings.Contains(sse, `"revision":7`) {
		t.Fatalf("delta did not project tool output with numeric fidelity: %s", sse)
	}
}
