// Package types holds the fee policy of the chain.
package types

import (
	"fmt"

	sdkmath "cosmossdk.io/math"

	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/msgservice"
)

const (
	ModuleName = "fees"
	StoreKey   = ModuleName
)

var (
	// DefaultMinGasPrice is an engineering default, not an approved economic decision.
	DefaultMinGasPrice = sdkmath.LegacyNewDecWithPrec(25, 3)
	// HighestMinGasPrice is a limit that governance cannot pass. With a higher floor nobody
	// might be able to pay for the proposal that lowers it again.
	HighestMinGasPrice = sdkmath.LegacyOneDec()
)

func RegisterInterfaces(r codectypes.InterfaceRegistry) {
	r.RegisterImplementations((*sdk.Msg)(nil), &MsgUpdateParams{})
	msgservice.RegisterMsgServiceDesc(r, &_Msg_serviceDesc)
}

func DefaultGenesis() *GenesisState {
	return &GenesisState{Params: Params{MinGasPrice: sdk.NewDecCoinFromDec(sdk.DefaultBondDenom, DefaultMinGasPrice)}}
}

func (g *GenesisState) Validate() error { return g.Params.Validate() }

// Validate accepts a price of zero: then only the floors of the single nodes are left.
func (p Params) Validate() error {
	price := p.MinGasPrice
	if price.Amount.IsNil() {
		return fmt.Errorf("the minimum gas price is missing")
	}
	if err := price.Validate(); err != nil {
		return fmt.Errorf("minimum gas price: %w", err)
	}
	if price.Denom != sdk.DefaultBondDenom {
		return fmt.Errorf("fees are paid in %s, not in %s", sdk.DefaultBondDenom, price.Denom)
	}
	if price.Amount.GT(HighestMinGasPrice) {
		return fmt.Errorf("minimum gas price %s is above the limit of %s", price.Amount, HighestMinGasPrice)
	}
	return nil
}

// Required returns the lowest fee for a gas limit, rounded up.
func (p Params) Required(gas uint64) sdk.Coin {
	amount := p.MinGasPrice.Amount.MulInt(sdkmath.NewIntFromUint64(gas)).Ceil().TruncateInt()
	return sdk.NewCoin(p.MinGasPrice.Denom, amount)
}
