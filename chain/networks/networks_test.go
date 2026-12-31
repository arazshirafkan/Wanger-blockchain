package networks_test

import (
	"encoding/json"
	"testing"
	"time"

	dbm "github.com/cosmos/cosmos-db"
	"github.com/stretchr/testify/require"

	"cosmossdk.io/log/v2"

	simtestutil "github.com/cosmos/cosmos-sdk/testutil/sims"
	genutiltypes "github.com/cosmos/cosmos-sdk/x/genutil/types"

	"github.com/arazshirafkan/Wanger-blockchain/chain/app"
	"github.com/arazshirafkan/Wanger-blockchain/chain/networks"
)

func newDoc(t *testing.T, a *app.App, chainID string) *genutiltypes.AppGenesis {
	t.Helper()
	state, err := json.Marshal(a.DefaultGenesis())
	require.NoError(t, err)
	return &genutiltypes.AppGenesis{ChainID: chainID, GenesisTime: time.Unix(1_800_000_000, 0), InitialHeight: 1, AppState: state}
}

func newApp(t *testing.T) *app.App {
	return app.New(log.NewNopLogger(), dbm.NewMemDB(), true, simtestutil.NewAppOptionsWithFlagHome(t.TempDir()))
}

func TestEveryProfileGivesAValidGenesis(t *testing.T) {
	a := newApp(t)
	seen := map[string]string{}
	for _, name := range networks.Names() {
		t.Run(name, func(t *testing.T) {
			p, err := networks.Get(name)
			require.NoError(t, err)
			require.Empty(t, seen[p.ChainID], "chain ids must be unique")
			seen[p.ChainID] = name

			doc := newDoc(t, a, p.ChainID)
			require.NoError(t, p.Apply(a.AppCodec(), doc))
			var state app.GenesisState
			require.NoError(t, json.Unmarshal(doc.AppState, &state))
			require.NoError(t, a.BasicModuleManager.ValidateGenesis(a.AppCodec(), a.TxConfig(), state))
			require.Positive(t, doc.Consensus.Params.Block.MaxGas, "blocks must have a gas limit")
			require.Equal(t, p.UnbondingTime, doc.Consensus.Params.Evidence.MaxAgeDuration)

			_, err = p.Check(a.AppCodec(), a.TxConfig(), a.BasicModuleManager, doc)
			require.ErrorContains(t, err, "balances must hold", "an unfunded genesis is not ready")
		})
	}
}

func TestMainnetHasNoProfile(t *testing.T) {
	require.Equal(t, 1, app.CoinType, "a mainnet profile needs its own SLIP-44 number; 1 is for test networks")
	for _, name := range []string{"mainnet", "production"} {
		_, err := networks.Get(name)
		require.ErrorIs(t, err, networks.ErrMainnetNotApproved)
	}
	_, err := networks.Get("nope")
	require.ErrorContains(t, err, "unknown network")
}

func TestApplyRefusesAnotherChainID(t *testing.T) {
	a := newApp(t)
	p, err := networks.Get("local")
	require.NoError(t, err)
	require.ErrorContains(t, p.Apply(a.AppCodec(), newDoc(t, a, "wanger-testnet-1")), "chain id")
}

func TestCheckFindsChangedParameters(t *testing.T) {
	a := newApp(t)
	p, err := networks.Get("local")
	require.NoError(t, err)
	other, err := networks.Get("integration")
	require.NoError(t, err)
	other.ChainID = p.ChainID
	doc := newDoc(t, a, p.ChainID)
	require.NoError(t, other.Apply(a.AppCodec(), doc))
	_, err = p.Check(a.AppCodec(), a.TxConfig(), a.BasicModuleManager, doc)
	require.ErrorContains(t, err, "consensus parameters differ")
}

// Since SDK v0.54 a consensus parameter can name an account that controls the parameters of the standard modules
// instead of governance. No genesis of a Wanger network may have such an administrator.
func TestCheckFindsAHiddenAdministrator(t *testing.T) {
	a := newApp(t)
	p, err := networks.Get("testnet")
	require.NoError(t, err)
	doc := newDoc(t, a, p.ChainID)
	require.NoError(t, p.Apply(a.AppCodec(), doc))
	require.Empty(t, doc.Consensus.Params.Authority.Authority)
	doc.Consensus.Params.Authority.Authority = "wanger1qqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqcup3ec"
	_, err = p.Check(a.AppCodec(), a.TxConfig(), a.BasicModuleManager, doc)
	require.ErrorContains(t, err, "consensus parameters differ")
}
