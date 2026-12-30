package presentation

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDefaultEngine(t *testing.T) {
	e := NewEngine()
	require.NotNil(t, e.Adapters.Config)
	require.NotNil(t, e.Adapters.RPC)
	require.NotNil(t, e.Adapters.Journal)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := e.Plan(ctx)
	require.Error(t, err)
}
