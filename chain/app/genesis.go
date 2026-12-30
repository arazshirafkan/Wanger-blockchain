package app

import (
	"encoding/json"

	"github.com/cosmos/cosmos-sdk/codec"
	"github.com/cosmos/cosmos-sdk/types/module"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
)

// GenesisState maps a module name to the raw JSON of its genesis state.
type GenesisState = map[string]json.RawMessage

// DefaultGenesis returns the default state of every module, plus the display
// metadata of the native token.
func DefaultGenesis(cdc codec.JSONCodec, basics module.BasicManager) GenesisState {
	state := basics.DefaultGenesis(cdc)
	var bank banktypes.GenesisState
	cdc.MustUnmarshalJSON(state[banktypes.ModuleName], &bank)
	bank.DenomMetadata = []banktypes.Metadata{NativeTokenMetadata()}
	state[banktypes.ModuleName] = cdc.MustMarshalJSON(&bank)
	return state
}
