// Package keeper stores collections and assets.
package keeper

import (
	"context"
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

	"github.com/arazshirafkan/Wanger-blockchain/chain/x/assets/types"
)

type (
	assetKey = collections.Pair[string, string]
	ownerKey = collections.Pair[[]byte, assetKey]
)

type Keeper struct {
	authority   string
	blocked     map[string]bool
	Schema      collections.Schema
	Params      collections.Item[types.Params]
	Collections collections.Map[string, types.Collection]
	Assets      collections.Map[assetKey, types.Asset]
	// ByOwner is an index: owner, collection, asset.
	ByOwner collections.KeySet[ownerKey]
}

// NewKeeper creates the keeper. blocked lists module accounts, which could never give an asset back.
func NewKeeper(cdc codec.BinaryCodec, service store.KVStoreService, authority string, blocked map[string]bool) Keeper {
	sb := collections.NewSchemaBuilder(service)
	pair := collections.PairKeyCodec(collections.StringKey, collections.StringKey)
	k := Keeper{
		authority: authority, blocked: blocked,
		Params:      collections.NewItem(sb, collections.NewPrefix(0), "params", codec.CollValue[types.Params](cdc)),
		Collections: collections.NewMap(sb, collections.NewPrefix(1), "collections", collections.StringKey, codec.CollValue[types.Collection](cdc)),
		Assets:      collections.NewMap(sb, collections.NewPrefix(2), "assets", pair, codec.CollValue[types.Asset](cdc)),
		ByOwner:     collections.NewKeySet(sb, collections.NewPrefix(3), "by_owner", collections.PairKeyCodec(collections.BytesKey, pair)),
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
	for _, c := range g.Collections {
		if err := k.Collections.Set(ctx, c.Id, c); err != nil {
			return err
		}
	}
	for _, a := range g.Assets {
		if err := k.save(ctx, "", a); err != nil {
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
	if err := k.Collections.Walk(ctx, nil, func(_ string, c types.Collection) (bool, error) {
		g.Collections = append(g.Collections, c)
		return false, nil
	}); err != nil {
		return nil, err
	}
	return g, k.Assets.Walk(ctx, nil, func(_ assetKey, a types.Asset) (bool, error) {
		g.Assets = append(g.Assets, a)
		return false, nil
	})
}

// save stores an asset and moves it in the index of owners.
func (k Keeper) save(ctx context.Context, previousOwner string, a types.Asset) error {
	key := collections.Join(a.CollectionId, a.Id)
	if previousOwner != a.Owner {
		if previousOwner != "" {
			if err := k.ByOwner.Remove(ctx, collections.Join([]byte(sdk.MustAccAddressFromBech32(previousOwner)), key)); err != nil {
				return err
			}
		}
		if a.Owner != "" {
			if err := k.ByOwner.Set(ctx, collections.Join([]byte(sdk.MustAccAddressFromBech32(a.Owner)), key)); err != nil {
				return err
			}
		}
	}
	return k.Assets.Set(ctx, key, a)
}

func (k Keeper) collection(ctx context.Context, id string) (types.Collection, error) {
	if err := types.ValidateCollectionID(id); err != nil {
		return types.Collection{}, err
	}
	c, err := k.Collections.Get(ctx, id)
	if errors.Is(err, collections.ErrNotFound) {
		err = types.ErrNotFound.Wrapf("collection %s", id)
	}
	return c, err
}

// live returns an asset that is not retired, and its collection.
func (k Keeper) live(ctx context.Context, collectionID, id string) (types.Collection, types.Asset, error) {
	c, err := k.collection(ctx, collectionID)
	if err != nil {
		return c, types.Asset{}, err
	}
	a, err := k.Assets.Get(ctx, collections.Join(collectionID, id))
	if errors.Is(err, collections.ErrNotFound) {
		return c, a, types.ErrNotFound.Wrapf("asset %s/%s", collectionID, id)
	}
	if err == nil && a.Retired {
		err = types.ErrRetired
	}
	return c, a, err
}

func (k Keeper) receiver(address string) error {
	acc, err := sdk.AccAddressFromBech32(address)
	if err != nil {
		return sdkerrors.ErrInvalidAddress.Wrap(err.Error())
	}
	if k.blocked[acc.String()] {
		return sdkerrors.ErrUnauthorized.Wrapf("%s cannot own assets", address)
	}
	return nil
}

func emit(ctx context.Context, event, collection, asset string, more ...sdk.Attribute) {
	attributes := []sdk.Attribute{sdk.NewAttribute("collection", collection)}
	if asset != "" {
		attributes = append(attributes, sdk.NewAttribute("asset", asset))
	}
	sdk.UnwrapSDKContext(ctx).EventManager().EmitEvent(sdk.NewEvent(event, append(attributes, more...)...))
}

type msgServer struct{ Keeper }

func NewMsgServer(k Keeper) types.MsgServer { return msgServer{k} }

func (s msgServer) CreateCollection(ctx context.Context, msg *types.MsgCreateCollection) (*types.MsgCreateCollectionResponse, error) {
	params, err := s.Params.Get(ctx)
	if err != nil {
		return nil, err
	}
	if !params.RegistrationEnabled || (msg.Freezable && !params.FreezingAllowed) {
		return nil, types.ErrDisabled
	}
	c := types.Collection{
		Id: msg.Id, Issuer: msg.Issuer, Policy: msg.Policy, Freezable: msg.Freezable, Metadata: msg.Metadata, MaxAssets: msg.MaxAssets,
	}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	if err := msg.Metadata.Validate(int(params.MaxUriLength)); err != nil {
		return nil, err
	}
	if exists, err := s.Collections.Has(ctx, c.Id); err != nil {
		return nil, err
	} else if exists {
		return nil, types.ErrExists.Wrap(c.Id)
	}
	emit(ctx, "collection_created", c.Id, "", sdk.NewAttribute("issuer", c.Issuer))
	return &types.MsgCreateCollectionResponse{}, s.Collections.Set(ctx, c.Id, c)
}

func (s msgServer) UpdateCollection(ctx context.Context, msg *types.MsgUpdateCollection) (*types.MsgUpdateCollectionResponse, error) {
	c, err := s.collection(ctx, msg.Id)
	if err != nil {
		return nil, err
	}
	if msg.Issuer != c.Issuer {
		return nil, types.ErrNotAllowed
	}
	if msg.NewIssuer != "" {
		if err := s.receiver(msg.NewIssuer); err != nil {
			return nil, err
		}
		c.Issuer = msg.NewIssuer
	}
	c.Closed = c.Closed || msg.Close
	emit(ctx, "collection_updated", c.Id, "", sdk.NewAttribute("issuer", c.Issuer), sdk.NewAttribute("closed", strconv.FormatBool(c.Closed)))
	return &types.MsgUpdateCollectionResponse{}, s.Collections.Set(ctx, c.Id, c)
}

func (s msgServer) RegisterAsset(ctx context.Context, msg *types.MsgRegisterAsset) (*types.MsgRegisterAssetResponse, error) {
	params, err := s.Params.Get(ctx)
	if err != nil {
		return nil, err
	}
	if !params.RegistrationEnabled {
		return nil, types.ErrDisabled
	}
	c, err := s.collection(ctx, msg.CollectionId)
	if err != nil {
		return nil, err
	}
	if msg.Issuer != c.Issuer {
		return nil, types.ErrNotAllowed
	}
	if c.Closed || (c.MaxAssets != 0 && c.Registered >= c.MaxAssets) {
		return nil, types.ErrFull
	}
	if err := s.receiver(msg.Owner); err != nil {
		return nil, err
	}
	a := types.Asset{CollectionId: c.Id, Id: msg.Id, Owner: msg.Owner, Metadata: msg.Metadata}
	if err := a.Validate(); err != nil {
		return nil, err
	}
	if err := msg.Metadata.Validate(int(params.MaxUriLength)); err != nil {
		return nil, err
	}
	if exists, err := s.Assets.Has(ctx, collections.Join(c.Id, a.Id)); err != nil {
		return nil, err
	} else if exists {
		return nil, types.ErrExists.Wrapf("%s/%s", c.Id, a.Id)
	}
	c.Registered++
	if err := s.Collections.Set(ctx, c.Id, c); err != nil {
		return nil, err
	}
	emit(ctx, "asset_registered", c.Id, a.Id, sdk.NewAttribute("receiver", a.Owner))
	return &types.MsgRegisterAssetResponse{}, s.save(ctx, "", a)
}

func (s msgServer) ApproveTransfer(ctx context.Context, msg *types.MsgApproveTransfer) (*types.MsgApproveTransferResponse, error) {
	c, a, err := s.live(ctx, msg.CollectionId, msg.Id)
	if err != nil {
		return nil, err
	}
	if msg.Issuer != c.Issuer {
		return nil, types.ErrNotAllowed
	}
	if c.Policy != types.TransferPolicy_TRANSFER_POLICY_APPROVED {
		return nil, types.ErrTransfer.Wrap("transfers of this collection need no approval or are not possible")
	}
	if msg.Receiver != "" {
		if err := s.receiver(msg.Receiver); err != nil {
			return nil, err
		}
	}
	a.ApprovedReceiver = msg.Receiver
	emit(ctx, "asset_transfer_approved", c.Id, a.Id, sdk.NewAttribute("receiver", msg.Receiver))
	return &types.MsgApproveTransferResponse{}, s.save(ctx, a.Owner, a)
}

func (s msgServer) TransferAsset(ctx context.Context, msg *types.MsgTransferAsset) (*types.MsgTransferAssetResponse, error) {
	c, a, err := s.live(ctx, msg.CollectionId, msg.Id)
	if err != nil {
		return nil, err
	}
	if msg.Owner != a.Owner {
		return nil, types.ErrNotAllowed
	}
	if a.Frozen {
		return nil, types.ErrFrozen
	}
	if err := s.receiver(msg.Receiver); err != nil {
		return nil, err
	}
	switch c.Policy {
	case types.TransferPolicy_TRANSFER_POLICY_OPEN:
	case types.TransferPolicy_TRANSFER_POLICY_APPROVED:
		if a.ApprovedReceiver == "" || a.ApprovedReceiver != msg.Receiver {
			return nil, types.ErrTransfer.Wrap("the issuer has not approved this receiver")
		}
	default:
		return nil, types.ErrTransfer
	}
	a.Owner, a.ApprovedReceiver = msg.Receiver, ""
	emit(ctx, "asset_transferred", c.Id, a.Id, sdk.NewAttribute("sender", msg.Owner), sdk.NewAttribute("receiver", a.Owner))
	return &types.MsgTransferAssetResponse{}, s.save(ctx, msg.Owner, a)
}

func (s msgServer) SetFrozen(ctx context.Context, msg *types.MsgSetFrozen) (*types.MsgSetFrozenResponse, error) {
	c, a, err := s.live(ctx, msg.CollectionId, msg.Id)
	if err != nil {
		return nil, err
	}
	if msg.Issuer != c.Issuer || !c.Freezable {
		return nil, types.ErrNotAllowed
	}
	a.Frozen = msg.Frozen
	emit(ctx, "asset_frozen", c.Id, a.Id, sdk.NewAttribute("frozen", strconv.FormatBool(a.Frozen)))
	return &types.MsgSetFrozenResponse{}, s.save(ctx, a.Owner, a)
}

func (s msgServer) RetireAsset(ctx context.Context, msg *types.MsgRetireAsset) (*types.MsgRetireAssetResponse, error) {
	c, a, err := s.live(ctx, msg.CollectionId, msg.Id)
	if err != nil {
		return nil, err
	}
	if msg.Owner != a.Owner {
		return nil, types.ErrNotAllowed
	}
	if a.Frozen {
		return nil, types.ErrFrozen
	}
	emit(ctx, "asset_retired", c.Id, a.Id, sdk.NewAttribute("sender", msg.Owner))
	return &types.MsgRetireAssetResponse{}, s.save(ctx, a.Owner, types.Asset{CollectionId: c.Id, Id: a.Id, Retired: true})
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

func (s queryServer) Collections(ctx context.Context, req *types.QueryCollectionsRequest) (*types.QueryCollectionsResponse, error) {
	list, page, err := query.CollectionPaginate(ctx, s.k.Collections, req.Pagination,
		func(_ string, c types.Collection) (types.Collection, error) { return c, nil })
	return &types.QueryCollectionsResponse{Collections: list, Pagination: page}, err
}

func (s queryServer) Collection(ctx context.Context, req *types.QueryCollectionRequest) (*types.QueryCollectionResponse, error) {
	c, err := s.k.Collections.Get(ctx, req.Id)
	if errors.Is(err, collections.ErrNotFound) {
		return nil, sdkerrors.ErrKeyNotFound.Wrapf("collection %q", req.Id)
	}
	return &types.QueryCollectionResponse{Collection: c}, err
}

func (s queryServer) Assets(ctx context.Context, req *types.QueryAssetsRequest) (*types.QueryAssetsResponse, error) {
	list, page, err := query.CollectionPaginate(ctx, s.k.Assets, req.Pagination,
		func(_ assetKey, a types.Asset) (types.Asset, error) { return a, nil },
		query.WithCollectionPaginationPairPrefix[string, string](req.CollectionId))
	return &types.QueryAssetsResponse{Assets: list, Pagination: page}, err
}

func (s queryServer) Asset(ctx context.Context, req *types.QueryAssetRequest) (*types.QueryAssetResponse, error) {
	a, err := s.k.Assets.Get(ctx, collections.Join(req.CollectionId, req.Id))
	if errors.Is(err, collections.ErrNotFound) {
		return nil, sdkerrors.ErrKeyNotFound.Wrapf("asset %q/%q", req.CollectionId, req.Id)
	}
	return &types.QueryAssetResponse{Asset: a}, err
}

func (s queryServer) AssetsByOwner(ctx context.Context, req *types.QueryAssetsByOwnerRequest) (*types.QueryAssetsByOwnerResponse, error) {
	owner, err := sdk.AccAddressFromBech32(req.Owner)
	if err != nil {
		return nil, sdkerrors.ErrInvalidAddress.Wrap(err.Error())
	}
	list, page, err := query.CollectionPaginate(ctx, s.k.ByOwner, req.Pagination,
		func(key ownerKey, _ collections.NoValue) (types.Asset, error) { return s.k.Assets.Get(ctx, key.K2()) },
		query.WithCollectionPaginationPairPrefix[[]byte, assetKey](owner))
	return &types.QueryAssetsByOwnerResponse{Assets: list, Pagination: page}, err
}
