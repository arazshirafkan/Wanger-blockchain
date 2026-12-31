package app_test

import (
	"testing"

	abci "github.com/cometbft/cometbft/abci/types"
	"github.com/stretchr/testify/require"

	sdkmath "cosmossdk.io/math"

	"github.com/cosmos/cosmos-sdk/baseapp"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	distrtypes "github.com/cosmos/cosmos-sdk/x/distribution/types"
	"github.com/cosmos/cosmos-sdk/x/feegrant"
	govtypes "github.com/cosmos/cosmos-sdk/x/gov/types"

	"github.com/arazshirafkan/Wanger-blockchain/chain/app"
	feeskeeper "github.com/arazshirafkan/Wanger-blockchain/chain/x/fees/keeper"
	feestypes "github.com/arazshirafkan/Wanger-blockchain/chain/x/fees/types"
)

func withFee(coins sdk.Coins) func(*txOpts) { return func(o *txOpts) { o.fee = coins } }

// A proposer can put any transaction into a block. The fee floor must hold there too.
func TestBlocksEnforceTheFeeFloor(t *testing.T) {
	for name, fee := range map[string]sdk.Coins{
		"no fee":       nil,
		"one too low":  wang(testFee - 1),
		"other token":  sdk.NewCoins(sdk.NewInt64Coin("other", testFee)),
		"extra token":  wang(testFee).Add(sdk.NewInt64Coin("other", 1)),
		"unsorted fee": {sdk.NewInt64Coin("zzz", 1), sdk.NewInt64Coin(app.BaseDenom, testFee)},
	} {
		t.Run(name, func(t *testing.T) {
			c := newChain(t)
			res := c.block(c.tx(0, withFee(fee), c.send(0, 1, 1)))
			require.NotZero(t, res[0].Code)
			require.Equal(t, startFunds, c.balance(0), "a refused transaction costs nothing")
			require.Equal(t, startFunds, c.balance(1))
		})
	}
	c := newChain(t)
	require.Zero(t, c.block(c.tx(0, nil, c.send(0, 1, 1)))[0].Code)
}

// The whole offer is charged, however high it is. Clients must protect their users.
func TestAnExcessiveFeeIsCharged(t *testing.T) {
	c := newChain(t)
	require.Zero(t, c.block(c.tx(0, withFee(wang(startFunds/2)), c.send(0, 1, 1)))[0].Code)
	require.Equal(t, startFunds/2-1, c.balance(0))
}

// A node may ask for more than the chain, but not for less.
func TestNodesCanOnlyRaiseTheFloor(t *testing.T) {
	check := func(local string, fee int64) uint32 {
		c := newChain(t, baseapp.SetMinGasPrices(local+app.BaseDenom))
		res, err := c.app.CheckTx(&abci.RequestCheckTx{Tx: c.tx(0, withFee(wang(fee)), c.send(0, 1, 1)), Type: abci.CheckTxType_New})
		require.NoError(t, err)
		return res.Code
	}
	low := sdkerrors.ErrInsufficientFee.ABCICode()
	require.Equal(t, low, check("0", testFee-1), "a local floor of zero does not switch the policy off")
	require.Zero(t, check("0", testFee))
	require.Equal(t, low, check("0.05", testFee), "the higher local floor counts")
	require.Zero(t, check("0.05", 2*testFee))
}

func TestPriorityFollowsTheGasPrice(t *testing.T) {
	c := newChain(t)
	price := func(fee int64) int64 {
		tx, err := c.app.TxConfig().TxDecoder()(c.tx(0, withFee(wang(fee)), c.send(0, 1, 1)))
		require.NoError(t, err)
		_, priority, err := c.app.FeesKeeper.CheckFee(c.ctx().WithBlockHeight(2), tx)
		require.NoError(t, err)
		return priority
	}
	require.Equal(t, int64(25_000), price(testFee))
	require.Greater(t, price(testFee+100), price(testFee))
}

func TestOnlyGovernanceChangesTheFeePolicy(t *testing.T) {
	gov := authtypes.NewModuleAddress(govtypes.ModuleName).String()
	params := func(price, denom string) feestypes.Params {
		return feestypes.Params{MinGasPrice: sdk.DecCoin{Denom: denom, Amount: sdkmath.LegacyMustNewDecFromStr(price)}}
	}
	c := newChain(t)
	server := feeskeeper.NewMsgServer(c.app.FeesKeeper)
	for name, msg := range map[string]*feestypes.MsgUpdateParams{
		"a user":           {Authority: c.addr(0).String(), Params: params("0.05", app.BaseDenom)},
		"above the limit":  {Authority: gov, Params: params("1.01", app.BaseDenom)},
		"negative":         {Authority: gov, Params: params("-0.1", app.BaseDenom)},
		"another token":    {Authority: gov, Params: params("0.05", "other")},
		"nothing":          {Authority: gov},
		"a malicious name": {Authority: gov, Params: params("0.05", "")},
	} {
		_, err := server.UpdateParams(c.ctx(), msg)
		require.Error(t, err, name)
	}
	// Signed by a user, the message fails in a block as well.
	msg := &feestypes.MsgUpdateParams{Authority: c.addr(0).String(), Params: params("0", app.BaseDenom)}
	require.NotZero(t, c.block(c.tx(0, nil, msg))[0].Code)

	_, err := server.UpdateParams(c.ctx(), &feestypes.MsgUpdateParams{Authority: gov, Params: params("0.05", app.BaseDenom)})
	require.NoError(t, err)
	now, err := c.app.FeesKeeper.Params.Get(c.ctx())
	require.NoError(t, err)
	require.Equal(t, "0.050000000000000000", now.MinGasPrice.Amount.String())
}

// The floor also holds for the account that pays for somebody else.
func TestFeeGrantsPayTheSameFloor(t *testing.T) {
	c := newChain(t)
	grant, err := feegrant.NewMsgGrantAllowance(&feegrant.BasicAllowance{SpendLimit: wang(2 * testFee)}, c.addr(0), c.addr(1))
	require.NoError(t, err)
	require.Zero(t, c.block(c.tx(0, nil, grant))[0].Code)

	send := func(fee int64) uint32 {
		builder := c.app.TxConfig().NewTxBuilder()
		require.NoError(t, builder.SetMsgs(c.send(1, 2, 1)))
		builder.SetGasLimit(testGas)
		builder.SetFeeAmount(wang(fee))
		builder.SetFeeGranter(c.addr(0))
		return c.block(c.sign(builder, 1))[0].Code
	}
	before := c.balance(0)
	require.Equal(t, sdkerrors.ErrInsufficientFee.ABCICode(), send(testFee-1))
	require.Zero(t, send(testFee))
	require.Equal(t, before-testFee, c.balance(0), "the granter pays")
	require.Equal(t, startFunds-1, c.balance(1))
	require.Zero(t, send(testFee))
	require.NotZero(t, send(testFee), "the limit of the grant holds")
}

func TestFeesAreSharedWithTheCommunityPool(t *testing.T) {
	c := newChain(t)
	pool := func() sdkmath.LegacyDec {
		p, err := c.app.DistrKeeper.FeePool.Get(c.ctx())
		require.NoError(t, err)
		return p.CommunityPool.AmountOf(app.BaseDenom)
	}
	c.block()
	before, supply := pool(), c.supply()
	c.block(c.tx(0, nil, c.send(0, 1, 1)))
	c.block()
	c.block()
	require.Equal(t, sdkmath.LegacyNewDec(testFee).Mul(distrtypes.DefaultParams().CommunityTax), pool().Sub(before))
	require.Equal(t, supply, c.supply())
}
