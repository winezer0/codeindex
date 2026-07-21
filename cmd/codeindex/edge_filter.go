package main

import (
	"strings"

	"github.com/winezer0/codeindex/graph/edgequery"
)

// edgeFilterOptions 构建 JSON 输出边过滤参数。
func edgeFilterOptions(args cliArgs) edgequery.FilterOptions {
	return edgequery.FilterOptions{
		MinConfidence:      args.minConfidence,
		IncludeSpeculative: args.includeSpeculative,
		OnlyPrecise:        args.onlyPrecise,
		Origins:            splitCSV(args.origins),
		Tiers:              splitCSV(args.tiers),
	}
}

// splitCSV 拆分逗号分隔的命令行参数。
func splitCSV(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}
