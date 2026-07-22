// Package codescan provides source code supplementary contract scanners.
package codescan

import "strings"

func normalizeClientService(name string) string {
	service := strings.TrimSuffix(name, "Client")
	service = strings.TrimSuffix(service, "Stub")
	service = strings.TrimPrefix(service, "New")
	return service
}
