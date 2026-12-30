package transport

import (
	"context"
	"io"
)

type Client struct{}

func (Client) Call(ctx context.Context, ep Endpoint, method string, params, dst any) error {
	return CallEndpoint(ctx, ep, method, params, dst)
}
func (Client) Upload(ctx context.Context, ep Endpoint, path string, body io.Reader, size int64) error {
	return Upload(ctx, ep, path, body, size)
}
