package app

import (
	"path/filepath"

	clienthelpers "cosmossdk.io/client/v2/helpers"

	sdk "github.com/cosmos/cosmos-sdk/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
)

// Chain identity. Every value here is provisional until the public testnet
// genesis is approved: changing one of them later breaks existing addresses,
// keys or balances.
const (
	// BaseDenom is the unit used in state and transactions.
	BaseDenom = "uwang"
	// DisplayDenom is the unit people see: 1 WANG = 10^DisplayExponent uwang.
	DisplayDenom    = "wang"
	DisplaySymbol   = "WANG"
	DisplayExponent = 6

	// AccountAddressPrefix is the Bech32 prefix of account addresses (wanger1...).
	AccountAddressPrefix   = "wanger"
	AccountPubKeyPrefix    = AccountAddressPrefix + sdk.PrefixPublic
	ValidatorAddressPrefix = AccountAddressPrefix + sdk.PrefixValidator + sdk.PrefixOperator
	ValidatorPubKeyPrefix  = ValidatorAddressPrefix + sdk.PrefixPublic
	ConsensusAddressPrefix = AccountAddressPrefix + sdk.PrefixValidator + sdk.PrefixConsensus
	ConsensusPubKeyPrefix  = ConsensusAddressPrefix + sdk.PrefixPublic

	// CoinType is the BIP-44 coin type. 118 is the shared Cosmos value; a chain of
	// its own needs a SLIP-44 registration first (docs/architecture, ADR-0006).
	CoinType = 118
)

// DefaultNodeHome is the node directory when --home is not given.
var DefaultNodeHome string

func init() {
	home, err := clienthelpers.GetNodeHomeDirectory(".wanger")
	if err != nil {
		panic(err)
	}
	DefaultNodeHome = filepath.Clean(home)

	// Module default genesis states take their denomination from this variable.
	sdk.DefaultBondDenom = BaseDenom

	cfg := sdk.GetConfig()
	cfg.SetBech32PrefixForAccount(AccountAddressPrefix, AccountPubKeyPrefix)
	cfg.SetBech32PrefixForValidator(ValidatorAddressPrefix, ValidatorPubKeyPrefix)
	cfg.SetBech32PrefixForConsensusNode(ConsensusAddressPrefix, ConsensusPubKeyPrefix)
	cfg.SetCoinType(CoinType)
}

// NativeTokenMetadata tells wallets and explorers how to display the native token.
func NativeTokenMetadata() banktypes.Metadata {
	return banktypes.Metadata{
		Description: "Native test token of the Wanger network. It has no monetary value.",
		DenomUnits: []*banktypes.DenomUnit{
			{Denom: BaseDenom, Exponent: 0},
			{Denom: DisplayDenom, Exponent: DisplayExponent},
		},
		Base:    BaseDenom,
		Display: DisplayDenom,
		Name:    "Wanger (test token)",
		Symbol:  DisplaySymbol,
	}
}
