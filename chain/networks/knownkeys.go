package networks

import (
	"bytes"
	"fmt"
	"sync"

	"github.com/cosmos/cosmos-sdk/crypto/hd"
	"github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/arazshirafkan/Wanger-blockchain/chain/app"
)

// knownPhrases are recovery phrases that everybody knows: the test vectors of BIP-39, which the tests of our SDKs use too, and the
// ones that common development tools print. Whatever belongs to them belongs to the fastest thief.
var knownPhrases = []string{
	"abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about",
	"legal winner thank year wave sausage worth useful legal winner thank yellow",
	"letter advice cage absurd amount doctor acoustic avoid letter advice cage above",
	"zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo wrong",
	"abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon art",
	"test test test test test test test test test test test junk",
}

// knownSecrets are the names from which the tests of this repository make keys.
var knownSecrets = []string{"load test account %d", "reliability %d", "sink"}

// knownAddresses gives the operator and account addresses of these keys: 20 accounts of each phrase, for the coin types that wallets
// of this chain and its neighbours use.
var knownAddresses = sync.OnceValues(func() (map[string]string, error) {
	found := map[string]string{}
	add := func(raw []byte, name string) {
		address := (&secp256k1.PrivKey{Key: raw}).PubKey().Address()
		found[sdk.AccAddress(address).String()] = name
		found[sdk.ValAddress(address).String()] = name
	}
	for i, phrase := range knownPhrases {
		for _, coin := range []uint32{app.CoinType, 1, 60, 118} {
			for index := range uint32(20) {
				raw, err := hd.Secp256k1.Derive()(phrase, "", hd.CreateHDPath(coin, 0, index).String())
				if err != nil {
					return nil, fmt.Errorf("known phrase %d: %w", i, err)
				}
				add(raw, fmt.Sprintf("a published test phrase (%.20s…)", phrase))
			}
		}
	}
	for _, secret := range knownSecrets {
		for i := range 100 {
			text := []byte(secret)
			if bytes.Contains(text, []byte("%d")) {
				text = fmt.Appendf(nil, secret, i)
			}
			add(secp256k1.GenPrivKeyFromSecret(text).Bytes(), "a key from the tests of this repository")
		}
	}
	return found, nil
})

// checkKnownKeys refuses a genesis file in which any address, wherever it stands, belongs to a key that is public.
func checkKnownKeys(state []byte) error {
	known, err := knownAddresses()
	if err != nil {
		return err
	}
	for _, word := range bytes.FieldsFunc(state, func(r rune) bool { return (r < 'a' || r > 'z') && (r < '0' || r > '9') }) {
		if owner, ok := known[string(word)]; ok {
			return fmt.Errorf("the genesis gives something to %s, whose key is public: %s", word, owner)
		}
	}
	return nil
}
