package wanger

import (
	"errors"
	"fmt"

	"github.com/cosmos/go-bip39"

	"github.com/cosmos/cosmos-sdk/crypto/hd"
	"github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/arazshirafkan/Wanger-blockchain/chain/app"
)

// Key signs for one account. It never leaves the process and is never printed.
type Key struct{ private *secp256k1.PrivKey }

// NewMnemonic returns 24 new words. Whoever has them has the accounts.
func NewMnemonic() (string, error) {
	entropy, err := bip39.NewEntropy(256)
	if err != nil {
		return "", err
	}
	return bip39.NewMnemonic(entropy)
}

// KeyFromMnemonic derives account number index: m/44'/118'/0'/0/index.
func KeyFromMnemonic(mnemonic string, index uint32) (Key, error) {
	if !bip39.IsMnemonicValid(mnemonic) {
		return Key{}, errors.New("the recovery phrase is not valid")
	}
	raw, err := hd.Secp256k1.Derive()(mnemonic, "", fmt.Sprintf("m/44'/%d'/0'/0/%d", app.CoinType, index))
	if err != nil {
		return Key{}, err
	}
	return Key{&secp256k1.PrivKey{Key: raw}}, nil
}

// Address returns wanger1...
func (k Key) Address() string { return sdk.AccAddress(k.private.PubKey().Address()).String() }

func (k Key) String() string   { return k.Address() }
func (k Key) GoString() string { return k.Address() }
