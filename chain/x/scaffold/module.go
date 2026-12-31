// Package scaffold is the part of an SDK module that is the same for every
// Wanger module. A module fills in the struct and has no code of its own for it.
package scaffold

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/cosmos/gogoproto/proto"
	gwruntime "github.com/grpc-ecosystem/grpc-gateway/runtime"
	"google.golang.org/grpc"

	autocliv1 "cosmossdk.io/api/cosmos/autocli/v1"
	"cosmossdk.io/core/appmodule"

	"github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/cosmos-sdk/codec"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/module"
	simtypes "github.com/cosmos/cosmos-sdk/types/simulation"
)

// Genesis is the pointer to a generated GenesisState with a check.
type Genesis[G any] interface {
	*G
	proto.Message
	Validate() error
}

// Module implements the interfaces of the SDK for a module with genesis state G.
type Module[G any, P Genesis[G]] struct {
	ModuleName string
	// Version is the version of the stored state.
	Version    uint64
	Interfaces func(codectypes.InterfaceRegistry)
	Gateway    func(context.Context, *gwruntime.ServeMux, client.Context) error
	Services   func(grpc.ServiceRegistrar)
	Default    func() P
	// Random is the genesis state of simulations. Nil: the default.
	Random func() P
	Init   func(context.Context, P) error
	Export func(context.Context) (P, error)
	CLI    *autocliv1.ModuleOptions
}

// The assertions use any generated type; the real ones are in the modules.
var (
	_ module.HasGenesis          = Module[noState, *noState]{}
	_ module.AppModuleSimulation = Module[noState, *noState]{}
	_ appmodule.AppModule        = Module[noState, *noState]{}
	_ appmodule.HasServices      = Module[noState, *noState]{}
)

type noState struct{ proto.Message }

func (*noState) Validate() error { return nil }

func (Module[G, P]) IsAppModule()                                        {}
func (Module[G, P]) IsOnePerModuleType()                                 {}
func (m Module[G, P]) Name() string                                      { return m.ModuleName }
func (m Module[G, P]) ConsensusVersion() uint64                          { return m.Version }
func (Module[G, P]) RegisterLegacyAminoCodec(*codec.LegacyAmino)         {}
func (m Module[G, P]) AutoCLIOptions() *autocliv1.ModuleOptions          { return m.CLI }
func (m Module[G, P]) RegisterInterfaces(r codectypes.InterfaceRegistry) { m.Interfaces(r) }

func (m Module[G, P]) RegisterGRPCGatewayRoutes(ctx client.Context, mux *gwruntime.ServeMux) {
	if err := m.Gateway(context.Background(), mux, ctx); err != nil {
		panic(err)
	}
}

func (m Module[G, P]) RegisterServices(r grpc.ServiceRegistrar) error {
	m.Services(r)
	return nil
}

func (m Module[G, P]) DefaultGenesis(cdc codec.JSONCodec) json.RawMessage {
	return cdc.MustMarshalJSON(m.Default())
}

func (m Module[G, P]) ValidateGenesis(cdc codec.JSONCodec, _ client.TxEncodingConfig, bz json.RawMessage) error {
	state := P(new(G))
	if err := cdc.UnmarshalJSON(bz, state); err != nil {
		return fmt.Errorf("decode genesis of %s: %w", m.ModuleName, err)
	}
	return state.Validate()
}

func (m Module[G, P]) InitGenesis(ctx sdk.Context, cdc codec.JSONCodec, bz json.RawMessage) {
	state := P(new(G))
	cdc.MustUnmarshalJSON(bz, state)
	if err := state.Validate(); err != nil {
		panic(fmt.Errorf("genesis of %s: %w", m.ModuleName, err))
	}
	if err := m.Init(ctx, state); err != nil {
		panic(fmt.Errorf("genesis of %s: %w", m.ModuleName, err))
	}
}

func (m Module[G, P]) ExportGenesis(ctx sdk.Context, cdc codec.JSONCodec) json.RawMessage {
	state, err := m.Export(ctx)
	if err != nil {
		panic(fmt.Errorf("export %s: %w", m.ModuleName, err))
	}
	return cdc.MustMarshalJSON(state)
}

func (m Module[G, P]) GenerateGenesisState(s *module.SimulationState) {
	state := m.Default()
	if m.Random != nil {
		state = m.Random()
	}
	s.GenState[m.ModuleName] = s.Cdc.MustMarshalJSON(state)
}

func (Module[G, P]) RegisterStoreDecoder(simtypes.StoreDecoderRegistry) {}

func (Module[G, P]) WeightedOperations(module.SimulationState) []simtypes.WeightedOperation {
	return nil
}
