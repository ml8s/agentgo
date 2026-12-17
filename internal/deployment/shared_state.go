package deployment

import (
	"encoding/json"
	"fmt"
	"strings"
)

const (
	maxSharedStateInitialBytes  = 16 << 10
	maxSharedStateProjections   = 16
	maxSharedStatePointerLength = 256
)

func (s *SharedStateDefinition) validate(exposedTools map[string]ToolReference) error {
	if len(s.ToolProjections) == 0 {
		return validationError(CodeDeploymentSharedStateInvalid, "toolProjections are required when shared state is enabled")
	}
	if len(s.ToolProjections) > maxSharedStateProjections {
		return validationError(
			CodeDeploymentSharedStateInvalid,
			"toolProjections contains %d entries, maximum is %d",
			len(s.ToolProjections),
			maxSharedStateProjections,
		)
	}
	if len(s.InitialState) > maxSharedStateInitialBytes {
		return validationError(
			CodeDeploymentSharedStateInvalid,
			"initialState is %d bytes, maximum is %d",
			len(s.InitialState),
			maxSharedStateInitialBytes,
		)
	}
	if len(s.InitialState) != 0 {
		var initial any
		if err := json.Unmarshal(s.InitialState, &initial); err != nil {
			return validationErrorWrap(CodeDeploymentSharedStateInvalid, "decode initialState", err)
		}
		if _, ok := initial.(map[string]any); !ok {
			return validationError(CodeDeploymentSharedStateInvalid, "initialState must be a JSON object")
		}
	}

	targets := make(map[string]struct{}, len(s.ToolProjections))
	for index, projection := range s.ToolProjections {
		if strings.TrimSpace(projection.Tool) == "" || projection.Tool != strings.TrimSpace(projection.Tool) {
			return validationError(CodeDeploymentSharedStateInvalid, "toolProjections[%d].tool is required", index)
		}
		if len(projection.Tool) > 128 {
			return validationError(CodeDeploymentSharedStateInvalid, "toolProjections[%d].tool exceeds 128 bytes", index)
		}
		if _, allowed := exposedTools[projection.Tool]; !allowed {
			return validationError(
				CodeDeploymentSharedStateInvalid,
				"toolProjections[%d].tool %q is not exposed by the tool allowlist",
				index,
				projection.Tool,
			)
		}
		// A target-root delta would serialize as an empty JSON Pointer, but
		// the pinned AG-UI Go SDK requires a non-empty path. Whole-state writes
		// are intentionally not exposed through tool projections.
		if err := validateJSONPointer(projection.Target, false); err != nil {
			return validationErrorWrap(
				CodeDeploymentSharedStateInvalid,
				fmt.Sprintf("toolProjections[%d].target", index),
				err,
			)
		}
		if len(projection.Target) > maxSharedStatePointerLength {
			return validationError(
				CodeDeploymentSharedStateInvalid,
				"toolProjections[%d].target exceeds %d bytes",
				index,
				maxSharedStatePointerLength,
			)
		}
		if _, duplicate := targets[projection.Target]; duplicate {
			return validationError(
				CodeDeploymentSharedStateInvalid,
				"toolProjections[%d]: duplicate target %q",
				index,
				projection.Target,
			)
		}
		targets[projection.Target] = struct{}{}
		if projection.ValuePointer != "" {
			if err := validateJSONPointer(projection.ValuePointer, false); err != nil {
				return validationErrorWrap(
					CodeDeploymentSharedStateInvalid,
					fmt.Sprintf("toolProjections[%d].valuePointer", index),
					err,
				)
			}
			if len(projection.ValuePointer) > maxSharedStatePointerLength {
				return validationError(
					CodeDeploymentSharedStateInvalid,
					"toolProjections[%d].valuePointer exceeds %d bytes",
					index,
					maxSharedStatePointerLength,
				)
			}
		}
	}
	return nil
}

func validateJSONPointer(pointer string, rootAllowed bool) error {
	if pointer == "" || !strings.HasPrefix(pointer, "/") {
		if rootAllowed && pointer == "" {
			return nil
		}
		return validationError(CodeDeploymentSharedStateInvalid, "must be a JSON Pointer")
	}
	for index := 0; index < len(pointer); index++ {
		if pointer[index] == '/' && index > 0 && pointer[index-1] == '/' {
			return validationError(CodeDeploymentSharedStateInvalid, "contains an empty segment")
		}
		if pointer[index] != '~' {
			continue
		}
		if index+1 >= len(pointer) || (pointer[index+1] != '0' && pointer[index+1] != '1') {
			return validationError(CodeDeploymentSharedStateInvalid, "contains an invalid ~ escape")
		}
		index++
	}
	return nil
}
