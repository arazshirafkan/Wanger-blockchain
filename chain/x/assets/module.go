// Package assets registers unique assets and their owners (docs/protocol/ASSETS.md).
package assets

import (
	"context"

	gwruntime "github.com/grpc-ecosystem/grpc-gateway/runtime"
	"google.golang.org/grpc"

	autocliv1 "cosmossdk.io/api/cosmos/autocli/v1"

	"github.com/cosmos/cosmos-sdk/client"

	"github.com/arazshirafkan/Wanger-blockchain/chain/x/assets/keeper"
	"github.com/arazshirafkan/Wanger-blockchain/chain/x/assets/types"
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
		Default: types.DefaultGenesis, Init: k.InitGenesis, Export: k.ExportGenesis,
		CLI: &autocliv1.ModuleOptions{
			Query: &autocliv1.ServiceCommandDescriptor{Service: types.Query_serviceDesc.ServiceName, RpcCommandOptions: []*autocliv1.RpcCommandOptions{
				{RpcMethod: "Collection", Use: "collection [id]", Short: "One collection", PositionalArgs: args("id")},
				{RpcMethod: "Assets", Use: "assets [collection]", Short: "The assets of a collection", PositionalArgs: args("collection_id")},
				{RpcMethod: "Asset", Use: "asset [collection] [id]", Short: "One asset", PositionalArgs: args("collection_id", "id")},
				{RpcMethod: "AssetsByOwner", Use: "assets-by-owner [owner]", Short: "The assets of an account", PositionalArgs: args("owner")},
			}},
			Tx: &autocliv1.ServiceCommandDescriptor{Service: types.Msg_serviceDesc.ServiceName, RpcCommandOptions: []*autocliv1.RpcCommandOptions{
				{RpcMethod: "UpdateParams", Skip: true},
				{RpcMethod: "CreateCollection", Use: "create-collection [id]", Short: "Create a collection of assets", PositionalArgs: args("id")},
				{RpcMethod: "RegisterAsset", Use: "register-asset [collection] [id] [owner]", Short: "Register an asset", PositionalArgs: args("collection_id", "id", "owner")},
				{RpcMethod: "ApproveTransfer", Use: "approve-transfer [collection] [id] [receiver]", Short: "Approve one transfer", PositionalArgs: args("collection_id", "id", "receiver")},
				{RpcMethod: "TransferAsset", Use: "transfer-asset [collection] [id] [receiver]", Short: "Transfer an asset", PositionalArgs: args("collection_id", "id", "receiver")},
				{RpcMethod: "RetireAsset", Use: "retire-asset [collection] [id]", Short: "End an asset for ever", PositionalArgs: args("collection_id", "id")},
			}},
		},
	}
}

func args(fields ...string) (out []*autocliv1.PositionalArgDescriptor) {
	for _, f := range fields {
		out = append(out, &autocliv1.PositionalArgDescriptor{ProtoField: f})
	}
	return out
}
