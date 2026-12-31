// Package keeper stores identifiers and revocations.
package keeper

import (
	"context"
	"encoding/hex"
	"errors"
	"strconv"

	"cosmossdk.io/collections"
	"cosmossdk.io/core/store"
	errorsmod "cosmossdk.io/errors"

	"github.com/cosmos/cosmos-sdk/codec"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/cosmos/cosmos-sdk/types/query"
	govtypes "github.com/cosmos/cosmos-sdk/x/gov/types"

	"github.com/arazshirafkan/Wanger-blockchain/chain/x/identity/types"
)

type Keeper struct {
	authority string
	Schema    collections.Schema
	Params    collections.Item[types.Params]
	Documents collections.Map[string, types.DidDocument]
	// Revocations maps issuer and commitment to the height.
	Revocations collections.Map[collections.Pair[string, []byte], int64]
}

func NewKeeper(cdc codec.BinaryCodec, service store.KVStoreService, authority string) Keeper {
	sb := collections.NewSchemaBuilder(service)
	k := Keeper{
		authority: authority,
		Params:    collections.NewItem(sb, collections.NewPrefix(0), "params", codec.CollValue[types.Params](cdc)),
		Documents: collections.NewMap(sb, collections.NewPrefix(1), "documents", collections.StringKey, codec.CollValue[types.DidDocument](cdc)),
		Revocations: collections.NewMap(sb, collections.NewPrefix(2), "revocations",
			collections.PairKeyCodec(collections.StringKey, collections.BytesKey), collections.Int64Value),
	}
	var err error
	if k.Schema, err = sb.Build(); err != nil {
		panic(err)
	}
	return k
}

func (k Keeper) InitGenesis(ctx context.Context, g *types.GenesisState) error {
	if err := k.Params.Set(ctx, g.Params); err != nil {
		return err
	}
	for _, d := range g.Documents {
		if err := k.Documents.Set(ctx, d.Id, d); err != nil {
			return err
		}
	}
	for _, r := range g.Revocations {
		if err := k.Revocations.Set(ctx, collections.Join(r.Issuer, r.Commitment), r.Height); err != nil {
			return err
		}
	}
	return nil
}

func (k Keeper) ExportGenesis(ctx context.Context) (*types.GenesisState, error) {
	params, err := k.Params.Get(ctx)
	if err != nil {
		return nil, err
	}
	g := &types.GenesisState{Params: params}
	if err := k.Documents.Walk(ctx, nil, func(_ string, d types.DidDocument) (bool, error) {
		g.Documents = append(g.Documents, d)
		return false, nil
	}); err != nil {
		return nil, err
	}
	return g, k.Revocations.Walk(ctx, nil, func(key collections.Pair[string, []byte], height int64) (bool, error) {
		g.Revocations = append(g.Revocations, types.Revocation{Issuer: key.K1(), Commitment: key.K2(), Height: height})
		return false, nil
	})
}

// active returns a DID that can still be changed.
func (k Keeper) active(ctx context.Context, id string) (types.DidDocument, error) {
	if err := types.ValidateID(id); err != nil {
		return types.DidDocument{}, err
	}
	d, err := k.Documents.Get(ctx, id)
	if errors.Is(err, collections.ErrNotFound) {
		return d, types.ErrNotFound.Wrap(id)
	}
	if err == nil && d.Deactivated {
		err = types.ErrDeactivated.Wrap(id)
	}
	return d, err
}

func (k Keeper) save(ctx sdk.Context, event string, d types.DidDocument) error {
	d.Version++
	d.UpdatedHeight = ctx.BlockHeight()
	if err := d.Validate(); err != nil {
		return err
	}
	ctx.EventManager().EmitEvent(sdk.NewEvent(event, sdk.NewAttribute("id", d.Id), sdk.NewAttribute("version", strconv.FormatUint(d.Version, 10))))
	return k.Documents.Set(ctx, d.Id, d)
}

type msgServer struct{ Keeper }

func NewMsgServer(k Keeper) types.MsgServer { return msgServer{k} }

func (s msgServer) checkMethods(ctx context.Context, methods []types.VerificationMethod) (types.Params, error) {
	params, err := s.Params.Get(ctx)
	if err != nil {
		return params, err
	}
	return params, types.ValidateMethods(methods, int(params.MaxMethods))
}

func (s msgServer) CreateDid(goCtx context.Context, msg *types.MsgCreateDid) (*types.MsgCreateDidResponse, error) {
	ctx := sdk.UnwrapSDKContext(goCtx)
	params, err := s.checkMethods(ctx, msg.Methods)
	if err != nil {
		return nil, err
	}
	if !params.RegistrationEnabled {
		return nil, types.ErrDisabled
	}
	controller, err := sdk.AccAddressFromBech32(msg.Controller)
	if err != nil {
		return nil, sdkerrors.ErrInvalidAddress.Wrap(err.Error())
	}
	if err := types.ValidateHash("salt", msg.Salt); err != nil {
		return nil, err
	}
	id := types.NewID(controller, msg.Salt)
	if exists, err := s.Documents.Has(ctx, id); err != nil {
		return nil, err
	} else if exists {
		return nil, types.ErrExists.Wrap(id)
	}
	return &types.MsgCreateDidResponse{Id: id}, s.save(ctx, "did_created", types.DidDocument{
		Id: id, Controller: msg.Controller, Recovery: msg.Recovery, Methods: msg.Methods,
	})
}

func (s msgServer) UpdateDid(goCtx context.Context, msg *types.MsgUpdateDid) (*types.MsgUpdateDidResponse, error) {
	ctx := sdk.UnwrapSDKContext(goCtx)
	d, err := s.active(ctx, msg.Id)
	if err != nil {
		return nil, err
	}
	if msg.Signer != d.Controller && (d.Recovery == "" || msg.Signer != d.Recovery) {
		return nil, types.ErrNotAllowed
	}
	if msg.Version != d.Version {
		return nil, types.ErrVersion.Wrapf("version %d, not %d", d.Version, msg.Version)
	}
	if _, err := s.checkMethods(ctx, msg.Methods); err != nil {
		return nil, err
	}
	d.Controller, d.Recovery, d.Methods = msg.Controller, msg.Recovery, msg.Methods
	return &types.MsgUpdateDidResponse{Version: d.Version + 1}, s.save(ctx, "did_updated", d)
}

func (s msgServer) DeactivateDid(goCtx context.Context, msg *types.MsgDeactivateDid) (*types.MsgDeactivateDidResponse, error) {
	ctx := sdk.UnwrapSDKContext(goCtx)
	d, err := s.active(ctx, msg.Id)
	if err != nil {
		return nil, err
	}
	if msg.Signer != d.Controller {
		return nil, types.ErrNotAllowed
	}
	d.Deactivated, d.Methods = true, nil
	return &types.MsgDeactivateDidResponse{}, s.save(ctx, "did_deactivated", d)
}

func (s msgServer) RevokeCredential(goCtx context.Context, msg *types.MsgRevokeCredential) (*types.MsgRevokeCredentialResponse, error) {
	ctx := sdk.UnwrapSDKContext(goCtx)
	d, err := s.active(ctx, msg.Issuer)
	if err != nil {
		return nil, err
	}
	if msg.Signer != d.Controller {
		return nil, types.ErrNotAllowed
	}
	if err := types.ValidateHash("commitment", msg.Commitment); err != nil {
		return nil, err
	}
	key := collections.Join(d.Id, msg.Commitment)
	if exists, err := s.Revocations.Has(ctx, key); err != nil {
		return nil, err
	} else if exists {
		return nil, types.ErrExists.Wrap("the credential is already revoked")
	}
	ctx.EventManager().EmitEvent(sdk.NewEvent("credential_revoked",
		sdk.NewAttribute("issuer", d.Id), sdk.NewAttribute("commitment", hex.EncodeToString(msg.Commitment))))
	return &types.MsgRevokeCredentialResponse{}, s.Revocations.Set(ctx, key, ctx.BlockHeight())
}

func (s msgServer) UpdateParams(ctx context.Context, msg *types.MsgUpdateParams) (*types.MsgUpdateParamsResponse, error) {
	if msg.Authority != s.authority {
		return nil, errorsmod.Wrapf(govtypes.ErrInvalidSigner, "expected %s, got %s", s.authority, msg.Authority)
	}
	if err := msg.Params.Validate(); err != nil {
		return nil, sdkerrors.ErrInvalidRequest.Wrap(err.Error())
	}
	return &types.MsgUpdateParamsResponse{}, s.Params.Set(ctx, msg.Params)
}

type queryServer struct{ k Keeper }

func NewQueryServer(k Keeper) types.QueryServer { return queryServer{k} }

func (s queryServer) Params(ctx context.Context, _ *types.QueryParamsRequest) (*types.QueryParamsResponse, error) {
	params, err := s.k.Params.Get(ctx)
	return &types.QueryParamsResponse{Params: params}, err
}

func (s queryServer) Did(ctx context.Context, req *types.QueryDidRequest) (*types.QueryDidResponse, error) {
	if err := types.ValidateID(req.Id); err != nil {
		return nil, err
	}
	d, err := s.k.Documents.Get(ctx, req.Id)
	if errors.Is(err, collections.ErrNotFound) {
		return nil, sdkerrors.ErrKeyNotFound.Wrap(req.Id)
	}
	return &types.QueryDidResponse{Document: d}, err
}

func (s queryServer) Dids(ctx context.Context, req *types.QueryDidsRequest) (*types.QueryDidsResponse, error) {
	docs, page, err := query.CollectionPaginate(ctx, s.k.Documents, req.Pagination,
		func(_ string, d types.DidDocument) (types.DidDocument, error) { return d, nil })
	return &types.QueryDidsResponse{Documents: docs, Pagination: page}, err
}

func (s queryServer) Revocation(ctx context.Context, req *types.QueryRevocationRequest) (*types.QueryRevocationResponse, error) {
	if err := types.ValidateID(req.Issuer); err != nil {
		return nil, err
	}
	commitment, err := hex.DecodeString(req.Commitment)
	if err != nil {
		return nil, types.ErrInvalid.Wrap("the commitment is not hexadecimal")
	}
	if err := types.ValidateHash("commitment", commitment); err != nil {
		return nil, err
	}
	// An unknown issuer is an error: "not revoked" would sound like a valid credential.
	if exists, err := s.k.Documents.Has(ctx, req.Issuer); err != nil {
		return nil, err
	} else if !exists {
		return nil, sdkerrors.ErrKeyNotFound.Wrap(req.Issuer)
	}
	height, err := s.k.Revocations.Get(ctx, collections.Join(req.Issuer, commitment))
	if errors.Is(err, collections.ErrNotFound) {
		return &types.QueryRevocationResponse{}, nil
	}
	return &types.QueryRevocationResponse{Revoked: err == nil, Height: height}, err
}
