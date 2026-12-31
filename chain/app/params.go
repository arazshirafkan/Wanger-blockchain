package app

import (
	"os"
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

	// CoinType is the BIP-44 coin type. SLIP-44 allocates 1 to "Testnet (all coins)", so it is right for every Wanger test network and
	// for nothing else. Money of real value needs a number that is allocated to Wanger alone. There is none yet, and to apply for it is
	// a decision of the owner (docs/governance/OWNER_DECISIONS.md). TestMainnetHasNoProfile keeps the two apart.
	CoinType = 1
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

	// Without a fixed name the SDK finds these settings by host name, path of the program and process number, and asks for them again for
	// every address. A renamed file or a new host name would give a running node other settings and with them another state.
	if err := os.Setenv(sdk.EnvConfigScope, AccountAddressPrefix); err != nil {
		panic(err)
	}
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
