package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"math/rand"
	"testing"
	"time"

	abci "github.com/cometbft/cometbft/abci/types"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	cmttypes "github.com/cometbft/cometbft/types"
	dbm "github.com/cosmos/cosmos-db"
	"github.com/stretchr/testify/require"

	"cosmossdk.io/log/v2"
	sdkmath "cosmossdk.io/math"

	"github.com/cosmos/cosmos-sdk/baseapp"
	"github.com/cosmos/cosmos-sdk/client"
	clienttx "github.com/cosmos/cosmos-sdk/client/tx"
	"github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
	"github.com/cosmos/cosmos-sdk/testutil/mock"
	simtestutil "github.com/cosmos/cosmos-sdk/testutil/sims"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/tx/signing"
	authsigning "github.com/cosmos/cosmos-sdk/x/auth/signing"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	slashingtypes "github.com/cosmos/cosmos-sdk/x/slashing/types"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"

	"github.com/arazshirafkan/Wanger-blockchain/chain/app"
)

const (
	testChainID = "wanger-unit-1"
	testGas     = uint64(200_000)
	testFee     = int64(5_000)
	startFunds  = int64(1_000_000_000)
)

// testChain drives one App the way CometBFT does: finalize, then commit.
type testChain struct {
	t      testing.TB
	app    *app.App
	db     dbm.DB
	home   string
	valSet *cmttypes.ValidatorSet
	keys   []*secp256k1.PrivKey
	now    time.Time
}

// fixture is a genesis that several apps can start from.
type fixture struct {
	valSet *cmttypes.ValidatorSet
	keys   []*secp256k1.PrivKey
	state  []byte
	time   time.Time
}

func newFixture(t testing.TB, validators, accounts int) fixture {
	t.Helper()
	f := fixture{time: time.Unix(1_800_000_000, 0).UTC()}
	var vals []*cmttypes.Validator
	for range validators {
		pub, err := mock.NewPV().GetPubKey()
		require.NoError(t, err)
		vals = append(vals, cmttypes.NewValidator(pub, 1))
	}
	f.valSet = cmttypes.NewValidatorSet(vals)

	var accs []authtypes.GenesisAccount
	var balances []banktypes.Balance
	for i := range accounts {
		key := secp256k1.GenPrivKeyFromSecret([]byte{byte(i), 'w', byte(i >> 8)})
		f.keys = append(f.keys, key)
		addr := sdk.AccAddress(key.PubKey().Address())
		accs = append(accs, authtypes.NewBaseAccount(addr, key.PubKey(), uint64(i), 0))
		balances = append(balances, banktypes.Balance{Address: addr.String(), Coins: wang(startFunds)})
	}
	probe := app.New(log.NewNopLogger(), dbm.NewMemDB(), true, simtestutil.NewAppOptionsWithFlagHome(t.TempDir()))
	state, err := simtestutil.GenesisStateWithValSet(probe.AppCodec(), probe.DefaultGenesis(), f.valSet, accs, balances...)
	require.NoError(t, err)

	// The SDK helper drops the token metadata, funds the pool of bonded stake for
	// one validator only, and leaves out the signing info that is created when a
	// validator bonds.
	cdc := probe.AppCodec()
	var bank banktypes.GenesisState
	cdc.MustUnmarshalJSON(state[banktypes.ModuleName], &bank)
	bank.DenomMetadata = []banktypes.Metadata{app.NativeTokenMetadata()}
	bank.Supply = nil // recomputed from the balances
	pool := authtypes.NewModuleAddress(stakingtypes.BondedPoolName).String()
	for i := range bank.Balances {
		if bank.Balances[i].Address == pool {
			bank.Balances[i].Coins = bank.Balances[i].Coins.MulInt(sdkmath.NewInt(int64(validators)))
		}
	}
	state[banktypes.ModuleName] = cdc.MustMarshalJSON(&bank)
	var slashing slashingtypes.GenesisState
	cdc.MustUnmarshalJSON(state[slashingtypes.ModuleName], &slashing)
	for _, v := range vals {
		addr := sdk.ConsAddress(v.Address)
		slashing.SigningInfos = append(slashing.SigningInfos, slashingtypes.SigningInfo{
			Address: addr.String(), ValidatorSigningInfo: slashingtypes.NewValidatorSigningInfo(addr, 0, 0, time.Unix(0, 0).UTC(), false, 0),
		})
	}
	state[slashingtypes.ModuleName] = cdc.MustMarshalJSON(&slashing)

	f.state, err = json.Marshal(state)
	require.NoError(t, err)
	return f
}

func (f fixture) start(t testing.TB, opts ...func(*baseapp.BaseApp)) *testChain {
	t.Helper()
	c := &testChain{t: t, db: dbm.NewMemDB(), home: t.TempDir(), valSet: f.valSet, keys: f.keys, now: f.time}
	c.open(opts...)
	_, err := c.app.InitChain(&abci.RequestInitChain{
		ChainId: testChainID, Time: f.time, ConsensusParams: testConsensusParams(),
		AppStateBytes: f.state, InitialHeight: 1,
	})
	require.NoError(t, err)
	c.block()
	return c
}

// testConsensusParams are the ones of the SDK, without the account of a Cosmos chain that they make the authority.
func testConsensusParams() *cmtproto.ConsensusParams {
	params := *simtestutil.DefaultConsensusParams
	params.Authority = nil
	return &params
}

func newChain(t testing.TB, opts ...func(*baseapp.BaseApp)) *testChain {
	return newFixture(t, 1, 3).start(t, opts...)
}

// open (re)creates the App on the chain's database, like a node restart.
func (c *testChain) open(opts ...func(*baseapp.BaseApp)) {
	c.app = app.New(log.NewNopLogger(), c.db, true, simtestutil.NewAppOptionsWithFlagHome(c.home),
		append([]func(*baseapp.BaseApp){baseapp.SetChainID(testChainID)}, opts...)...)
}

// block executes one block and returns the result of each transaction.
func (c *testChain) block(txs ...[]byte) []*abci.ExecTxResult {
	c.t.Helper()
	c.now = c.now.Add(time.Second)
	res, err := c.app.FinalizeBlock(&abci.RequestFinalizeBlock{
		Height: c.app.LastBlockHeight() + 1, Time: c.now, Txs: txs,
		Hash: c.app.LastCommitID().Hash, NextValidatorsHash: c.valSet.Hash(),
		ProposerAddress:   c.valSet.Validators[0].Address,
		DecidedLastCommit: c.lastCommit(),
	})
	require.NoError(c.t, err)
	_, err = c.app.Commit()
	require.NoError(c.t, err)
	return res.TxResults
}

func (c *testChain) lastCommit() abci.CommitInfo {
	var info abci.CommitInfo
	if c.app.LastBlockHeight() < 1 {
		return info
	}
	for _, v := range c.valSet.Validators {
		info.Votes = append(info.Votes, abci.VoteInfo{
			Validator: abci.Validator{Address: v.Address, Power: v.VotingPower}, BlockIdFlag: 2,
		})
	}
	return info
}

func (c *testChain) ctx() sdk.Context { return c.app.NewContext(true) }

// uncached writes to the committed state, as a vote would do.
func (c *testChain) uncached() sdk.Context {
	return sdk.NewContext(c.app.CommitMultiStore(), cmtproto.Header{Height: c.app.LastBlockHeight()}, false, log.NewNopLogger())
}

func (c *testChain) addr(i int) sdk.AccAddress { return sdk.AccAddress(c.keys[i].PubKey().Address()) }

func (c *testChain) balance(i int) int64 {
	return c.app.BankKeeper.GetBalance(c.ctx(), c.addr(i), app.BaseDenom).Amount.Int64()
}

func (c *testChain) supply() sdkmath.Int {
	return c.app.BankKeeper.GetSupply(c.ctx(), app.BaseDenom).Amount
}

// txOpts holds what a well-behaved client would fill in; tests break one field at a time.
type txOpts struct {
	chainID  string
	fee      sdk.Coins
	number   uint64
	sequence uint64
	key      cryptotypes.PrivKey
}

func (c *testChain) tx(signer int, change func(*txOpts), msgs ...sdk.Msg) []byte {
	c.t.Helper()
	acc := c.app.AccountKeeper.GetAccount(c.ctx(), c.addr(signer))
	o := txOpts{chainID: testChainID, fee: wang(testFee), number: acc.GetAccountNumber(), sequence: acc.GetSequence(), key: c.keys[signer]}
	if change != nil {
		change(&o)
	}
	tx, err := simtestutil.GenSignedMockTx(rand.New(rand.NewSource(1)), c.app.TxConfig(), msgs, o.fee, testGas,
		o.chainID, []uint64{o.number}, []uint64{o.sequence}, o.key)
	require.NoError(c.t, err)
	bz, err := c.app.TxConfig().TxEncoder()(tx)
	require.NoError(c.t, err)
	return bz
}

// sign completes a transaction with the current number and sequence of the signer.
func (c *testChain) sign(builder client.TxBuilder, signer int) []byte {
	c.t.Helper()
	acc := c.app.AccountKeeper.GetAccount(c.ctx(), c.addr(signer))
	config, key := c.app.TxConfig(), c.keys[signer]
	empty := signing.SignatureV2{
		PubKey: key.PubKey(), Sequence: acc.GetSequence(), Data: &signing.SingleSignatureData{SignMode: signing.SignMode_SIGN_MODE_DIRECT},
	}
	require.NoError(c.t, builder.SetSignatures(empty))
	data := authsigning.SignerData{
		Address: c.addr(signer).String(), ChainID: testChainID, AccountNumber: acc.GetAccountNumber(), Sequence: acc.GetSequence(), PubKey: key.PubKey(),
	}
	sig, err := clienttx.SignWithPrivKey(context.Background(), signing.SignMode_SIGN_MODE_DIRECT, data, builder, key, config, acc.GetSequence())
	require.NoError(c.t, err)
	require.NoError(c.t, builder.SetSignatures(sig))
	bz, err := config.TxEncoder()(builder.GetTx())
	require.NoError(c.t, err)
	return bz
}

func (c *testChain) send(from, to int, amount int64) sdk.Msg {
	return banktypes.NewMsgSend(c.addr(from), c.addr(to), wang(amount))
}

func wang(amount int64) sdk.Coins { return sdk.NewCoins(sdk.NewInt64Coin(app.BaseDenom, amount)) }

func newKey(secret string) *secp256k1.PrivKey { return secp256k1.GenPrivKeyFromSecret([]byte(secret)) }

func indexOf(haystack, needle []byte) int { return bytes.Index(haystack, needle) }
