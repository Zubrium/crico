package integration

import (
	"context"
	sdk "github.com/Zubrium/crico/sdk/application"
	"github.com/Zubrium/crico/sdk/presentation"
)

type testSDKServer struct {
	*presentation.Server
	core *sdk.Server
}

func (s *testSDKServer) Reconcile(ctx context.Context, id string) (sdk.Operation, error) {
	return s.core.Reconcile(ctx, id)
}
func newSDKServer(config sdk.Config) (*testSDKServer, error) {
	core, err := sdk.NewServer(config)
	if err != nil {
		return nil, err
	}
	server, err := presentation.NewServer(core)
	if err != nil {
		return nil, err
	}
	return &testSDKServer{Server: server, core: core}, nil
}
