// Package identity holds decentralised identifiers and revocations, and nothing personal (docs/protocol/IDENTITY.md).
package identity

import (
	"context"

	gwruntime "github.com/grpc-ecosystem/grpc-gateway/runtime"
	"google.golang.org/grpc"

	autocliv1 "cosmossdk.io/api/cosmos/autocli/v1"

	"github.com/cosmos/cosmos-sdk/client"

	"github.com/arazshirafkan/Wanger-blockchain/chain/x/identity/keeper"
	"github.com/arazshirafkan/Wanger-blockchain/chain/x/identity/types"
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
				{RpcMethod: "Did", Use: "did [id]", Short: "One DID", PositionalArgs: args("id")},
				{RpcMethod: "Revocation", Use: "revocation [issuer] [commitment]", Short: "Whether a credential is revoked", PositionalArgs: args("issuer", "commitment")},
			}},
			Tx: &autocliv1.ServiceCommandDescriptor{Service: types.Msg_serviceDesc.ServiceName, RpcCommandOptions: []*autocliv1.RpcCommandOptions{
				{RpcMethod: "UpdateParams", Skip: true},
				{RpcMethod: "DeactivateDid", Use: "deactivate-did [id]", Short: "End a DID for ever", PositionalArgs: args("id")},
				{RpcMethod: "RevokeCredential", Use: "revoke-credential [issuer] [commitment]", Short: "Withdraw a credential for ever", PositionalArgs: args("issuer", "commitment")},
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
