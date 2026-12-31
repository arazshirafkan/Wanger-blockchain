package networks_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	sdkmath "cosmossdk.io/math"

	"github.com/cosmos/cosmos-sdk/client/tx"
	"github.com/cosmos/cosmos-sdk/crypto/hd"
	"github.com/cosmos/cosmos-sdk/crypto/keys/ed25519"
	"github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/tx/signing"
	authsigning "github.com/cosmos/cosmos-sdk/x/auth/signing"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"

	"github.com/arazshirafkan/Wanger-blockchain/chain/app"
	"github.com/arazshirafkan/Wanger-blockchain/chain/networks"
)

var start = time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC)

type founder struct {
	key       cryptotypes.PrivKey
	consensus cryptotypes.PubKey
}

func newFounder(name string) founder {
	return founder{secp256k1.GenPrivKeyFromSecret([]byte(name)), ed25519.GenPrivKeyFromSecret([]byte(name)).PubKey()}
}

func (f founder) address() string { return sdk.AccAddress(f.key.PubKey().Address()).String() }

func (f founder) gentx(t *testing.T, a *app.App, chainID string, stake int64) json.RawMessage {
	t.Helper()
	msg, err := stakingtypes.NewMsgCreateValidator(
		sdk.ValAddress(f.key.PubKey().Address()).String(), f.consensus, sdk.NewInt64Coin(app.BaseDenom, stake), stakingtypes.NewDescription("v", "", "", "", ""),
		stakingtypes.NewCommissionRates(sdkmath.LegacyMustNewDecFromStr("0.05"), sdkmath.LegacyMustNewDecFromStr("0.2"), sdkmath.LegacyMustNewDecFromStr("0.01")), sdkmath.OneInt())
	require.NoError(t, err)
	b := a.TxConfig().NewTxBuilder()
	require.NoError(t, b.SetMsgs(msg))
	b.SetGasLimit(200_000)
	mode := signing.SignMode_SIGN_MODE_DIRECT
	data := authsigning.SignerData{Address: f.address(), ChainID: chainID, PubKey: f.key.PubKey()}
	require.NoError(t, b.SetSignatures(signing.SignatureV2{PubKey: f.key.PubKey(), Data: &signing.SingleSignatureData{SignMode: mode}}))
	sig, err := tx.SignWithPrivKey(t.Context(), mode, data, b, f.key, a.TxConfig(), 0)
	require.NoError(t, err)
	require.NoError(t, b.SetSignatures(sig))
	raw, err := a.TxConfig().TxJSONEncoder()(b.GetTx())
	require.NoError(t, err)
	return raw
}

func TestBuildIsTheSameForEverybody(t *testing.T) {
	a := newApp(t)
	p, err := networks.Get("testnet")
	require.NoError(t, err)
	x, y := newFounder("x"), newFounder("y")
	tx1, tx2 := x.gentx(t, a, p.ChainID, 5_000_000), y.gentx(t, a, p.ChainID, 5_000_000)
	list := []networks.Allocation{{x.address(), 10_000_000, "validator"}, {y.address(), 10_000_000, "validator"}}

	first, err := p.Build(a, start, list, []json.RawMessage{tx1, tx2})
	require.NoError(t, err)
	var indented strings.Builder
	encoder := json.NewEncoder(&indented)
	encoder.SetIndent(" ", "   ")
	require.NoError(t, encoder.Encode(tx1))
	second, err := p.Build(newApp(t), start.In(time.FixedZone("Tehran", 12600)), []networks.Allocation{list[1], list[0]}, []json.RawMessage{tx2, json.RawMessage(indented.String())})
	require.NoError(t, err)
	require.Equal(t, string(first), string(second), "order, time zone and spaces of the inputs must not matter")

	m, err := p.Describe(a, first, "v1", "abc")
	require.NoError(t, err)
	require.Equal(t, 2, m.Validators)
	require.Equal(t, "20000000uwang", m.Supply)
	require.Len(t, m.TrialHash, 64)
	changed := strings.Replace(string(first), `"10000000"`, `"10000001"`, 1)
	_, err = p.Describe(a, []byte(changed), "v1", "abc")
	require.Error(t, err, "the supply no longer fits the balances")
}

// Development keys must not come into a public network, neither as an allocation nor as a validator.
func TestAPublicNetworkRefusesKnownKeys(t *testing.T) {
	a, x := newApp(t), newFounder("x")
	derive := func(phrase string, coin, index uint32) founder {
		raw, err := hd.Secp256k1.Derive()(phrase, "", hd.CreateHDPath(coin, 0, index).String())
		require.NoError(t, err)
		return founder{&secp256k1.PrivKey{Key: raw}, ed25519.GenPrivKeyFromSecret([]byte("k")).PubKey()}
	}
	abandon, junk := strings.Repeat("abandon ", 11)+"about", strings.Repeat("test ", 11)+"junk"
	for name, known := range map[string]founder{
		"test vector, test network": derive(abandon, 1, 0),
		"test vector, Cosmos":       derive(abandon, 118, 7),
		"development tool":          derive(junk, 60, 0),
		"load test":                 newFounder("load test account 0"),
	} {
		t.Run(name, func(t *testing.T) {
			for network, refused := range map[string]bool{"testnet": true, "local": false} {
				p, err := networks.Get(network)
				require.NoError(t, err)
				list := []networks.Allocation{{x.address(), 10_000_000, "validator"}, {known.address(), 10_000_000, "?"}}
				for _, gentxs := range [][]json.RawMessage{
					{x.gentx(t, a, p.ChainID, 5_000_000)},
					{x.gentx(t, a, p.ChainID, 5_000_000), known.gentx(t, a, p.ChainID, 5_000_000)},
				} {
					_, err = p.Build(a, start, list, gentxs)
					if refused {
						require.ErrorContains(t, err, "whose key is public")
					} else {
						require.NoError(t, err)
					}
				}
			}
		})
	}
}

func TestBuildFindsMistakes(t *testing.T) {
	a := newApp(t)
	p, err := networks.Get("testnet")
	require.NoError(t, err)
	x, y := newFounder("x"), newFounder("y")
	thief := y
	thief.consensus = x.consensus
	good := []networks.Allocation{{x.address(), 10_000_000, "validator"}, {y.address(), 10_000_000, "validator"}}
	own := x.gentx(t, a, p.ChainID, 5_000_000)
	for reason, c := range map[string]struct {
		list []networks.Allocation
		txs  []json.RawMessage
	}{
		"has no validators":                {good, nil},
		"two allocations":                  {append(good, good[0]), []json.RawMessage{own}},
		"stakes 5000000uwang but has 0":    {good[1:], []json.RawMessage{own}},
		"stakes 20000000uwang but has":     {good, []json.RawMessage{x.gentx(t, a, p.ChainID, 20_000_000)}},
		"the same consensus key":           {good, []json.RawMessage{own, thief.gentx(t, a, p.ChainID, 5_000_000)}},
		"two genesis transactions for":     {good, []json.RawMessage{own, func() json.RawMessage { z := x; z.consensus = y.consensus; return z.gentx(t, a, p.ChainID, 1_000_000) }()}},
		"does not start with this genesis": {good, []json.RawMessage{x.gentx(t, a, "wanger-local-1", 5_000_000)}}, // signed for another chain
		"failed to decode gentx":           {good, []json.RawMessage{json.RawMessage(`{"a":1}`)}},
		"allocation to":                    {append(good, networks.Allocation{Address: "cosmos1x", Amount: 1, Purpose: "?"}), []json.RawMessage{own}},
	} {
		_, err := p.Build(a, start, c.list, c.txs)
		require.ErrorContains(t, err, reason)
	}
	for _, text := range []string{"", "address,uwang,purpose\n", "a,b\n1,2\n", "address,uwang,purpose\nx,1.5,p\n", "address,uwang,purpose\nx,-1,p\n", "address,uwang,purpose\nx,1,\n"} {
		_, err := networks.ReadAllocations(strings.NewReader(text))
		require.Error(t, err, text)
	}
}
