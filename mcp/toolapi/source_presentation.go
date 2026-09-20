package toolapi

import (
	"context"

	"github.com/winezer0/codeindex/tools/toolscontract"
)

func defaultLineNumberedRead(next func(context.Context, toolscontract.ReadFileRequest) (toolscontract.ReadFileResult, error)) func(context.Context, toolscontract.ReadFileRequest) (toolscontract.ReadFileResult, error) {
	return func(ctx context.Context, request toolscontract.ReadFileRequest) (toolscontract.ReadFileResult, error) {
		if request.IncludeLineNumbers == nil {
			include := true
			request.IncludeLineNumbers = &include
		}
		return next(ctx, request)
	}
}
