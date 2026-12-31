package app_test

import (
	"encoding/hex"
	"encoding/json"
	"math/big"
	"math/rand"
	"testing"

	abci "github.com/cometbft/cometbft/abci/types"
	dbm "github.com/cosmos/cosmos-db"
	transfertypes "github.com/cosmos/ibc-go/v11/modules/apps/transfer/types"
	"github.com/stretchr/testify/require"

	"cosmossdk.io/log/v2"
	sdkmath "cosmossdk.io/math"

	"github.com/cosmos/cosmos-sdk/baseapp"
	"github.com/cosmos/cosmos-sdk/server"
	simtestutil "github.com/cosmos/cosmos-sdk/testutil/sims"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	govv1 "github.com/cosmos/cosmos-sdk/x/gov/types/v1"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"

	"github.com/arazshirafkan/Wanger-blockchain/chain/app"
	assetstypes "github.com/arazshirafkan/Wanger-blockchain/chain/x/assets/types"
)

func requireCode(t *testing.T, want error, res *abci.ExecTxResult) {
	t.Helper()
	space, code, _ := sdkerrorsInfo(want)
	require.Equal(t, code, res.Code, res.Log)
	require.Equal(t, space, res.Codespace, res.Log)
}

func sdkerrorsInfo(err error) (string, uint32, string) {
	type coded interface {
		Codespace() string
		ABCICode() uint32
	}
	c := err.(coded)
	return c.Codespace(), c.ABCICode(), err.Error()
}

func TestAddressesUseTheWangerPrefix(t *testing.T) {
	addr := sdk.AccAddress(make([]byte, 20))
	require.Contains(t, addr.String(), "wanger1")
	require.Contains(t, sdk.ValAddress(addr).String(), "wangervaloper1")
	require.Contains(t, sdk.ConsAddress(addr).String(), "wangervalcons1")
	_, err := sdk.AccAddressFromBech32("cosmos1qqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqnrql8a")
	require.Error(t, err, "an address of another chain must be refused")
}

func TestNativeTokenMetadata(t *testing.T) {
	require.NoError(t, app.NativeTokenMetadata().Validate())
	c := newChain(t)
	meta, ok := c.app.BankKeeper.GetDenomMetaData(c.ctx(), app.BaseDenom)
	require.True(t, ok)
	require.Equal(t, app.DisplayDenom, meta.Display)
}

func TestTransferMovesFundsAndChargesTheFee(t *testing.T) {
	c := newChain(t)
	res := c.block(c.tx(0, nil, c.send(0, 1, 1_000)))
	require.Zero(t, res[0].Code, res[0].Log)
	require.Equal(t, startFunds-1_000-testFee, c.balance(0))
	require.Equal(t, startFunds+1_000, c.balance(1))
	require.Equal(t, uint64(1), c.app.AccountKeeper.GetAccount(c.ctx(), c.addr(0)).GetSequence())
}

func TestFeesGoToValidatorsAndTheCommunityPool(t *testing.T) {
	c := newChain(t)
	c.block(c.tx(0, nil, c.send(0, 1, 1_000)))
	collector := c.app.AccountKeeper.GetModuleAddress(authtypes.FeeCollectorName)
	require.Equal(t, testFee, c.app.BankKeeper.GetBalance(c.ctx(), collector, app.BaseDenom).Amount.Int64())

	c.block() // the next block hands the collected fees out
	require.True(t, c.app.BankKeeper.GetBalance(c.ctx(), collector, app.BaseDenom).IsZero())
	pool, err := c.app.DistrKeeper.FeePool.Get(c.ctx())
	require.NoError(t, err)
	community := pool.CommunityPool.AmountOf(app.BaseDenom)
	rewards := c.app.DistrKeeper.GetTotalRewards(c.ctx())
	require.True(t, community.IsPositive())
	require.Equal(t, sdkmath.LegacyNewDec(testFee), community.Add(rewards.AmountOf(app.BaseDenom)))
}

func TestRejectedTransactions(t *testing.T) {
	huge := sdkmath.NewIntFromBigInt(new(big.Int).Lsh(big.NewInt(1), 255))
	for name, tc := range map[string]struct {
		change  func(*txOpts)
		msg     func(*testChain) sdk.Msg
		want    error
		feePaid bool
	}{
		"signature for another chain": {change: func(o *txOpts) { o.chainID = "wanger-other-1" }, want: sdkerrors.ErrUnauthorized},
		"signature by another key":    {change: func(o *txOpts) { o.key = newKey("thief") }, want: sdkerrors.ErrInvalidPubKey},
		"wrong account number":        {change: func(o *txOpts) { o.number += 7 }, want: sdkerrors.ErrUnauthorized},
		"sequence from the future":    {change: func(o *txOpts) { o.sequence++ }, want: sdkerrors.ErrWrongSequence},
		"fee above the balance":       {change: func(o *txOpts) { o.fee = wang(startFunds + 1) }, want: sdkerrors.ErrInsufficientFunds},
		"fee in an unknown token": {
			change: func(o *txOpts) { o.fee = sdk.NewCoins(sdk.NewInt64Coin("other", testFee)) }, want: sdkerrors.ErrInsufficientFee,
		},
		"amount above the balance": {
			msg: func(c *testChain) sdk.Msg { return c.send(0, 1, startFunds) }, want: sdkerrors.ErrInsufficientFunds, feePaid: true,
		},
		"amount that would overflow": {
			msg: func(c *testChain) sdk.Msg {
				return banktypes.NewMsgSend(c.addr(0), c.addr(1), sdk.Coins{{Denom: app.BaseDenom, Amount: huge}})
			}, want: sdkerrors.ErrInsufficientFunds, feePaid: true,
		},
		"zero amount": {
			msg: func(c *testChain) sdk.Msg {
				return banktypes.NewMsgSend(c.addr(0), c.addr(1), sdk.Coins{{Denom: app.BaseDenom, Amount: sdkmath.ZeroInt()}})
			}, want: sdkerrors.ErrInvalidCoins, feePaid: true,
		},
		"negative amount": {
			msg: func(c *testChain) sdk.Msg {
				return banktypes.NewMsgSend(c.addr(0), c.addr(1), sdk.Coins{{Denom: app.BaseDenom, Amount: sdkmath.NewInt(-5)}})
			}, want: sdkerrors.ErrInvalidCoins, feePaid: true,
		},
		"recipient of another chain": {
			msg: func(c *testChain) sdk.Msg {
				return &banktypes.MsgSend{
					FromAddress: c.addr(0).String(), ToAddress: "cosmos1qqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqnrql8a", Amount: wang(1),
				}
			}, want: sdkerrors.ErrInvalidAddress, feePaid: true,
		},
		"recipient is a module account": {
			msg: func(c *testChain) sdk.Msg {
				return banktypes.NewMsgSend(c.addr(0), authtypes.NewModuleAddress("bonded_tokens_pool"), wang(1))
			}, want: sdkerrors.ErrUnauthorized, feePaid: true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			c := newChain(t)
			msg := c.send(0, 1, 1_000)
			if tc.msg != nil {
				msg = tc.msg(c)
			}
			supply := c.supply()
			res := c.block(c.tx(0, tc.change, msg))
			requireCode(t, tc.want, res[0])
			paid := int64(0)
			if tc.feePaid { // the message failed after the fee was taken
				paid = testFee
			}
			require.Equal(t, startFunds-paid, c.balance(0))
			require.Equal(t, startFunds, c.balance(1))
			require.Equal(t, supply, c.supply())
		})
	}
}

func TestReplayIsRejected(t *testing.T) {
	c := newChain(t)
	tx := c.tx(0, nil, c.send(0, 1, 1_000))
	res := c.block(tx, tx)
	require.Zero(t, res[0].Code, res[0].Log)
	requireCode(t, sdkerrors.ErrWrongSequence, res[1])
	requireCode(t, sdkerrors.ErrWrongSequence, c.block(tx)[0])
	require.Equal(t, startFunds+1_000, c.balance(1), "the transfer must happen once")
}

func TestTamperedTransactionIsRejected(t *testing.T) {
	c := newChain(t)
	tx := c.tx(0, nil, c.send(0, 1, 1_000))
	i := indexOf(tx, []byte("1000"))
	require.Positive(t, i)
	tx[i] = '9'
	requireCode(t, sdkerrors.ErrUnauthorized, c.block(tx)[0])
	require.Equal(t, startFunds, c.balance(1))
}

func TestMempoolEnforcesTheFeeFloor(t *testing.T) {
	c := newChain(t, baseapp.SetMinGasPrices("0.025"+app.BaseDenom))
	check := func(fee int64) *abci.ResponseCheckTx {
		tx := c.tx(0, func(o *txOpts) { o.fee = wang(fee) }, c.send(0, 1, 1))
		res, err := c.app.CheckTx(&abci.RequestCheckTx{Tx: tx, Type: abci.CheckTxType_New})
		require.NoError(t, err)
		return res
	}
	require.Equal(t, sdkerrors.ErrInsufficientFee.ABCICode(), check(4_999).Code)
	require.Zero(t, check(5_000).Code)
}

func TestNobodyCanMintTheNativeToken(t *testing.T) {
	for name, perms := range app.GetMaccPerms() {
		if name != transfertypes.ModuleName {
			require.NotContains(t, perms, authtypes.Minter, "module account %s", name)
		}
	}
	c := newChain(t)
	// IBC mints vouchers for tokens of other chains, and nothing else.
	mint := func(denom string) error {
		return c.app.TransferKeeper.BankKeeper.MintCoins(c.ctx(), transfertypes.ModuleName, sdk.NewCoins(sdk.NewInt64Coin(denom, 1)))
	}
	require.ErrorContains(t, mint(app.BaseDenom), "must not mint")
	require.ErrorContains(t, mint("ibcx"), "must not mint")
	require.NoError(t, mint(transfertypes.NewDenom("other", transfertypes.NewHop("transfer", "channel-0")).IBCDenom()))
	require.Panics(t, func() {
		_ = c.app.BankKeeper.MintCoins(c.ctx(), "gov", wang(1))
	})
}

func TestStateSurvivesARestart(t *testing.T) {
	c := newChain(t)
	c.block(c.tx(0, nil, c.send(0, 1, 1_000)))
	height, hash := c.app.LastBlockHeight(), c.app.LastCommitID().Hash

	c.open()
	require.Equal(t, height, c.app.LastBlockHeight())
	require.Equal(t, hash, c.app.LastCommitID().Hash)
	require.Equal(t, startFunds+1_000, c.balance(1))
	require.Zero(t, c.block(c.tx(1, nil, c.send(1, 2, 7)))[0].Code)
}

// TestReplicasAgree runs random transfers, valid and invalid, on three
// independent instances. Every block must give the same state hash and never
// change the supply.
func TestReplicasAgree(t *testing.T) {
	f := newFixture(t, 4, 3)
	replicas := []*testChain{f.start(t), f.start(t), f.start(t)}
	rnd := rand.New(rand.NewSource(20261230))
	supply := replicas[0].supply()
	for range 60 {
		var txs [][]byte
		for signer := range f.keys {
			amount := rnd.Int63n(startFunds * 2)
			txs = append(txs, replicas[0].tx(signer, nil, replicas[0].send(signer, rnd.Intn(3), amount)))
		}
		for _, r := range replicas {
			r.block(txs...)
			require.Equal(t, replicas[0].app.LastCommitID().Hash, r.app.LastCommitID().Hash, "height %d", r.app.LastBlockHeight())
		}
		require.Equal(t, supply, replicas[0].supply())
	}
}

func TestExportedStateStartsANewChain(t *testing.T) {
	c := newChain(t)
	c.block(c.tx(0, nil, c.send(0, 1, 1_000)))
	c.block()
	exported, err := c.app.ExportAppStateAndValidators(true, nil, nil)
	require.NoError(t, err)

	next := &testChain{t: t, db: dbm.NewMemDB(), home: t.TempDir(), valSet: c.valSet, keys: c.keys, now: c.now}
	next.open()
	_, err = next.app.InitChain(&abci.RequestInitChain{
		ChainId: testChainID, Time: c.now, ConsensusParams: &exported.ConsensusParams, AppStateBytes: exported.AppState, InitialHeight: 1,
	})
	require.NoError(t, err)
	next.block()
	require.Equal(t, startFunds+1_000, next.balance(1))
	require.Equal(t, c.supply(), next.supply())
}

func TestInvalidGenesisIsRefused(t *testing.T) {
	f := newFixture(t, 1, 1)
	start := func(state []byte) error {
		c := &testChain{t: t, db: dbm.NewMemDB(), home: t.TempDir()}
		c.open()
		var err error
		func() {
			defer func() {
				if r := recover(); r != nil {
					err = sdkerrors.ErrPanic.Wrapf("%v", r)
				}
			}()
			_, err = c.app.InitChain(&abci.RequestInitChain{
				ChainId: testChainID, ConsensusParams: testConsensusParams(), AppStateBytes: state, InitialHeight: 1,
			})
		}()
		return err
	}
	require.NoError(t, start(f.state))
	require.Error(t, start([]byte("{")))

	var state map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(f.state, &state))
	var bank map[string]any
	require.NoError(t, json.Unmarshal(state["bank"], &bank))
	bank["supply"] = []map[string]string{{"denom": app.BaseDenom, "amount": "1"}}
	state["bank"], _ = json.Marshal(bank)
	forged, err := json.Marshal(state)
	require.NoError(t, err)
	require.ErrorContains(t, start(forged), "supply")
}

func TestParallelExecutorIsRefused(t *testing.T) {
	opts := simtestutil.AppOptionsMap{"home": t.TempDir(), server.FlagBlockExecutor: "block-stm"}
	require.PanicsWithValue(t, `block-executor "block-stm" is not supported by wangerd, use "sequential"`, func() {
		app.New(log.NewNopLogger(), dbm.NewMemDB(), true, opts)
	})
}

// FuzzTransactionBytes feeds arbitrary bytes to the mempool check and to block
// execution. Neither may panic, accept the bytes or change balances.
func FuzzTransactionBytes(f *testing.F) {
	c := newChain(f)
	valid := map[string]bool{}
	for _, msg := range []sdk.Msg{
		c.send(0, 1, 1_000),
		&banktypes.MsgMultiSend{Inputs: []banktypes.Input{{Address: c.addr(0).String(), Coins: wang(5)}}, Outputs: []banktypes.Output{{Address: c.addr(1).String(), Coins: wang(5)}}},
		&stakingtypes.MsgDelegate{DelegatorAddress: c.addr(0).String(), ValidatorAddress: sdk.ValAddress(c.addr(0)).String(), Amount: wang(5)[0]},
		&govv1.MsgVote{ProposalId: 1, Voter: c.addr(0).String(), Option: govv1.OptionYes},
		&assetstypes.MsgCreateCollection{Issuer: c.addr(0).String(), Id: "abc"},
	} {
		raw := c.tx(0, nil, msg)
		valid[string(raw)] = true
		f.Add(append(raw[:len(raw)-1:len(raw)-1], raw[len(raw)-1]^1)) // a wrong signature
		f.Add(raw[:len(raw)-1])
	}
	f.Add([]byte{})
	seed, _ := hex.DecodeString("0a00120012000a")
	f.Add(seed)
	f.Fuzz(func(t *testing.T, data []byte) {
		c.t = t
		if valid[string(data)] {
			t.Skip()
		}
		if res, err := c.app.CheckTx(&abci.RequestCheckTx{Tx: data, Type: abci.CheckTxType_New}); err == nil {
			require.NotZero(t, res.Code)
		}
		// A block costs a hundred times more than the check. What cannot be decoded takes the same way in every block, so a few are enough.
		if _, err := c.app.TxConfig().TxDecoder()(data); err != nil && len(data)%64 != 0 {
			return
		}
		before := [3]int64{c.balance(0), c.balance(1), c.balance(2)}
		require.NotZero(t, c.block(data)[0].Code)
		require.Equal(t, before, [3]int64{c.balance(0), c.balance(1), c.balance(2)})
	})
}
