package app_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	govtypes "github.com/cosmos/cosmos-sdk/x/gov/types"

	assetskeeper "github.com/arazshirafkan/Wanger-blockchain/chain/x/assets/keeper"
	"github.com/arazshirafkan/Wanger-blockchain/chain/x/assets/types"
)

const (
	open     = types.TransferPolicy_TRANSFER_POLICY_OPEN
	approved = types.TransferPolicy_TRANSFER_POLICY_APPROVED
	bound    = types.TransferPolicy_TRANSFER_POLICY_NONE
)

func TestAssetRules(t *testing.T) {
	c := newChain(t)
	issuer, bob, carol := c.addr(0).String(), c.addr(1).String(), c.addr(2).String()
	for id, policy := range map[string]types.TransferPolicy{"free": open, "controlled": approved, "diploma": bound} {
		c.must(0, &types.MsgCreateCollection{Issuer: issuer, Id: id, Policy: policy, Freezable: id == "controlled", MaxAssets: 2})
		c.refuse(1, types.ErrNotAllowed, &types.MsgRegisterAsset{Issuer: bob, CollectionId: id, Id: "a", Owner: bob})
		c.must(0, &types.MsgRegisterAsset{Issuer: issuer, CollectionId: id, Id: "a", Owner: bob})
		c.refuse(0, types.ErrExists, &types.MsgRegisterAsset{Issuer: issuer, CollectionId: id, Id: "a", Owner: carol})
	}
	c.refuse(1, types.ErrExists, &types.MsgCreateCollection{Issuer: bob, Id: "free", Policy: open})
	transfer := func(signer int, collection, to string) *types.MsgTransferAsset {
		return &types.MsgTransferAsset{Owner: c.addr(signer).String(), CollectionId: collection, Id: "a", Receiver: to}
	}

	// Only the owner moves an asset, the issuer cannot take it back.
	c.refuse(0, types.ErrNotAllowed, transfer(0, "free", issuer))
	c.refuse(1, sdkerrors.ErrUnauthorized, transfer(1, "free", authtypes.NewModuleAddress(govtypes.ModuleName).String()))
	c.must(1, transfer(1, "free", carol))
	c.refuse(1, types.ErrNotAllowed, transfer(1, "free", bob))
	c.refuse(1, types.ErrTransfer, transfer(1, "diploma", carol))
	c.refuse(0, types.ErrNotAllowed, &types.MsgSetFrozen{Issuer: issuer, CollectionId: "free", Id: "a", Frozen: true})

	// An approval is for one receiver and for one transfer.
	c.refuse(1, types.ErrTransfer, transfer(1, "controlled", carol))
	c.refuse(1, types.ErrNotAllowed, &types.MsgApproveTransfer{Issuer: bob, CollectionId: "controlled", Id: "a", Receiver: carol})
	c.must(0, &types.MsgApproveTransfer{Issuer: issuer, CollectionId: "controlled", Id: "a", Receiver: carol})
	c.refuse(1, types.ErrTransfer, transfer(1, "controlled", issuer))
	c.must(0, &types.MsgSetFrozen{Issuer: issuer, CollectionId: "controlled", Id: "a", Frozen: true})
	c.refuse(1, types.ErrFrozen, transfer(1, "controlled", carol))
	c.refuse(1, types.ErrFrozen, &types.MsgRetireAsset{Owner: bob, CollectionId: "controlled", Id: "a"})
	c.must(0, &types.MsgSetFrozen{Issuer: issuer, CollectionId: "controlled", Id: "a"})
	c.must(1, transfer(1, "controlled", carol))
	c.refuse(2, types.ErrTransfer, transfer(2, "controlled", carol))

	// A retired id is gone for ever and still counts.
	c.must(2, &types.MsgRetireAsset{Owner: carol, CollectionId: "free", Id: "a"})
	c.refuse(2, types.ErrRetired, transfer(2, "free", bob))
	c.refuse(0, types.ErrExists, &types.MsgRegisterAsset{Issuer: issuer, CollectionId: "free", Id: "a", Owner: bob})
	c.must(0, &types.MsgRegisterAsset{Issuer: issuer, CollectionId: "free", Id: "b", Owner: bob})
	c.refuse(0, types.ErrFull, &types.MsgRegisterAsset{Issuer: issuer, CollectionId: "free", Id: "c", Owner: bob})

	c.must(0, &types.MsgUpdateCollection{Issuer: issuer, Id: "diploma", NewIssuer: bob, Close: true})
	c.refuse(0, types.ErrNotAllowed, &types.MsgUpdateCollection{Issuer: issuer, Id: "diploma"})
	c.refuse(1, types.ErrFull, &types.MsgRegisterAsset{Issuer: bob, CollectionId: "diploma", Id: "b", Owner: bob})

	for name, m := range map[string]types.Metadata{
		"uri without a hash": {Uri: "https://example.com/a"},
		"a script":           {Uri: "javascript:alert(1)", Sha256: hash("a")},
		"a password":         {Uri: "https://user:secret@example.com", Sha256: hash("a")},
		"not a hash":         {Uri: "https://example.com/a", Sha256: []byte("a")},
		"too long":           {Uri: "https://example.com/" + fmt.Sprintf("%0300d", 0), Sha256: hash("a")},
	} {
		code, _ := c.deliver(0, &types.MsgCreateCollection{Issuer: issuer, Id: "meta", Policy: open, Metadata: m})
		require.Equal(t, types.ErrInvalid.ABCICode(), code, name)
	}
	c.refuse(0, govtypes.ErrInvalidSigner, &types.MsgUpdateParams{Authority: issuer, Params: types.DefaultGenesis().Params})
}

// TestAssetsMatchAModel runs random messages against the module and against a simple model of who owns what.
func TestAssetsMatchAModel(t *testing.T) {
	c := newChain(t)
	users := []string{c.addr(0).String(), c.addr(1).String(), c.addr(2).String()}
	collections, ids := []string{"aaa", "bbb"}, []string{"1", "2", "3"}
	type model struct {
		owner, approved string
		frozen          bool
	}
	rapid.Check(t, func(r *rapid.T) {
		ctx, _ := c.ctx().CacheContext()
		server, query := assetskeeper.NewMsgServer(c.app.AssetsKeeper), assetskeeper.NewQueryServer(c.app.AssetsKeeper)
		policy := map[string]types.TransferPolicy{}
		for _, id := range collections {
			policy[id] = rapid.SampledFrom([]types.TransferPolicy{open, approved, bound}).Draw(r, "policy")
			_, err := server.CreateCollection(ctx, &types.MsgCreateCollection{Issuer: users[0], Id: id, Policy: policy[id], Freezable: true})
			require.NoError(r, err)
		}
		assets := map[string]*model{} // a nil entry is a retired asset
		r.Repeat(map[string]func(*rapid.T){
			"act": func(r *rapid.T) {
				col, id := rapid.SampledFrom(collections).Draw(r, "collection"), rapid.SampledFrom(ids).Draw(r, "id")
				user, to := rapid.SampledFrom(users).Draw(r, "user"), rapid.SampledFrom(users).Draw(r, "to")
				key := col + "/" + id
				a, exists := assets[key]
				live, isIssuer := exists && a != nil, user == users[0]
				var err error
				var allowed bool
				switch rapid.SampledFrom([]string{"register", "transfer", "approve", "freeze", "retire"}).Draw(r, "action") {
				case "register":
					allowed = isIssuer && !exists
					if _, err = server.RegisterAsset(ctx, &types.MsgRegisterAsset{Issuer: user, CollectionId: col, Id: id, Owner: to}); allowed {
						assets[key] = &model{owner: to}
					}
				case "transfer":
					allowed = live && a.owner == user && !a.frozen && (policy[col] == open || (policy[col] == approved && a.approved == to))
					if _, err = server.TransferAsset(ctx, &types.MsgTransferAsset{Owner: user, CollectionId: col, Id: id, Receiver: to}); allowed {
						a.owner, a.approved = to, ""
					}
				case "approve":
					allowed = live && isIssuer && policy[col] == approved
					if _, err = server.ApproveTransfer(ctx, &types.MsgApproveTransfer{Issuer: user, CollectionId: col, Id: id, Receiver: to}); allowed {
						a.approved = to
					}
				case "freeze":
					frozen := rapid.Bool().Draw(r, "frozen")
					allowed = live && isIssuer
					if _, err = server.SetFrozen(ctx, &types.MsgSetFrozen{Issuer: user, CollectionId: col, Id: id, Frozen: frozen}); allowed {
						a.frozen = frozen
					}
				case "retire":
					allowed = live && a.owner == user && !a.frozen
					if _, err = server.RetireAsset(ctx, &types.MsgRetireAsset{Owner: user, CollectionId: col, Id: id}); allowed {
						assets[key] = nil
					}
				}
				require.Equal(r, allowed, err == nil, "%v", err)
			},
			"": func(r *rapid.T) {
				state, err := c.app.AssetsKeeper.ExportGenesis(ctx)
				require.NoError(r, err)
				require.NoError(r, state.Validate())
				require.Len(r, state.Assets, len(assets))
				owned := map[string]int{}
				for _, a := range state.Assets {
					want := assets[a.CollectionId+"/"+a.Id]
					require.Equal(r, want == nil, a.Retired)
					if want != nil {
						require.Equal(r, *want, model{a.Owner, a.ApprovedReceiver, a.Frozen})
						owned[a.Owner]++
					}
				}
				for _, user := range users {
					res, err := query.AssetsByOwner(ctx, &types.QueryAssetsByOwnerRequest{Owner: user})
					require.NoError(r, err)
					require.Len(r, res.Assets, owned[user], "the index of owners")
				}
			},
		})
	})
}
