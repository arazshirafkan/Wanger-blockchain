package networks

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"

	cmttypes "github.com/cometbft/cometbft/types"
	"github.com/cosmos/gogoproto/proto"
	transfertypes "github.com/cosmos/ibc-go/v11/modules/apps/transfer/types"
	ibcexported "github.com/cosmos/ibc-go/v11/modules/core/exported"
	ibctypes "github.com/cosmos/ibc-go/v11/modules/core/types"

	sdkmath "cosmossdk.io/math"

	"github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/cosmos-sdk/codec"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/module"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	genutiltypes "github.com/cosmos/cosmos-sdk/x/genutil/types"
	govtypes "github.com/cosmos/cosmos-sdk/x/gov/types"
	govv1 "github.com/cosmos/cosmos-sdk/x/gov/types/v1"
	slashingtypes "github.com/cosmos/cosmos-sdk/x/slashing/types"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"

	"github.com/arazshirafkan/Wanger-blockchain/chain/app"
	assetstypes "github.com/arazshirafkan/Wanger-blockchain/chain/x/assets/types"
	feestypes "github.com/arazshirafkan/Wanger-blockchain/chain/x/fees/types"
	identitytypes "github.com/arazshirafkan/Wanger-blockchain/chain/x/identity/types"
)

func (p Profile) consensusParams() *cmttypes.ConsensusParams {
	params := cmttypes.DefaultConsensusParams()
	params.Block.MaxBytes = p.MaxBlockBytes
	params.Block.MaxGas = p.MaxBlockGas
	params.Evidence.MaxAgeDuration = p.UnbondingTime
	params.Evidence.MaxAgeNumBlocks = p.EvidenceBlocks
	params.Evidence.MaxBytes = min(params.Evidence.MaxBytes, p.MaxBlockBytes/10)
	params.Validator.PubKeyTypes = []string{cmttypes.ABCIPubKeyTypeEd25519}
	return params
}

func coins(amount int64) sdk.Coins { return sdk.NewCoins(sdk.NewInt64Coin(app.BaseDenom, amount)) }

func (p Profile) stakingParams() (stakingtypes.Params, error) {
	params := stakingtypes.DefaultParams()
	commission, err := sdkmath.LegacyNewDecFromStr(p.MinCommission)
	if err != nil {
		return params, fmt.Errorf("minimum commission: %w", err)
	}
	params.UnbondingTime = p.UnbondingTime
	params.MaxValidators = p.MaxValidators
	params.MinCommissionRate = commission
	return params, params.Validate()
}

func (p Profile) slashingParams() (slashingtypes.Params, error) {
	params := slashingtypes.DefaultParams()
	params.SignedBlocksWindow = p.SignedBlocksWindow
	params.DowntimeJailDuration = p.DowntimeJail
	for _, field := range []struct {
		value  string
		target *sdkmath.LegacyDec
	}{
		{p.MinSignedPerWindow, &params.MinSignedPerWindow},
		{p.SlashDoubleSign, &params.SlashFractionDoubleSign},
		{p.SlashDowntime, &params.SlashFractionDowntime},
	} {
		dec, err := sdkmath.LegacyNewDecFromStr(field.value)
		if err != nil {
			return params, fmt.Errorf("slashing parameters: %w", err)
		}
		*field.target = dec
	}
	return params, nil
}

func (p Profile) govParams() (govv1.Params, error) {
	params := govv1.DefaultParams()
	deposit, voting, expedited := p.DepositPeriod, p.VotingPeriod, p.ExpeditedVotingPeriod
	params.MaxDepositPeriod = &deposit
	params.VotingPeriod = &voting
	params.ExpeditedVotingPeriod = &expedited
	params.MinDeposit = coins(p.MinDeposit)
	params.ExpeditedMinDeposit = coins(p.ExpeditedMinDeposit)
	return params, params.ValidateBasic()
}

func (p Profile) feesParams() (feestypes.Params, error) {
	price, err := sdkmath.LegacyNewDecFromStr(p.MinGasPrice)
	if err != nil {
		return feestypes.Params{}, fmt.Errorf("minimum gas price: %w", err)
	}
	params := feestypes.Params{MinGasPrice: sdk.NewDecCoinFromDec(app.BaseDenom, price)}
	return params, params.Validate()
}

// profileModules are the modules whose parameters come from the profile.
var profileModules = []string{
	stakingtypes.ModuleName, slashingtypes.ModuleName, govtypes.ModuleName, feestypes.ModuleName, identitytypes.ModuleName,
	assetstypes.ModuleName, ibcexported.ModuleName, transfertypes.ModuleName,
}

// change decodes the genesis state of a module, changes it and encodes it again.
func change[G any, P interface {
	*G
	proto.Message
}](cdc codec.JSONCodec, state app.GenesisState, module string, f func(P)) error {
	g := P(new(G))
	if err := cdc.UnmarshalJSON(state[module], g); err != nil {
		return fmt.Errorf("genesis of %s: %w", module, err)
	}
	f(g)
	bz, err := cdc.MarshalJSON(g)
	if err != nil {
		return fmt.Errorf("genesis of %s: %w", module, err)
	}
	state[module] = bz
	return nil
}

// Apply writes the profile into a genesis document. Accounts, balances and
// genesis transactions are left alone.
func (p Profile) Apply(cdc codec.JSONCodec, doc *genutiltypes.AppGenesis) error {
	if doc.ChainID != p.ChainID {
		return fmt.Errorf("genesis has chain id %q but network %q uses %q", doc.ChainID, p.Name, p.ChainID)
	}
	var state app.GenesisState
	if err := json.Unmarshal(doc.AppState, &state); err != nil {
		return fmt.Errorf("decode app state: %w", err)
	}

	staking, err := p.stakingParams()
	if err != nil {
		return err
	}
	slashing, err := p.slashingParams()
	if err != nil {
		return err
	}
	gov, err := p.govParams()
	if err != nil {
		return err
	}
	fees, err := p.feesParams()
	if err != nil {
		return err
	}
	for _, err := range []error{
		change(cdc, state, stakingtypes.ModuleName, func(g *stakingtypes.GenesisState) { g.Params = staking }),
		change(cdc, state, slashingtypes.ModuleName, func(g *slashingtypes.GenesisState) { g.Params = slashing }),
		change(cdc, state, govtypes.ModuleName, func(g *govv1.GenesisState) { g.Params = &gov }),
		change(cdc, state, feestypes.ModuleName, func(g *feestypes.GenesisState) { g.Params = fees }),
		change(cdc, state, identitytypes.ModuleName, func(g *identitytypes.GenesisState) { g.Params = identitytypes.DefaultGenesis().Params }),
		change(cdc, state, assetstypes.ModuleName, func(g *assetstypes.GenesisState) { g.Params = assetstypes.DefaultGenesis().Params }),
		change(cdc, state, ibcexported.ModuleName, func(g *ibctypes.GenesisState) { g.ClientGenesis.Params = app.IBCClientParams() }),
		change(cdc, state, transfertypes.ModuleName, func(g *transfertypes.GenesisState) {
			g.Params = transfertypes.NewParams(p.IBCTransfers, p.IBCTransfers)
		}),
	} {
		if err != nil {
			return err
		}
	}
	if doc.AppState, err = json.MarshalIndent(state, "", "  "); err != nil {
		return err
	}
	if doc.Consensus == nil {
		doc.Consensus = &genutiltypes.ConsensusGenesis{}
	}
	doc.Consensus.Params = p.consensusParams()
	return doc.ValidateAndComplete()
}

// Report summarises a genesis document that passed Check.
type Report struct {
	ChainID    string   `json:"chain_id"`
	Accounts   int      `json:"accounts"`
	Supply     sdk.Coin `json:"supply"`
	Validators int      `json:"genesis_validators"`
}

// Check verifies that a genesis document is valid, carries exactly the
// parameters of the profile and only holds the native token.
func (p Profile) Check(cdc codec.JSONCodec, txConfig client.TxEncodingConfig, basics module.BasicManager, doc *genutiltypes.AppGenesis) (Report, error) {
	var report Report
	var state app.GenesisState
	if err := json.Unmarshal(doc.AppState, &state); err != nil {
		return report, fmt.Errorf("decode app state: %w", err)
	}
	if err := basics.ValidateGenesis(cdc, txConfig, state); err != nil {
		return report, fmt.Errorf("invalid genesis state: %w", err)
	}

	// Applying the profile to a correct document changes nothing.
	want := *doc
	if doc.Consensus != nil {
		consensus := *doc.Consensus
		want.Consensus = &consensus
	}
	if err := p.Apply(cdc, &want); err != nil {
		return report, err
	}
	if doc.Consensus == nil || !reflect.DeepEqual(doc.Consensus.Params, want.Consensus.Params) {
		return report, fmt.Errorf("consensus parameters differ from network %q", p.Name)
	}
	var wantState app.GenesisState
	if err := json.Unmarshal(want.AppState, &wantState); err != nil {
		return report, err
	}
	for _, name := range profileModules {
		same, err := sameJSON(state[name], wantState[name])
		if err != nil {
			return report, err
		}
		if !same {
			return report, fmt.Errorf("parameters of module %s differ from network %q", name, p.Name)
		}
	}

	var bank banktypes.GenesisState
	if err := cdc.UnmarshalJSON(state[banktypes.ModuleName], &bank); err != nil {
		return report, err
	}
	supply := sdk.NewCoins()
	for _, balance := range bank.Balances {
		supply = supply.Add(balance.Coins...)
	}
	if len(supply) != 1 || supply[0].Denom != app.BaseDenom {
		return report, fmt.Errorf("genesis balances must hold %s only, found %q", app.BaseDenom, supply)
	}

	genTxs := genutiltypes.GetGenesisStateFromAppState(cdc, state).GenTxs
	if len(genTxs) == 0 {
		return report, errors.New("genesis has no validators: collect the genesis transactions first")
	}
	if p.Public {
		if err := checkKnownKeys(doc.AppState); err != nil {
			return report, err
		}
	}
	return Report{ChainID: doc.ChainID, Accounts: len(bank.Balances), Supply: supply[0], Validators: len(genTxs)}, nil
}

func sameJSON(a, b json.RawMessage) (bool, error) {
	var x, y any
	if err := json.Unmarshal(a, &x); err != nil {
		return false, err
	}
	if err := json.Unmarshal(b, &y); err != nil {
		return false, err
	}
	return reflect.DeepEqual(x, y), nil
}
