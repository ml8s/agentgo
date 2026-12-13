// Package platform contains cross-cutting service primitives.
package platform

import "context"

// DependencyReadiness is the readiness result of one dependency.
type DependencyReadiness struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail,omitempty"`
}

// ReadinessChecker reports the readiness of a single dependency.
type ReadinessChecker interface {
	CheckReadiness(ctx context.Context) DependencyReadiness
}
