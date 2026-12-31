package cmd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	svrcmd "github.com/cosmos/cosmos-sdk/server/cmd"
)

// A new node must limit the work of one query, its memory, and refuse free transactions.
func TestANewNodeHasLimits(t *testing.T) {
	home := t.TempDir()
	root := NewRootCmd()
	root.SetArgs([]string{"init", "node", "--chain-id", "wanger-local-1", "--home", home})
	require.NoError(t, svrcmd.Execute(root, "", home))
	file, err := os.ReadFile(filepath.Join(home, "config", "app.toml"))
	require.NoError(t, err)
	require.Regexp(t, `(?m)^query-gas-limit = "50000000"$`, string(file))
	require.Regexp(t, `(?m)^iavl-cache-size = 100000$`, string(file))
	require.Regexp(t, `(?m)^minimum-gas-prices = "0.025uwang"$`, string(file))
}
