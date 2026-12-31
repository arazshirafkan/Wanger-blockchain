package app_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	sdkmath "cosmossdk.io/math"

	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	consensustypes "github.com/cosmos/cosmos-sdk/x/consensus/types"
	distrtypes "github.com/cosmos/cosmos-sdk/x/distribution/types"
	govtypes "github.com/cosmos/cosmos-sdk/x/gov/types"
	govv1 "github.com/cosmos/cosmos-sdk/x/gov/types/v1"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"
	upgradetypes "github.com/cosmos/cosmos-sdk/x/upgrade/types"

	"github.com/arazshirafkan/Wanger-blockchain/chain/app"
	feestypes "github.com/arazshirafkan/Wanger-blockchain/chain/x/fees/types"
)

// govChain is a chain whose first account holds almost all of the stake. It shows what a majority can and cannot do.
type govChain struct {
	*testChain
	authority string
	proposals uint64
}

const deposit = 10_000_000

func newGovChain(t *testing.T) *govChain {
	c := &govChain{testChain: newChain(t), authority: authtypes.NewModuleAddress(govtypes.ModuleName).String()}
	params, err := c.app.GovKeeper.Params.Get(c.ctx())
	require.NoError(t, err)
	short := 5 * time.Second
	params.VotingPeriod, params.MaxDepositPeriod = &short, &short
	half := short / 2
	params.ExpeditedVotingPeriod = &half
	params.MinDeposit, params.ExpeditedMinDeposit = wang(deposit), wang(5*deposit)
	require.NoError(t, c.app.GovKeeper.Params.Set(c.uncached(), params))
	validators, err := c.app.StakingKeeper.GetAllValidators(c.ctx())
	require.NoError(t, err)
	c.must(0, stakingtypes.NewMsgDelegate(c.addr(0).String(), validators[0].OperatorAddress, sdk.NewInt64Coin(app.BaseDenom, startFunds/2)))
	c.must(1, stakingtypes.NewMsgDelegate(c.addr(1).String(), validators[0].OperatorAddress, sdk.NewInt64Coin(app.BaseDenom, startFunds*2/5)))
	return c
}

// propose submits a proposal, lets accounts 0 and 1 vote and returns the finished proposal.
func (c *govChain) propose(amount int64, votes []govv1.VoteOption, msgs ...sdk.Msg) govv1.Proposal {
	c.t.Helper()
	msg, err := govv1.NewMsgSubmitProposal(msgs, wang(amount), c.addr(2).String(), "", "a title", "a summary", false)
	require.NoError(c.t, err)
	c.must(2, msg)
	c.proposals++
	for i, option := range votes {
		c.must(i, govv1.NewMsgVote(c.addr(i), c.proposals, option, ""))
	}
	for range 8 {
		c.block()
	}
	p, err := c.app.GovKeeper.Proposals.Get(c.ctx(), c.proposals)
	require.NoError(c.t, err)
	return p
}

var (
	yes  = []govv1.VoteOption{govv1.OptionYes}
	veto = []govv1.VoteOption{govv1.OptionYes, govv1.OptionNoWithVeto}
)

func TestGovernanceOutcomes(t *testing.T) {
	c := newGovChain(t)
	c.must(0, distrtypes.NewMsgFundCommunityPool(wang(1_000_000), c.addr(0).String()))
	spend := &distrtypes.MsgCommunityPoolSpend{Authority: c.authority, Recipient: c.addr(2).String(), Amount: wang(400_000)}

	// Nobody votes: no quorum, so nothing happens.
	before := c.balance(2)
	require.Equal(t, govv1.StatusRejected, c.propose(deposit, nil, spend).Status)
	require.Equal(t, before-testFee, c.balance(2), "the deposit comes back")

	passed := c.propose(deposit, yes, spend)
	require.Equal(t, govv1.StatusPassed, passed.Status, passed.FailedReason)
	require.Equal(t, before-2*testFee+400_000, c.balance(2))

	// More than one third of the votes is a veto: rejected, and the deposit is burned.
	before, supply := c.balance(2), c.supply()
	require.Equal(t, govv1.StatusRejected, c.propose(deposit, veto, spend).Status)
	require.Equal(t, before-testFee-deposit, c.balance(2))
	require.Equal(t, supply.SubRaw(deposit), c.supply())
}

// Even a majority cannot do these things. The proposal passes, but its message fails and changes nothing.
func TestGovernanceCannotPassTheLimits(t *testing.T) {
	c := newGovChain(t)
	price := func(p string) sdk.DecCoin {
		return sdk.DecCoin{Denom: app.BaseDenom, Amount: sdkmath.LegacyMustNewDecFromStr(p)}
	}
	current, err := c.app.ConsensusParamsKeeper.ParamsStore.Get(c.ctx())
	require.NoError(t, err)
	tooBig := *current.Block
	tooBig.MaxBytes = 1 << 40
	supply := c.supply()
	for name, msg := range map[string]sdk.Msg{
		"a fee floor that nobody can pay": &feestypes.MsgUpdateParams{Authority: c.authority, Params: feestypes.Params{MinGasPrice: price("2")}},
		"more than the community pool":    &distrtypes.MsgCommunityPoolSpend{Authority: c.authority, Recipient: c.addr(2).String(), Amount: wang(1_000_000_000)},
		"an upgrade in the past":          &upgradetypes.MsgSoftwareUpgrade{Authority: c.authority, Plan: upgradetypes.Plan{Name: "x", Height: 1}},
		"blocks above the hard limit": &consensustypes.MsgUpdateParams{
			Authority: c.authority, Block: &tooBig, Evidence: current.Evidence, Validator: current.Validator, Abci: current.Abci,
		},
	} {
		p := c.propose(deposit, yes, msg)
		require.Equal(t, govv1.StatusFailed, p.Status, name)
		require.NotEmpty(t, p.FailedReason, name)
	}
	params, err := c.app.FeesKeeper.Params.Get(c.ctx())
	require.NoError(t, err)
	require.Equal(t, price("0.025"), params.MinGasPrice)
	require.Equal(t, supply, c.supply())
	c.block(c.tx(0, nil, c.send(0, 1, 1)))
}

// Proposals that would act for somebody else are refused when they are submitted.
func TestGovernanceActsOnlyForItself(t *testing.T) {
	c := newGovChain(t)
	for name, msg := range map[string]sdk.Msg{
		"the money of a user":   banktypes.NewMsgSend(c.addr(0), c.addr(2), wang(1)),
		"another authority":     &feestypes.MsgUpdateParams{Authority: c.addr(2).String(), Params: feestypes.DefaultGenesis().Params},
		"the vote of a user":    govv1.NewMsgVote(c.addr(0), 1, govv1.OptionYes, ""),
		"the stake of a user":   stakingtypes.NewMsgUndelegate(c.addr(0).String(), sdk.ValAddress(c.addr(0)).String(), sdk.NewInt64Coin(app.BaseDenom, 1)),
		"tokens out of nothing": banktypes.NewMsgSend(authtypes.NewModuleAddress(stakingtypes.BondedPoolName), c.addr(2), wang(1)),
	} {
		submit, err := govv1.NewMsgSubmitProposal([]sdk.Msg{msg}, wang(deposit), c.addr(2).String(), "", "a title", "a summary", false)
		require.NoError(t, err)
		code, _ := c.deliver(2, submit)
		require.NotZero(t, code, name)
	}
	// Spam: a proposal without its deposit disappears and never reaches a vote.
	submit, err := govv1.NewMsgSubmitProposal([]sdk.Msg{&feestypes.MsgUpdateParams{Authority: c.authority, Params: feestypes.DefaultGenesis().Params}},
		wang(deposit/2), c.addr(2).String(), "", "a title", "a summary", false)
	require.NoError(t, err)
	c.must(2, submit)
	require.NotZero(t, c.block(c.tx(0, nil, govv1.NewMsgVote(c.addr(0), 1, govv1.OptionYes, "")))[0].Code)
	for range 8 {
		c.block()
	}
	_, err = c.app.GovKeeper.Proposals.Get(c.ctx(), 1)
	require.Error(t, err)
}

// The new floor counts from the next block on.
func TestGovernanceChangesTheFeeFloor(t *testing.T) {
	c := newGovChain(t)
	params := feestypes.Params{MinGasPrice: sdk.NewDecCoinFromDec(app.BaseDenom, sdkmath.LegacyNewDecWithPrec(5, 2))}
	require.Equal(t, govv1.StatusPassed, c.propose(deposit, yes, &feestypes.MsgUpdateParams{Authority: c.authority, Params: params}).Status)
	require.NotZero(t, c.block(c.tx(0, nil, c.send(0, 1, 1)))[0].Code)
	require.Zero(t, c.block(c.tx(0, withFee(wang(2*testFee)), c.send(0, 1, 1)))[0].Code)
}
