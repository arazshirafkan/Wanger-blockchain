package encoding

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

// The codecs are used by programs that may not write where they run.
func TestLeavesNoFiles(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	require.NotNil(t, Default().Codec)
	files, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Empty(t, files)
}
