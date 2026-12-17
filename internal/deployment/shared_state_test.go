package deployment

import (
	"strings"
	"testing"
)

func TestLoadAgentDeploymentAcceptsSharedState(t *testing.T) {
	manifest := strings.Replace(
		validManifest(),
		`"skills": {"root": "/skills"},`,
		`"skills": {"root": "/skills"},
				"sharedState": {
					"initialState": {"charts":{}},
					"toolProjections": [{"tool":"test_test_tool","target":"/charts/natal","valuePointer":"/output"}]
				},`,
		1,
	)
	root := t.TempDir()
	deployment := writeDeployment(t, root, manifest)
	entrypoint, err := deployment.EntrypointDefinition()
	if err != nil {
		t.Fatalf("EntrypointDefinition() error = %v", err)
	}
	if entrypoint.SharedState == nil || len(entrypoint.SharedState.ToolProjections) != 1 {
		t.Fatalf("SharedState = %#v", entrypoint.SharedState)
	}
	if string(entrypoint.SharedState.InitialState) != `{"charts":{}}` {
		t.Fatalf("InitialState = %s", entrypoint.SharedState.InitialState)
	}
}

func TestLoadAgentDeploymentRejectsInvalidSharedState(t *testing.T) {
	cases := map[string]string{
		"unknown tool": `"sharedState":{"toolProjections":[{"tool":"missing","target":"/chart"}]},`,
		"bad target":   `"sharedState":{"toolProjections":[{"tool":"test_test_tool","target":"chart"}]},`,
		"root target":  `"sharedState":{"toolProjections":[{"tool":"test_test_tool","target":""}]},`,
		"bad escape":   `"sharedState":{"toolProjections":[{"tool":"test_test_tool","target":"/chart~2"}]},`,
		"no targets":   `"sharedState":{"toolProjections":[]},`,
		"scalar seed":  `"sharedState":{"initialState":1,"toolProjections":[{"tool":"test_test_tool","target":"/chart"}]},`,
	}
	for name, sharedState := range cases {
		t.Run(name, func(t *testing.T) {
			manifest := strings.Replace(
				validManifest(),
				`"tools": {"allow"`,
				sharedState+`"tools": {"allow"`,
				1,
			)
			root := t.TempDir()
			path := writeDeploymentFixture(t, root, genericInstruction, requiredAnswerSchema, manifest)
			if _, err := LoadAgentDeployment(path); err == nil {
				t.Fatal("LoadAgentDeployment() error = nil, want validation failure")
			}
		})
	}
}
