package mcp

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/ml8s/agentgo/internal/deployment"
	"github.com/ml8s/agentgo/internal/platform"

	"github.com/google/jsonschema-go/jsonschema"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type readinessProbe struct {
	sawDiscover      bool
	sawPing          bool
	requestedVersion string
}

func TestCheckReadinessUsesCurrentMCPDiscovery(t *testing.T) {
	probe, checker := newReadinessChecker(t, &mcpsdk.ServerOptions{}, "test_tool")
	readiness := checkReadiness(t, checker)
	if !readiness.OK {
		t.Fatalf("CheckReadiness() = %+v, want ready", readiness)
	}
	if readiness.Name != "mcp/test" {
		t.Fatalf("dependency name = %q", readiness.Name)
	}
	if !probe.sawDiscover {
		t.Fatal("server did not receive server/discover")
	}
	if probe.sawPing {
		t.Error("readiness probe sent retired ping RPC")
	}
	if probe.requestedVersion != ProtocolVersion() {
		t.Fatalf("requested MCP version = %q, want %q", probe.requestedVersion, ProtocolVersion())
	}
}

func TestCheckReadinessAcceptsNegotiatedSupportedProtocol(t *testing.T) {
	options := &mcpsdk.ServerOptions{
		SupportedProtocolVersions: []string{"2025-11-25"},
		Capabilities: &mcpsdk.ServerCapabilities{
			Tools: &mcpsdk.ToolCapabilities{},
		},
	}
	_, checker := newReadinessChecker(t, options, "test_tool")
	if readiness := checkReadiness(t, checker); !readiness.OK {
		t.Fatalf("CheckReadiness() rejected a supported negotiated protocol: %+v", readiness)
	}
}

func TestCheckReadinessRejectsMissingToolCapability(t *testing.T) {
	options := &mcpsdk.ServerOptions{Capabilities: &mcpsdk.ServerCapabilities{}}
	_, checker := newReadinessChecker(t, options, "")
	if readiness := checkReadiness(t, checker); readiness.OK {
		t.Fatal("CheckReadiness() accepted a server without tool capability")
	}
}

func TestCheckReadinessRejectsMissingAllowedTool(t *testing.T) {
	_, checker := newReadinessChecker(t, &mcpsdk.ServerOptions{}, "available_tool")
	checker.requiredTools = []deployment.ToolReference{{Server: "test", Name: "missing_tool"}}
	if readiness := checkReadiness(t, checker); readiness.OK {
		t.Fatal("CheckReadiness() accepted a server missing an allowlisted tool")
	}
}

func TestCheckReadinessValidatesEveryAgentAllowlist(t *testing.T) {
	_, checker := newReadinessChecker(t, &mcpsdk.ServerOptions{}, "available_tool")
	checker.requiredTools = []deployment.ToolReference{{Server: "test", Name: "missing_tool"}}
	readiness := checkReadiness(t, checker)
	if readiness.OK {
		t.Fatal("CheckReadiness() accepted a missing required tool")
	}
	if !strings.Contains(readiness.Detail, `missing required tool "missing_tool"`) {
		t.Fatalf("readiness detail = %q, want missing tool", readiness.Detail)
	}
}

func newReadinessChecker(
	t *testing.T,
	options *mcpsdk.ServerOptions,
	toolName string,
) (*readinessProbe, *ReadinessChecker) {
	t.Helper()
	t.Setenv("TEST_MCP_ENDPOINT", "http://test.invalid/mcp")
	probe := &readinessProbe{}
	clientTransport, serverTransport := mcpsdk.NewInMemoryTransports()
	server := mcpsdk.NewServer(
		&mcpsdk.Implementation{Name: "test-mcp", Version: "test"},
		options,
	)
	server.AddReceivingMiddleware(func(next mcpsdk.MethodHandler) mcpsdk.MethodHandler {
		return func(ctx context.Context, method string, request mcpsdk.Request) (mcpsdk.Result, error) {
			switch method {
			case "server/discover":
				probe.sawDiscover = true
				discover, ok := request.(*mcpsdk.ServerRequest[*mcpsdk.DiscoverParams])
				if !ok {
					t.Errorf("discover request has unexpected type %T", request)
					break
				}
				if version, _ := discover.Params.GetMeta()[mcpsdk.MetaKeyProtocolVersion].(string); version != "" {
					probe.requestedVersion = version
				}
			case "ping":
				probe.sawPing = true
			}
			return next(ctx, method, request)
		}
	})
	if toolName != "" {
		server.AddTool(&mcpsdk.Tool{
			Name:        toolName,
			Description: "test deterministic chart",
			InputSchema: &jsonschema.Schema{Type: "object"},
		}, func(context.Context, *mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
			return &mcpsdk.CallToolResult{}, nil
		})
	}
	serverSession, err := server.Connect(context.Background(), serverTransport, nil)
	if err != nil {
		t.Fatalf("server.Connect() error = %v", err)
	}
	t.Cleanup(func() { _ = serverSession.Close() })

	config := ClientConfig{
		Timeout:       5 * time.Second,
		HealthTimeout: 5 * time.Second,
		TransportOverrides: TransportOverrides{
			"test": clientTransport,
		},
	}
	definition := deployment.MCPServerDefinition{Name: "test", EndpointEnv: "TEST_MCP_ENDPOINT"}
	var required []deployment.ToolReference
	if toolName != "" {
		required = []deployment.ToolReference{{Server: "test", Name: toolName}}
	}
	return probe, NewReadinessChecker(config, definition, required)
}

func checkReadiness(t *testing.T, checker *ReadinessChecker) platform.DependencyReadiness {
	t.Helper()
	return checker.CheckReadiness(context.Background())
}
