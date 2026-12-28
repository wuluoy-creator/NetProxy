//go:build linux || android

package httpapi

import (
	"context"

	"github.com/NetProxy-Project/NetProxy/src/netproxyd/internal/worker"
)

func deviceNetwork(ctx context.Context) (string, []string) {
	active, interfaces := worker.ReadDeviceNetwork(ctx)
	names := make([]string, 0, len(interfaces))
	for _, iface := range interfaces {
		names = append(names, iface.Name)
	}
	return selectDeviceIPv4(interfaces, active), names
}
