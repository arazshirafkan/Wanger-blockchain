package app_test

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"testing"

	"github.com/stretchr/testify/require"

	sdk "github.com/cosmos/cosmos-sdk/types"
	govtypes "github.com/cosmos/cosmos-sdk/x/gov/types"

	identitykeeper "github.com/arazshirafkan/Wanger-blockchain/chain/x/identity/keeper"
	"github.com/arazshirafkan/Wanger-blockchain/chain/x/identity/types"
)

func hash(text string) []byte { h := sha256.Sum256([]byte(text)); return h[:] }

func didKey(name, seed string) types.VerificationMethod {
	pub := ed25519.NewKeyFromSeed(hash(seed)).Public().(ed25519.PublicKey)
	return types.VerificationMethod{Id: name, Type: types.KeyType_KEY_TYPE_ED25519, PublicKey: pub, Authentication: true, Assertion: true}
}

// deliver runs one message in a block and returns its error code and log.
func (c *testChain) deliver(signer int, msg sdk.Msg) (uint32, string) {
	c.t.Helper()
	res := c.block(c.tx(signer, nil, msg))[0]
	return res.Code, res.Codespace
}

func (c *testChain) must(signer int, msg sdk.Msg) {
	c.t.Helper()
	res := c.block(c.tx(signer, nil, msg))[0]
	require.Zero(c.t, res.Code, res.Log)
}

func (c *testChain) refuse(signer int, want interface{ ABCICode() uint32 }, msg sdk.Msg) {
	c.t.Helper()
	code, space := c.deliver(signer, msg)
	require.Equal(c.t, want.ABCICode(), code)
	require.Equal(c.t, want.(interface{ Codespace() string }).Codespace(), space)
}

func TestIdentityLifecycle(t *testing.T) {
	c := newChain(t)
	alice, bob, thief := c.addr(0).String(), c.addr(1).String(), c.addr(2).String()
	create := &types.MsgCreateDid{Controller: alice, Salt: hash("salt"), Recovery: bob, Methods: []types.VerificationMethod{didKey("key-1", "a")}}
	c.must(0, create)
	id := types.NewID(c.addr(0), hash("salt"))
	query := identitykeeper.NewQueryServer(c.app.IdentityKeeper)
	get := func() types.DidDocument {
		res, err := query.Did(c.ctx(), &types.QueryDidRequest{Id: id})
		require.NoError(t, err)
		return res.Document
	}
	require.Equal(t, uint64(1), get().Version)
	c.refuse(0, types.ErrExists, create)

	// Rotation by the controller. A second change with the same version is refused.
	rotate := &types.MsgUpdateDid{Signer: alice, Id: id, Version: 1, Controller: alice, Recovery: bob, Methods: []types.VerificationMethod{didKey("key-2", "b")}}
	stolen := *rotate
	stolen.Signer, stolen.Controller = thief, thief
	c.refuse(2, types.ErrNotAllowed, &stolen)
	c.must(0, rotate)
	c.refuse(0, types.ErrVersion, rotate)
	require.Equal(t, "key-2", get().Methods[0].Id)

	// Alice loses her key: Bob, the recovery account, hands the DID to a new controller.
	c.must(1, &types.MsgUpdateDid{Signer: bob, Id: id, Version: 2, Controller: bob, Methods: []types.VerificationMethod{didKey("key-3", "c")}})
	c.refuse(0, types.ErrNotAllowed, &types.MsgDeactivateDid{Signer: alice, Id: id})

	// Revocation is final and only for the controller.
	commitment := hash("status id of a credential")
	revoke := &types.MsgRevokeCredential{Signer: bob, Issuer: id, Commitment: commitment}
	c.refuse(2, types.ErrNotAllowed, &types.MsgRevokeCredential{Signer: thief, Issuer: id, Commitment: commitment})
	revoked := func() bool {
		res, err := query.Revocation(c.ctx(), &types.QueryRevocationRequest{Issuer: id, Commitment: hex.EncodeToString(commitment)})
		require.NoError(t, err)
		return res.Revoked
	}
	require.False(t, revoked())
	c.must(1, revoke)
	require.True(t, revoked())
	c.refuse(1, types.ErrExists, revoke)
	_, err := query.Revocation(c.ctx(), &types.QueryRevocationRequest{Issuer: types.NewID(c.addr(2), hash("x")), Commitment: hex.EncodeToString(commitment)})
	require.Error(t, err, "an unknown issuer must not look like a credential that is not revoked")

	c.must(1, &types.MsgDeactivateDid{Signer: bob, Id: id})
	require.Empty(t, get().Methods)
	require.True(t, revoked(), "revocations outlive the DID")
	c.refuse(1, types.ErrDeactivated, &types.MsgUpdateDid{Signer: bob, Id: id, Version: 4, Controller: bob, Methods: rotate.Methods})

	exported, err := c.app.IdentityKeeper.ExportGenesis(c.ctx())
	require.NoError(t, err)
	require.NoError(t, exported.Validate())
	require.Len(t, exported.Revocations, 1)
}

func TestIdentityRefusesBadContent(t *testing.T) {
	c := newChain(t)
	good := didKey("key-1", "a")
	with := func(change func(*types.VerificationMethod)) []types.VerificationMethod {
		m := good
		change(&m)
		return []types.VerificationMethod{m}
	}
	eleven := make([]types.VerificationMethod, 11)
	for i := range eleven {
		eleven[i] = didKey("key-"+string(rune('1'+i)), string(rune('a'+i)))
	}
	for name, methods := range map[string][]types.VerificationMethod{
		"no keys":              nil,
		"too many keys":        eleven,
		"a name as the key id": with(func(m *types.VerificationMethod) { m.Id = "Maryam Ahmadi" }),
		"no purpose":           with(func(m *types.VerificationMethod) { m.Authentication, m.Assertion = false, false }),
		"unknown type":         with(func(m *types.VerificationMethod) { m.Type = 9 }),
		"short key":            with(func(m *types.VerificationMethod) { m.PublicKey = m.PublicKey[:31] }),
		"low order point":      with(func(m *types.VerificationMethod) { m.PublicKey = append([]byte{1}, make([]byte, 31)...) }),
		"not on P-256": with(func(m *types.VerificationMethod) {
			m.Type, m.PublicKey = types.KeyType_KEY_TYPE_P256, append([]byte{2}, bytes.Repeat([]byte{0xff}, 32)...)
		}),
		"not on secp256k1": with(func(m *types.VerificationMethod) {
			m.Type, m.PublicKey = types.KeyType_KEY_TYPE_SECP256K1, append([]byte{2}, bytes.Repeat([]byte{0xff}, 32)...)
		}),
		"same key twice": {didKey("key-1", "a"), didKey("key-2", "a")},
		"same id twice":  {didKey("key-1", "a"), didKey("key-1", "b")},
	} {
		code, _ := c.deliver(0, &types.MsgCreateDid{Controller: c.addr(0).String(), Salt: hash("s"), Methods: methods})
		require.NotZero(t, code, name)
	}
	for _, salt := range [][]byte{nil, make([]byte, 32), hash("s")[:31]} {
		code, _ := c.deliver(0, &types.MsgCreateDid{Controller: c.addr(0).String(), Salt: salt, Methods: []types.VerificationMethod{good}})
		require.NotZero(t, code)
	}

	// Governance can stop new DIDs, but users keep control of theirs.
	c.must(0, &types.MsgCreateDid{Controller: c.addr(0).String(), Salt: hash("s"), Methods: []types.VerificationMethod{good}})
	c.refuse(0, govtypes.ErrInvalidSigner, &types.MsgUpdateParams{Authority: c.addr(0).String(), Params: types.Params{MaxMethods: 1}})
	require.NoError(t, c.app.IdentityKeeper.Params.Set(c.uncached(), types.Params{MaxMethods: 1}))
	c.refuse(0, types.ErrDisabled, &types.MsgCreateDid{Controller: c.addr(0).String(), Salt: hash("t"), Methods: []types.VerificationMethod{good}})
	c.must(0, &types.MsgDeactivateDid{Signer: c.addr(0).String(), Id: types.NewID(c.addr(0), hash("s"))})
}
