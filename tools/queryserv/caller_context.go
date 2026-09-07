package queryserv

import "context"

func callerContext(ctx context.Context) error {
	if ctx == nil {
		return nil
	}
	return ctx.Err()
}
