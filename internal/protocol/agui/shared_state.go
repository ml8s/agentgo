package agui

import (
	"encoding/json"
	"fmt"
	"strings"

	aguievents "github.com/ag-ui-protocol/ag-ui/sdks/community/go/pkg/core/events"
	agentdeployment "github.com/ml8s/agentgo/internal/deployment"
)

const maxSharedStateBytes = 256 << 10

// sharedStateConfig is the immutable per-run projection contract declared by
// the entrypoint deployment. The runtime applies target writes, but it never
// interprets a product schema.
type sharedStateConfig struct {
	enabled         bool
	initialState    json.RawMessage
	toolProjections map[string][]agentdeployment.SharedStateToolProjection
}

func newSharedStateConfig(entrypoint *agentdeployment.AgentDefinition) *sharedStateConfig {
	if entrypoint == nil || entrypoint.SharedState == nil {
		return &sharedStateConfig{}
	}
	definition := entrypoint.SharedState
	projections := make(map[string][]agentdeployment.SharedStateToolProjection, len(definition.ToolProjections))
	for _, projection := range definition.ToolProjections {
		projections[projection.Tool] = append(projections[projection.Tool], projection)
	}
	initial := append(json.RawMessage(nil), definition.InitialState...)
	if len(initial) == 0 {
		initial = json.RawMessage("{}")
	}
	return &sharedStateConfig{
		enabled:         true,
		initialState:    initial,
		toolProjections: projections,
	}
}

func (c *sharedStateConfig) clientState(state any) (json.RawMessage, error) {
	if !c.enabled {
		return nil, nil
	}
	if isEmptyClientState(state) {
		return nil, nil
	}
	raw, err := json.Marshal(state)
	if err != nil {
		return nil, fmt.Errorf("encode shared state: %w", err)
	}
	if len(raw) > maxSharedStateBytes {
		return nil, fmt.Errorf("shared state is %d bytes, maximum is %d", len(raw), maxSharedStateBytes)
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil || !isJSONObject(value) {
		return nil, fmt.Errorf("shared state must be a JSON object")
	}
	return json.RawMessage(raw), nil
}

func (s stream) initialStateEvent() (aguievents.Event, bool) {
	if s.config.sharedState == nil || !s.config.sharedState.enabled {
		return nil, false
	}
	return aguievents.NewStateSnapshotEvent(json.RawMessage(s.state.currentState)), true
}

func (s stream) projectSharedState(
	toolName string,
	response any,
) (stream, []aguievents.Event) {
	projections, bound := s.config.sharedState.toolProjections[toolName]
	if !bound || len(projections) == 0 {
		return s, nil
	}
	next := s
	var outgoing []aguievents.Event
	for _, projection := range projections {
		value, ok := sharedStateValue(response, projection.ValuePointer)
		if !ok {
			continue
		}
		next = next.clone()
		var current any
		if err := json.Unmarshal(next.state.currentState, &current); err != nil || !isJSONObject(current) {
			continue
		}
		operations, ok := writeSharedStateTarget(current, projection.Target, value)
		if !ok {
			continue
		}
		updated, err := json.Marshal(current)
		if err != nil || len(updated) > maxSharedStateBytes {
			continue
		}
		next.state.currentState = json.RawMessage(updated)
		outgoing = append(outgoing, aguievents.NewStateDeltaEvent(operations))
	}
	return next, outgoing
}

func sharedStateValue(response any, pointer string) (any, bool) {
	if pointer == "" {
		return response, isJSONObject(response)
	}
	segments, ok := parseJSONPointer(pointer)
	if !ok {
		return nil, false
	}
	current := response
	for _, segment := range segments {
		object, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		current, ok = object[segment]
		if !ok {
			return nil, false
		}
	}
	return current, true
}

func writeSharedStateTarget(state any, target string, value any) ([]aguievents.JSONPatchOperation, bool) {
	if target == "" {
		if !isJSONObject(value) {
			return nil, false
		}
		return []aguievents.JSONPatchOperation{{Op: "replace", Path: "", Value: value}}, true
	}
	segments, ok := parseJSONPointer(target)
	if !ok || len(segments) == 0 {
		return nil, false
	}
	root, ok := state.(map[string]any)
	if !ok {
		return nil, false
	}
	var operations []aguievents.JSONPatchOperation
	current := root
	for index, segment := range segments[:len(segments)-1] {
		child, exists := current[segment]
		if !exists {
			child = make(map[string]any)
			current[segment] = child
			operations = append(operations, aguievents.JSONPatchOperation{
				Op:    "add",
				Path:  encodeJSONPointer(segments[:index+1]),
				Value: map[string]any{},
			})
		} else if _, isObject := child.(map[string]any); !isObject {
			return nil, false
		}
		next, isObject := child.(map[string]any)
		if !isObject {
			return nil, false
		}
		current = next
	}
	leaf := segments[len(segments)-1]
	leafPath := encodeJSONPointer(segments)
	_, exists := current[leaf]
	operation := "add"
	if exists {
		operation = "replace"
	}
	current[leaf] = value
	return append(operations, aguievents.JSONPatchOperation{
		Op:    operation,
		Path:  leafPath,
		Value: value,
	}), true
}

func parseJSONPointer(pointer string) ([]string, bool) {
	if pointer == "" || !strings.HasPrefix(pointer, "/") {
		return nil, false
	}
	parts := strings.Split(pointer[1:], "/")
	for index, part := range parts {
		if part == "" {
			return nil, false
		}
		parts[index] = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
	}
	return parts, true
}

func encodeJSONPointer(segments []string) string {
	encoded := make([]string, len(segments))
	for index, segment := range segments {
		encoded[index] = strings.ReplaceAll(strings.ReplaceAll(segment, "~", "~0"), "/", "~1")
	}
	return "/" + strings.Join(encoded, "/")
}

func isJSONObject(value any) bool {
	_, ok := value.(map[string]any)
	return ok
}
