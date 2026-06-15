package client

import (
	"context"

	internalclient "maxs/internal/client"
)

type Options = internalclient.Options

func Run(opts Options) error {
	return internalclient.Run(opts)
}

func RunWithContext(ctx context.Context, opts Options) error {
	return internalclient.RunWithContext(ctx, opts)
}
