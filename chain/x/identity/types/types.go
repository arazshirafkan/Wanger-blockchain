// Package types holds decentralised identifiers and revocations.
package types

import (
	"bytes"
	"crypto/ecdh"
	"crypto/elliptic"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"

	"filippo.io/edwards25519"
	"github.com/decred/dcrd/dcrec/secp256k1/v4"

	errorsmod "cosmossdk.io/errors"

	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/address"
	"github.com/cosmos/cosmos-sdk/types/msgservice"
)

const (
	ModuleName = "identity"
	StoreKey   = ModuleName

	// Prefix starts every identifier: did:wanger:<40 hexadecimal digits>.
	Prefix = "did:wanger:"
	// HashLength is the length of salts and commitments.
	HashLength = sha256.Size

	highestMaxMethods = 32
)

var (
	ErrDisabled    = errorsmod.Register(ModuleName, 2, "the registration of new DIDs is off")
	ErrNotFound    = errorsmod.Register(ModuleName, 3, "DID not found")
	ErrExists      = errorsmod.Register(ModuleName, 4, "it exists already")
	ErrDeactivated = errorsmod.Register(ModuleName, 5, "the DID is deactivated")
	ErrNotAllowed  = errorsmod.Register(ModuleName, 6, "the signer may not change this DID")
	ErrVersion     = errorsmod.Register(ModuleName, 7, "the DID was changed in the meantime")
	ErrInvalid     = errorsmod.Register(ModuleName, 8, "invalid content")

	idPattern     = regexp.MustCompile(`^did:wanger:[0-9a-f]{40}$`)
	methodPattern = regexp.MustCompile(`^key-[1-9][0-9]{0,3}$`)
)

func RegisterInterfaces(r codectypes.InterfaceRegistry) {
	r.RegisterImplementations((*sdk.Msg)(nil),
		&MsgCreateDid{}, &MsgUpdateDid{}, &MsgDeactivateDid{}, &MsgRevokeCredential{}, &MsgUpdateParams{})
	msgservice.RegisterMsgServiceDesc(r, &_Msg_serviceDesc)
}

func DefaultGenesis() *GenesisState {
	return &GenesisState{Params: Params{RegistrationEnabled: true, MaxMethods: 10}}
}

func (p Params) Validate() error {
	if p.MaxMethods == 0 || p.MaxMethods > highestMaxMethods {
		return fmt.Errorf("max_methods must be 1 to %d", highestMaxMethods)
	}
	return nil
}

// NewID derives the identifier. The creator is part of the hash, so nobody can take an identifier that somebody else
// is about to create.
func NewID(controller sdk.AccAddress, salt []byte) string {
	h := sha256.New()
	h.Write([]byte("wanger/did/v1"))
	h.Write(address.MustLengthPrefix(controller))
	h.Write(salt)
	return Prefix + hex.EncodeToString(h.Sum(nil)[:20])
}

func ValidateID(id string) error {
	if !idPattern.MatchString(id) {
		return ErrInvalid.Wrap("a DID is did:wanger: and 40 hexadecimal digits in lower case")
	}
	return nil
}

func ValidateHash(name string, value []byte) error {
	if len(value) != HashLength {
		return ErrInvalid.Wrapf("%s must have %d bytes", name, HashLength)
	}
	if bytes.Equal(value, make([]byte, HashLength)) {
		return ErrInvalid.Wrapf("%s must not be zero", name)
	}
	return nil
}

// Validate checks that the key can be used. It does not prove that anybody holds the private key: whoever checks a
// signature learns that from the signature.
func (m VerificationMethod) Validate() error {
	if !methodPattern.MatchString(m.Id) {
		return ErrInvalid.Wrap(`the id of a key is "key-" and a number`)
	}
	if !m.Authentication && !m.Assertion {
		return ErrInvalid.Wrapf("%s has no purpose", m.Id)
	}
	var err error
	switch m.Type {
	case KeyType_KEY_TYPE_ED25519:
		var p *edwards25519.Point
		if p, err = new(edwards25519.Point).SetBytes(m.PublicKey); err == nil {
			if new(edwards25519.Point).MultByCofactor(p).Equal(edwards25519.NewIdentityPoint()) == 1 {
				err = errors.New("low order point")
			}
		}
	case KeyType_KEY_TYPE_P256:
		if len(m.PublicKey) != 33 {
			err = errors.New("a compressed point has 33 bytes")
		} else if x, y := elliptic.UnmarshalCompressed(elliptic.P256(), m.PublicKey); x == nil {
			err = errors.New("not a point of the curve")
		} else {
			raw := append([]byte{4}, append(x.FillBytes(make([]byte, 32)), y.FillBytes(make([]byte, 32))...)...)
			_, err = ecdh.P256().NewPublicKey(raw)
		}
	case KeyType_KEY_TYPE_SECP256K1:
		if len(m.PublicKey) != 33 {
			err = errors.New("a compressed point has 33 bytes")
		} else {
			_, err = secp256k1.ParsePubKey(m.PublicKey)
		}
	default:
		err = errors.New("unknown key type")
	}
	if err != nil {
		return ErrInvalid.Wrapf("%s: %s", m.Id, err)
	}
	return nil
}

func ValidateMethods(methods []VerificationMethod, limit int) error {
	if len(methods) == 0 || len(methods) > limit {
		return ErrInvalid.Wrapf("a DID has 1 to %d keys", limit)
	}
	ids, keys := map[string]bool{}, map[string]bool{}
	for _, m := range methods {
		if err := m.Validate(); err != nil {
			return err
		}
		if ids[m.Id] || keys[string(m.PublicKey)] {
			return ErrInvalid.Wrapf("%s: the id or the key appears twice", m.Id)
		}
		ids[m.Id], keys[string(m.PublicKey)] = true, true
	}
	return nil
}

func (d DidDocument) Validate() error {
	if err := ValidateID(d.Id); err != nil {
		return err
	}
	if _, err := sdk.AccAddressFromBech32(d.Controller); err != nil {
		return ErrInvalid.Wrapf("controller: %s", err)
	}
	if d.Recovery != "" {
		if _, err := sdk.AccAddressFromBech32(d.Recovery); err != nil {
			return ErrInvalid.Wrapf("recovery: %s", err)
		}
	}
	if d.Version == 0 {
		return ErrInvalid.Wrap("versions start at 1")
	}
	if d.Deactivated {
		if len(d.Methods) != 0 {
			return ErrInvalid.Wrap("a deactivated DID has no keys")
		}
		return nil
	}
	return ValidateMethods(d.Methods, highestMaxMethods)
}

func (g *GenesisState) Validate() error {
	if err := g.Params.Validate(); err != nil {
		return err
	}
	known := map[string]bool{}
	for _, d := range g.Documents {
		if err := d.Validate(); err != nil {
			return fmt.Errorf("%s: %w", d.Id, err)
		}
		if known[d.Id] {
			return fmt.Errorf("%s appears twice", d.Id)
		}
		known[d.Id] = true
	}
	seen := map[string]bool{}
	for _, r := range g.Revocations {
		key := r.Issuer + string(r.Commitment)
		if err := ValidateHash("commitment", r.Commitment); err != nil {
			return err
		}
		if !known[r.Issuer] || seen[key] {
			return fmt.Errorf("revocation %x: unknown issuer %s or a duplicate", r.Commitment, r.Issuer)
		}
		seen[key] = true
	}
	return nil
}
