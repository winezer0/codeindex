// Package codescan 提供源代码补充契约扫描器。
package codescan

import "strings"

func normalizeClientService(name string) string {
	service := strings.TrimSuffix(name, "Client")
	service = strings.TrimSuffix(service, "Stub")
	service = strings.TrimPrefix(service, "New")
	return service
}
