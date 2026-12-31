//go:build sims

package app_test

// Randomised simulation: many accounts send random messages of every module to
// one App. Adapted from the Cosmos SDK simapp (Apache-2.0, THIRD_PARTY_NOTICES.md).

import (
	"encoding/json"
	"sync"
	"testing"

	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	dbm "github.com/cosmos/cosmos-db"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"cosmossdk.io/log/v2"

	"github.com/cosmos/cosmos-sdk/baseapp"
	servertypes "github.com/cosmos/cosmos-sdk/server/types"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	simtestutil "github.com/cosmos/cosmos-sdk/testutil/sims"
	sims "github.com/cosmos/cosmos-sdk/testutil/simsx"
	sdk "github.com/cosmos/cosmos-sdk/types"
	simtypes "github.com/cosmos/cosmos-sdk/types/simulation"
	authzkeeper "github.com/cosmos/cosmos-sdk/x/authz/keeper"
	"github.com/cosmos/cosmos-sdk/x/feegrant"
	simcli "github.com/cosmos/cosmos-sdk/x/simulation/client/cli"
	slashingtypes "github.com/cosmos/cosmos-sdk/x/slashing/types"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"
	upgradetypes "github.com/cosmos/cosmos-sdk/x/upgrade/types"

	"github.com/arazshirafkan/Wanger-blockchain/chain/app"
)

func init() { simcli.GetSimulatorFlags() }

// newSimApp has a small state cache. The simulation framework keeps the app of
// every finished seed until the test ends, and with full caches 38 of them need
// more memory than a CI machine has.
func newSimApp(
	logger log.Logger, db dbm.DB, loadLatest bool, options servertypes.AppOptions, baseAppOptions ...func(*baseapp.BaseApp),
) *app.App {
	return app.New(logger, db, loadLatest, options, append(baseAppOptions, baseapp.SetIAVLCacheSize(1000))...)
}

func TestFullAppSimulation(t *testing.T) {
	sims.Run(t, newSimApp, setupStateFactory)
}

func setupStateFactory(a *app.App) sims.SimStateFactory {
	return sims.SimStateFactory{
		Codec:         a.AppCodec(),
		AppStateFn:    simtestutil.AppStateFn(a.AppCodec(), a.SimulationManager(), a.DefaultGenesis()),
		BlockedAddr:   app.BlockedAddresses(),
		AccountSource: a.AccountKeeper,
		BalanceSource: a.BankKeeper,
	}
}

func TestAppImportExport(t *testing.T) {
	sims.Run(t, newSimApp, setupStateFactory, func(tb testing.TB, ti sims.TestInstance[*app.App], accs []simtypes.Account) {
		tb.Helper()
		a := ti.App
		tb.Log("exporting genesis...\n")
		exported, err := a.ExportAppStateAndValidators(false, nil, nil)
		require.NoError(tb, err)

		tb.Log("importing genesis...\n")
		newTestInstance := sims.NewSimulationAppInstance(tb, ti.Cfg, newSimApp)
		newApp := newTestInstance.App
		var genesisState app.GenesisState
		require.NoError(tb, json.Unmarshal(exported.AppState, &genesisState))
		ctxB := newApp.NewContextLegacy(true, cmtproto.Header{Height: a.LastBlockHeight()})
		_, err = newApp.ModuleManager.InitGenesis(ctxB, newApp.AppCodec(), genesisState)
		require.NoError(tb, err)
		err = newApp.StoreConsensusParams(ctxB, exported.ConsensusParams)
		require.NoError(tb, err)

		tb.Log("comparing stores...")
		// x/upgrade intentionally does not export upgrade state in genesis; see:
		// https://github.com/cosmos/cosmos-sdk/blob/19f58baf64317a985552dec73fea92a54033e8ed/x/upgrade/module.go#L151-L154
		skipStores := map[string]struct{}{
			upgradetypes.StoreKey: {},
		}
		// skip certain prefixes
		skipPrefixes := map[string][][]byte{
			stakingtypes.StoreKey: {
				stakingtypes.UnbondingQueueKey, stakingtypes.RedelegationQueueKey, stakingtypes.ValidatorQueueKey,
				stakingtypes.HistoricalInfoKey, stakingtypes.UnbondingIDKey, stakingtypes.UnbondingIndexKey,
				stakingtypes.UnbondingTypeKey,
				stakingtypes.ValidatorUpdatesKey, // todo (Alex): double check why there is a diff with test-sim-import-export
			},
			authzkeeper.StoreKey:   {authzkeeper.GrantQueuePrefix},
			feegrant.StoreKey:      {feegrant.FeeAllowanceQueueKeyPrefix},
			slashingtypes.StoreKey: {slashingtypes.ValidatorMissedBlockBitmapKeyPrefix},
		}
		assertEqualStores(tb, a, newApp, a.SimulationManager().StoreDecoders, skipPrefixes, skipStores)
	})
}

// TestAppStateDeterminism runs each random scenario three times and compares the state hashes.
func TestAppStateDeterminism(t *testing.T) {
	const runs = 3
	seeds := []int64{simcli.NewConfigFromFlags().Seed}
	if seeds[0] == simcli.DefaultSeedValue {
		// Fixed, so that a failure can be repeated. With random ones a run sometimes got a seed without validators, which the framework skips.
		seeds = []int64{1, 2, 3}
	}
	var all []int64
	for _, seed := range seeds {
		for range runs {
			all = append(all, seed)
		}
	}
	var mu sync.Mutex
	hashes := map[int64][]byte{}
	sims.RunWithSeeds(t, newSimApp, setupStateFactory, all, nil, func(tb testing.TB, ti sims.TestInstance[*app.App], _ []simtypes.Account) {
		tb.Helper()
		mu.Lock()
		defer mu.Unlock()
		hash := ti.App.LastCommitID().Hash
		require.NotEmpty(tb, hash)
		if first, ok := hashes[ti.Cfg.Seed]; ok {
			require.Equal(tb, first, hash, "seed %d gives different states", ti.Cfg.Seed)
		}
		hashes[ti.Cfg.Seed] = hash
	})
}

type comparableStoreApp interface {
	LastBlockHeight() int64
	NewContextLegacy(isCheckTx bool, header cmtproto.Header) sdk.Context
	GetKey(storeKey string) *storetypes.KVStoreKey
	GetStoreKeys() []storetypes.StoreKey
}

func assertEqualStores(
	tb testing.TB,
	app, newApp comparableStoreApp,
	storeDecoders simtypes.StoreDecoderRegistry,
	skipPrefixes map[string][][]byte,
	skipStores map[string]struct{},
) {
	tb.Helper()
	ctxA := app.NewContextLegacy(true, cmtproto.Header{Height: app.LastBlockHeight()})
	ctxB := newApp.NewContextLegacy(true, cmtproto.Header{Height: app.LastBlockHeight()})

	storeKeys := app.GetStoreKeys()
	require.NotEmpty(tb, storeKeys)

	for _, appKeyA := range storeKeys {
		// only compare kvstores
		if _, ok := appKeyA.(*storetypes.KVStoreKey); !ok {
			continue
		}

		keyName := appKeyA.Name()
		if _, skip := skipStores[keyName]; skip {
			continue
		}
		appKeyB := newApp.GetKey(keyName)

		storeA := ctxA.KVStore(appKeyA)
		storeB := ctxB.KVStore(appKeyB)

		failedKVAs, failedKVBs := simtestutil.DiffKVStores(storeA, storeB, skipPrefixes[keyName])
		require.Equal(tb, len(failedKVAs), len(failedKVBs), "unequal sets of key-values to compare %s, key stores %s and %s", keyName, appKeyA, appKeyB)

		tb.Logf("compared %d different key/value pairs between %s and %s\n", len(failedKVAs), appKeyA, appKeyB)
		if !assert.Equal(tb, 0, len(failedKVAs), simtestutil.GetSimulationLog(keyName, storeDecoders, failedKVAs, failedKVBs)) {
			for _, v := range failedKVAs {
				tb.Logf("store mismatch: %q\n", v)
			}
			tb.FailNow()
		}
	}
}
