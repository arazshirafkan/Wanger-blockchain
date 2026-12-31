// Package types holds collections of unique assets.
package types

import (
	"fmt"
	"net/url"
	"regexp"

	errorsmod "cosmossdk.io/errors"

	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/msgservice"
)

const (
	ModuleName = "assets"
	StoreKey   = ModuleName

	highestMaxURI = 1024
)

var (
	ErrDisabled     = errorsmod.Register(ModuleName, 2, "switched off by governance")
	ErrNotFound     = errorsmod.Register(ModuleName, 3, "not found")
	ErrExists       = errorsmod.Register(ModuleName, 4, "it exists already")
	ErrNotAllowed   = errorsmod.Register(ModuleName, 5, "the signer may not do this")
	ErrTransfer     = errorsmod.Register(ModuleName, 6, "the asset cannot be transferred")
	ErrFrozen       = errorsmod.Register(ModuleName, 7, "the asset is frozen")
	ErrFull         = errorsmod.Register(ModuleName, 8, "the collection takes no more assets")
	ErrInvalid      = errorsmod.Register(ModuleName, 9, "invalid content")
	ErrRetired      = errorsmod.Register(ModuleName, 10, "the asset is retired")
	collectionRegex = regexp.MustCompile(`^[a-z][a-z0-9-]{2,31}$`)
	assetRegex      = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
)

func RegisterInterfaces(r codectypes.InterfaceRegistry) {
	r.RegisterImplementations((*sdk.Msg)(nil), &MsgCreateCollection{}, &MsgUpdateCollection{}, &MsgRegisterAsset{},
		&MsgApproveTransfer{}, &MsgTransferAsset{}, &MsgSetFrozen{}, &MsgRetireAsset{}, &MsgUpdateParams{})
	msgservice.RegisterMsgServiceDesc(r, &_Msg_serviceDesc)
}

func DefaultGenesis() *GenesisState {
	return &GenesisState{Params: Params{RegistrationEnabled: true, MaxUriLength: 256, FreezingAllowed: true}}
}

func (p Params) Validate() error {
	if p.MaxUriLength == 0 || p.MaxUriLength > highestMaxURI {
		return fmt.Errorf("max_uri_length must be 1 to %d", highestMaxURI)
	}
	return nil
}

func ValidateCollectionID(id string) error {
	if !collectionRegex.MatchString(id) {
		return ErrInvalid.Wrap("a collection id has 3 to 32 of a-z, 0-9 and -, and starts with a letter")
	}
	return nil
}

func ValidateAssetID(id string) error {
	if !assetRegex.MatchString(id) {
		return ErrInvalid.Wrap("an asset id has 1 to 64 of a-z, 0-9 and -")
	}
	return nil
}

func (m Metadata) Validate(maxURI int) error {
	if m.Uri == "" && len(m.Sha256) == 0 {
		return nil
	}
	if len(m.Sha256) != 32 {
		return ErrInvalid.Wrap("metadata needs the SHA-256 hash of the document")
	}
	if len(m.Uri) > maxURI {
		return ErrInvalid.Wrapf("the uri is longer than %d", maxURI)
	}
	if m.Uri != "" {
		u, err := url.Parse(m.Uri)
		if err != nil || (u.Scheme != "https" && u.Scheme != "ipfs") || u.Host == "" || u.User != nil {
			return ErrInvalid.Wrap("the uri must be https:// or ipfs://")
		}
	}
	return nil
}

func (c Collection) Validate() error {
	if err := ValidateCollectionID(c.Id); err != nil {
		return err
	}
	if _, err := sdk.AccAddressFromBech32(c.Issuer); err != nil {
		return ErrInvalid.Wrapf("issuer: %s", err)
	}
	if _, known := TransferPolicy_name[int32(c.Policy)]; !known || c.Policy == TransferPolicy_TRANSFER_POLICY_UNSPECIFIED {
		return ErrInvalid.Wrap("the transfer policy is missing")
	}
	if c.MaxAssets != 0 && c.Registered > c.MaxAssets {
		return ErrInvalid.Wrap("more assets than allowed")
	}
	return c.Metadata.Validate(highestMaxURI)
}

func (a Asset) Validate() error {
	if err := ValidateAssetID(a.Id); err != nil {
		return err
	}
	if a.Retired {
		if a.Owner != "" || a.Frozen || a.ApprovedReceiver != "" || a.Metadata.Uri != "" || len(a.Metadata.Sha256) != 0 {
			return ErrInvalid.Wrap("a retired asset is only an id")
		}
		return nil
	}
	if _, err := sdk.AccAddressFromBech32(a.Owner); err != nil {
		return ErrInvalid.Wrapf("owner: %s", err)
	}
	if a.ApprovedReceiver != "" {
		if _, err := sdk.AccAddressFromBech32(a.ApprovedReceiver); err != nil {
			return ErrInvalid.Wrapf("approved receiver: %s", err)
		}
	}
	return a.Metadata.Validate(highestMaxURI)
}

func (g *GenesisState) Validate() error {
	if err := g.Params.Validate(); err != nil {
		return err
	}
	collections, count := map[string]Collection{}, map[string]uint64{}
	for _, c := range g.Collections {
		if err := c.Validate(); err != nil {
			return fmt.Errorf("collection %s: %w", c.Id, err)
		}
		if _, exists := collections[c.Id]; exists {
			return fmt.Errorf("collection %s appears twice", c.Id)
		}
		collections[c.Id] = c
	}
	seen := map[string]bool{}
	for _, a := range g.Assets {
		name := a.CollectionId + "/" + a.Id
		c, exists := collections[a.CollectionId]
		if !exists || seen[name] {
			return fmt.Errorf("asset %s: unknown collection or a duplicate", name)
		}
		if err := a.Validate(); err != nil {
			return fmt.Errorf("asset %s: %w", name, err)
		}
		if a.Frozen && !c.Freezable {
			return fmt.Errorf("asset %s is frozen, but its collection does not allow that", name)
		}
		seen[name] = true
		count[a.CollectionId]++
	}
	for id, c := range collections {
		if count[id] != c.Registered {
			return fmt.Errorf("collection %s counts %d assets, but has %d", id, c.Registered, count[id])
		}
	}
	return nil
}
