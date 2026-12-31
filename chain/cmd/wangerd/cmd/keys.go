package cmd

import (
	"errors"
	"os"

	"github.com/spf13/cobra"
	"golang.org/x/crypto/chacha20poly1305"

	"github.com/cosmos/cosmos-sdk/client/keys"
	"github.com/cosmos/cosmos-sdk/crypto"
)

// keysCommand returns the SDK's key commands. "keys import" refuses a file
// whose content is too short to be an encrypted key: SDK v0.55.2 returns
// neither a key nor an error for it and then crashes.
func keysCommand() *cobra.Command {
	root := keys.Commands()
	for _, sub := range root.Commands() {
		if sub.Name() == "import" {
			sub.PreRunE = func(_ *cobra.Command, args []string) error { return checkKeyFile(args[1]) }
		}
	}
	return root
}

func checkKeyFile(path string) error {
	text, err := os.ReadFile(path) // #nosec G304 -- the user names the file
	if err != nil {
		return err
	}
	_, _, data, err := crypto.DecodeArmor(string(text))
	if err != nil {
		return err
	}
	if len(data) <= chacha20poly1305.Overhead {
		return errors.New("the key file is damaged: its encrypted part is too short")
	}
	return nil
}
