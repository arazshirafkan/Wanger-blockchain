// Package fees makes the lowest gas price a rule of the chain (ADR 0014).
package fees

import (
	"context"

	gwruntime "github.com/grpc-ecosystem/grpc-gateway/runtime"
	"google.golang.org/grpc"

	autocliv1 "cosmossdk.io/api/cosmos/autocli/v1"
	sdkmath "cosmossdk.io/math"

	"github.com/cosmos/cosmos-sdk/client"

	"github.com/arazshirafkan/Wanger-blockchain/chain/x/fees/keeper"
	"github.com/arazshirafkan/Wanger-blockchain/chain/x/fees/types"
	"github.com/arazshirafkan/Wanger-blockchain/chain/x/scaffold"
)

type AppModule = scaffold.Module[types.GenesisState, *types.GenesisState]

func NewAppModule(k keeper.Keeper) AppModule {
	return AppModule{
		ModuleName: types.ModuleName, Version: 1, Interfaces: types.RegisterInterfaces,
		Gateway: func(ctx context.Context, mux *gwruntime.ServeMux, c client.Context) error {
			return types.RegisterQueryHandlerClient(ctx, mux, types.NewQueryClient(c))
		},
		Services: func(r grpc.ServiceRegistrar) {
			types.RegisterMsgServer(r, keeper.NewMsgServer(k))
			types.RegisterQueryServer(r, keeper.NewQueryServer(k))
		},
		Default: types.DefaultGenesis,
		// Simulated transactions carry random fees.
		Random: func() *types.GenesisState {
			g := types.DefaultGenesis()
			g.Params.MinGasPrice.Amount = sdkmath.LegacyZeroDec()
			return g
		},
		Init: k.InitGenesis, Export: k.ExportGenesis,
		CLI: &autocliv1.ModuleOptions{
			Query: &autocliv1.ServiceCommandDescriptor{Service: types.Query_serviceDesc.ServiceName},
			Tx: &autocliv1.ServiceCommandDescriptor{
				Service:           types.Msg_serviceDesc.ServiceName,
				RpcCommandOptions: []*autocliv1.RpcCommandOptions{{RpcMethod: "UpdateParams", Skip: true}},
			},
		},
	}
}
