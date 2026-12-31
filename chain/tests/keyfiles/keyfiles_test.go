// Package keyfiles checks how exported key files behave when they are old,
// damaged or hostile. The SDK reads them with crypto.DecodeArmor, whose parser
// this repository replaces: docs/security/OPENPGP_REMEDIATION.md.
package keyfiles

import (
	"crypto/sha256"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"github.com/cosmos/cosmos-sdk/codec/legacy"
	"github.com/cosmos/cosmos-sdk/crypto"
	"github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
)

const (
	keyBlock   = "TENDERMINT PRIVATE KEY"
	passphrase = "correct horse battery"
)

// These two texts were written by golang.org/x/crypto/openpgp/armor v0.1.0-deprecated.
const originalPubKey = `-----BEGIN TENDERMINT PUBLIC KEY-----
version: 0.0.1
type: secp256k1

61rphyEDcIAHHkJM43uvnUvehaDMltOhtUp0ZXGCGsza435z9Io=
=LlvV
-----END TENDERMINT PUBLIC KEY-----`

const originalInfo = `-----BEGIN TENDERMINT KEY INFO-----
version: 0.0.0
type: Info

bjQLnP+zepicpUTmu3gKLHiQHT+zNzh2hRGjBhevoB1L9RIvNEVUxTveLruM0rfj
0WAK1jHDhaXXzOI8d4VFmtvBtMkA/+SNV1tdpcY4BAEl9l2w/j4kSUt26phkV9mG
CE/tCLl4r019GWp0RqhrWACeY2thHbFiEbZamq3/KcXlLZxQjFAjRzRNjAetkcvW
Bor8df9ikvBioJyjgQ==
=O6cS
-----END TENDERMINT KEY INFO-----`

func testKey() *secp256k1.PrivKey { return secp256k1.GenPrivKeyFromSecret([]byte("wanger test")) }

func TestReadsFilesOfTheOriginalPackage(t *testing.T) {
	data, algo, err := crypto.UnarmorPubKeyBytes(originalPubKey)
	require.NoError(t, err)
	require.Equal(t, "secp256k1", algo)
	require.Equal(t, legacy.Cdc.MustMarshal(testKey().PubKey()), data)

	var want []byte
	for i := range byte(5) {
		sum := sha256.Sum256([]byte{i})
		want = append(want, sum[:]...)
	}
	data, err = crypto.UnarmorInfoBytes(originalInfo)
	require.NoError(t, err)
	require.Equal(t, want[:157], data)
	// The original can read what we write: same blocks, same checksum. Only the
	// order of the headers may differ, it was random before.
	require.Equal(t, sorted(originalInfo), sorted(crypto.ArmorInfoBytes(data)))
}

func sorted(armor string) map[string]int {
	lines := map[string]int{}
	for line := range strings.Lines(armor) {
		lines[strings.TrimSpace(line)]++
	}
	return lines
}

func TestExportAndImport(t *testing.T) {
	file := crypto.EncryptArmorPrivKey(testKey(), passphrase, "secp256k1")
	key, algo, err := crypto.UnarmorDecryptPrivKey(file, passphrase)
	require.NoError(t, err)
	require.Equal(t, "secp256k1", algo)
	require.True(t, testKey().Equals(key))

	_, _, err = crypto.UnarmorDecryptPrivKey(file, "wrong")
	require.Error(t, err)
	// Mail programs add spaces, text around the block and Windows line ends.
	_, _, err = crypto.UnarmorDecryptPrivKey("Hello,\r\n"+strings.ReplaceAll(file, "\n", "\r\n")+"\r\nBye", passphrase)
	require.NoError(t, err)
}

// Every single changed character of the data must be noticed, because a wrong
// public key means a wrong address.
func TestDamagedPublicKeyIsRefused(t *testing.T) {
	start := strings.Index(originalPubKey, "\n\n") + 2
	end := strings.Index(originalPubKey, "\n-----END")
	for i := start; i < end; i++ {
		if old := originalPubKey[i]; old != '\n' && old != '=' {
			damaged := []byte(originalPubKey)
			if damaged[i] = 'A'; old == 'A' {
				damaged[i] = 'B'
			}
			_, _, err := crypto.UnarmorPubKeyBytes(string(damaged))
			require.Error(t, err, "position %d", i)
		}
	}
}

func TestHostileFiles(t *testing.T) {
	block := func(kind string, headers map[string]string, data []byte) string {
		return crypto.EncodeArmor(kind, headers, data)
	}
	argon := map[string]string{"kdf": "argon2", "salt": "00112233445566778899AABBCCDDEEFF"}
	// A file must not be able to ask for more work than an honest one does. The honest work is measured here, with the cost that the SDK
	// uses, because a slow computer or the race detector makes both slower.
	started := time.Now()
	_, err := bcrypt.GenerateFromPassword([]byte(passphrase), 12)
	require.NoError(t, err)
	limit := 5*time.Second + 3*time.Since(started)
	for name, file := range map[string]string{
		"empty":             "",
		"no block":          "just text\n",
		"only a start":      "-----BEGIN " + keyBlock + "-----",
		"no end":            strings.Split(crypto.EncryptArmorPrivKey(testKey(), passphrase, ""), "-----END")[0],
		"another type":      originalPubKey,
		"unknown kdf":       block(keyBlock, map[string]string{"kdf": "none", "salt": "00"}, make([]byte, 64)),
		"no salt":           block(keyBlock, map[string]string{"kdf": "argon2"}, make([]byte, 64)),
		"salt is not hex":   block(keyBlock, map[string]string{"kdf": "argon2", "salt": "xyz"}, make([]byte, 64)),
		"bcrypt short salt": block(keyBlock, map[string]string{"kdf": "bcrypt", "salt": "00"}, make([]byte, 64)),
		"bcrypt no data":    block(keyBlock, map[string]string{"kdf": "bcrypt", "salt": argon["salt"]}, nil),
		"not encrypted":     block(keyBlock, argon, make([]byte, 64)),
		"line too long":     "-----BEGIN " + keyBlock + "-----\nkdf: argon2\n\n" + strings.Repeat("A", 5000) + "\n-----END " + keyBlock + "-----",
		"not base64":        "-----BEGIN " + keyBlock + "-----\nkdf: argon2\n\n!!!!\n-----END " + keyBlock + "-----",
		"header bomb":       "-----BEGIN " + keyBlock + "-----\n" + strings.Repeat("a: b\n", 1<<19),
		"2 MiB of text":     strings.Repeat("-----BEGIN -----\n", 1<<17),
		"nul bytes":         strings.Repeat("\x00", 1<<16),
	} {
		t.Run(name, func(t *testing.T) {
			started := time.Now()
			require.NotPanics(t, func() {
				key, _, err := crypto.UnarmorDecryptPrivKey(file, passphrase)
				require.Error(t, err)
				require.Nil(t, key)
			})
			require.Less(t, time.Since(started), limit)
		})
	}
}

func FuzzKeyFile(f *testing.F) {
	f.Add(originalPubKey)
	f.Add(originalInfo)
	f.Add(strings.Replace(originalPubKey, "=LlvV\n", "", 1))
	f.Add("-----BEGIN A-----\n\n=AAAA\n-----END A-----")
	f.Fuzz(func(t *testing.T, file string) {
		kind, headers, data, err := crypto.DecodeArmor(file)
		if err != nil {
			return
		}
		// What was accepted must survive another round.
		for k, v := range headers {
			if k == "" || strings.TrimSpace(k) != k || strings.TrimSpace(v) != v || v == "" || strings.ContainsAny(k+v, "\r\n:") {
				return // cannot be written as a header line again
			}
		}
		if kind == "" || strings.TrimSpace(kind) != kind || strings.ContainsAny(kind, "\r\n") {
			return
		}
		kind2, headers2, data2, err := crypto.DecodeArmor(crypto.EncodeArmor(kind, headers, data))
		require.NoError(t, err)
		require.Equal(t, kind, kind2)
		require.Equal(t, headers, headers2)
		require.Equal(t, data, data2)
	})
}
