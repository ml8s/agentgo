// Command agentgo runs the generic multi-agent runtime and its operational
// subcommands.
package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/ml8s/agentgo/internal/platform/config"
)

// livez is the container-native liveness probe. It intentionally checks the
// process-local /livez endpoint without importing a shell into the distroless
// runtime image. Ops endpoints live on the dedicated listener, so probes
// follow AGENTGO_OPS_ADDR.
func livez() error {
	return probeOpsEndpoint("/livez")
}

// readyz is the container-native readiness probe. It checks /readyz so Docker
// tooling can distinguish a dead process from a dependency that is not ready.
func readyz() error {
	return probeOpsEndpoint("/readyz")
}

func probeOpsEndpoint(endpoint string) error {
	address := strings.TrimSpace(os.Getenv("AGENTGO_OPS_ADDR"))
	if address == "" {
		address = config.DefaultOpsAddr
	}
	request, err := http.NewRequestWithContext(
		context.Background(),
		http.MethodGet,
		opsURL(address)+endpoint,
		nil,
	)
	if err != nil {
		return fmt.Errorf("build %s request: %w", endpoint, err)
	}
	client := &http.Client{Timeout: 2 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("%s request: %w", endpoint, err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("%s returned HTTP %d", endpoint, response.StatusCode)
	}
	return nil
}

func opsURL(address string) string {
	if strings.HasPrefix(address, ":") {
		return "http://127.0.0.1" + address
	}
	if !strings.Contains(address, "://") {
		return "http://" + address
	}
	return address
}
