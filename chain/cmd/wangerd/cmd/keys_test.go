package cmd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/cosmos/cosmos-sdk/crypto"
	"github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
	svrcmd "github.com/cosmos/cosmos-sdk/server/cmd"
)

// Runs the real command line with files that somebody else could have sent.
func TestImportOfKeyFiles(t *testing.T) {
	const passphrase = "correct horse battery"
	importKey := func(name, file string) error {
		// The key commands read the passphrase from the standard input of the process.
		input := filepath.Join(t.TempDir(), "input")
		require.NoError(t, os.WriteFile(input, []byte(passphrase+"\n"), 0o600))
		stdin, err := os.Open(input)
		require.NoError(t, err)
		defer stdin.Close()
		defer func(old *os.File) { os.Stdin = old }(os.Stdin)
		os.Stdin = stdin

		root := NewRootCmd()
		root.SilenceUsage = true
		home := t.TempDir()
		path := filepath.Join(home, "key.txt")
		require.NoError(t, os.WriteFile(path, []byte(file), 0o600))
		root.SetArgs([]string{"keys", "import", name, path, "--home", home, "--keyring-backend", "test"})
		return svrcmd.Execute(root, "", home)
	}
	headers := map[string]string{"kdf": "argon2", "salt": "00112233445566778899AABBCCDDEEFF"}
	short := crypto.EncodeArmor("TENDERMINT PRIVATE KEY", headers, []byte("short"))
	require.NotPanics(t, func() { require.ErrorContains(t, importKey("short", short), "too short") })

	wrong := crypto.EncodeArmor("TENDERMINT PRIVATE KEY", headers, make([]byte, 64))
	require.ErrorContains(t, importKey("wrong", wrong), "invalid account password")

	good := crypto.EncryptArmorPrivKey(secp256k1.GenPrivKey(), passphrase, "secp256k1")
	require.NoError(t, importKey("good", good))
}
