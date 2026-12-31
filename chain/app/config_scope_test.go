package app_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/arazshirafkan/Wanger-blockchain/chain/app"
)

// The SDK finds its global settings, such as the prefix of addresses, by the path of the program, and it asks for the path every time.
// If somebody renames the file of a running node, the node must go on with the same settings: with others it reads no address of
// this chain any more, takes them for empty, and computes another state than everybody else, without any error.
//
// The child renames itself. With "defect" it does so without our protection, which shows that the test would notice.
func TestARunningNodeCanBeRenamed(t *testing.T) {
	address := sdk.AccAddress(make([]byte, 20)).String()
	if mode := os.Getenv("WANGER_RENAME_TEST"); mode != "" {
		if mode == "defect" {
			require.NoError(t, os.Unsetenv(sdk.EnvConfigScope))
		}
		self, err := os.Executable()
		require.NoError(t, err)
		_ = sdk.GetConfig()
		require.NoError(t, os.Rename(self, self+".previous"))
		require.Equal(t, app.AccountAddressPrefix, sdk.GetConfig().GetBech32AccountAddrPrefix())
		_, err = sdk.AccAddressFromBech32(address)
		require.NoError(t, err)
		return
	}
	self, err := os.Executable()
	require.NoError(t, err)
	program, err := os.ReadFile(self)
	require.NoError(t, err)
	for mode, works := range map[string]bool{"protected": true, "defect": false} {
		path := filepath.Join(t.TempDir(), "app.test")
		require.NoError(t, os.WriteFile(path, program, 0o700))
		child := exec.Command(path, "-test.run=^TestARunningNodeCanBeRenamed$")
		child.Env = append(os.Environ(), "WANGER_RENAME_TEST="+mode)
		child.Dir = t.TempDir()
		out, err := child.CombinedOutput()
		if works {
			require.NoError(t, err, string(out))
		} else {
			require.Error(t, err, "the SDK does not need this protection any more")
			require.Contains(t, string(out), `actual  : "cosmos"`)
		}
	}
}
