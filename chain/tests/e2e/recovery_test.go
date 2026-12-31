//go:build e2e

package e2e

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestRecovery runs the procedures of docs/operations/VALIDATOR_RECOVERY.md and BACKUP_AND_RESTORE.md.
func TestRecovery(t *testing.T) {
	t.Parallel()
	n := newNetwork(t, 25000, longWindow)
	alice, bob := n.address(n.accounts(), "alice"), n.address(n.accounts(), "bob")
	validator := n.nodes[2]
	address := n.consensusAddress(validator)
	backup := filepath.Join(n.dir, "backup")

	n.step("a node comes back from a cold backup", func(t *testing.T) {
		n.stop(validator)
		require.NoError(t, os.CopyFS(backup, os.DirFS(validator.home)))
		n.start(validator)
		n.mustTx(n.nodes[0], n.accounts(), "alice", "bank", "send", "alice", bob, "777uwang")
		n.requireSigning(validator, address)

		n.kill(validator)
		state, err := os.ReadFile(filepath.Join(validator.home, "data", "priv_validator_state.json"))
		require.NoError(t, err)
		require.NoError(t, os.RemoveAll(validator.home))
		require.NoError(t, os.CopyFS(validator.home, os.DirFS(backup)))
		n.protectKeys(validator.home)
		// The signing state is the one file that must be the newest one, not the one of the backup.
		require.NoError(t, os.WriteFile(filepath.Join(validator.home, "data", "priv_validator_state.json"), state, 0o600))
		n.start(validator)
		n.requireSigning(validator, address)
		n.requireAgreement(n.nodes...)
		require.Equal(t, n.balance(n.nodes[0], bob), n.balance(validator, bob))
	})

	n.step("the server is lost, only the key is left", func(t *testing.T) {
		n.kill(validator)
		key, err := os.ReadFile(filepath.Join(backup, "config", "priv_validator_key.json"))
		require.NoError(t, err)
		require.NoError(t, os.RemoveAll(validator.home))

		// 1. A new server follows the chain with a key of its own.
		n.nodes = append(n.nodes[:2:2], n.nodes[3])
		replacement := n.addFullNode("replacement")
		validator = replacement
		n.start(replacement)
		n.requireAgreement(n.nodes[0], replacement)
		require.NoError(t, n.powerIs(replacement, 0))
		n.stop(replacement)

		// 2. It gets the old key and a signing state in the future, so that no
		// height that the old server may have signed can be signed again.
		safe := n.height(n.nodes[0]) + 10
		require.NoError(t, os.WriteFile(filepath.Join(replacement.home, "config", "priv_validator_key.json"), key, 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(replacement.home, "data", "priv_validator_state.json"),
			fmt.Appendf(nil, `{"height": "%d", "round": 0, "step": 3}`, safe), 0o600))
		n.start(replacement)
		n.requireSigning(replacement, address)
		require.Greater(t, n.signState(filepath.Join(replacement.home, "data")), safe)
		for h := safe - 5; h <= safe; h++ {
			require.False(t, n.signed(n.nodes[0], h, address), "height %d is not after the safe height %d", h, safe)
		}
	})

	n.step("the consensus key is replaced", func(t *testing.T) {
		operatorHome := backup // the operator key is not on the new server
		fresh := filepath.Join(n.dir, "fresh")
		n.must(fresh, "init", "fresh", "--chain-id", chainID)
		pubKey := n.must(fresh, "comet", "show-validator")
		supply := n.supply()
		n.mustTx(n.nodes[0], operatorHome, "operator2", "staking", "rotate-cons-pub-key", pubKey)
		require.Equal(t, supply-1_000_000, n.supply(), "the chain burns a fee for the rotation")

		n.stop(validator)
		for _, file := range []string{"config/priv_validator_key.json", "data/priv_validator_state.json"} {
			data, err := os.ReadFile(filepath.Join(fresh, file))
			require.NoError(t, err)
			require.NoError(t, os.WriteFile(filepath.Join(validator.home, file), data, 0o600))
		}
		n.start(validator)
		renewed := n.consensusAddress(validator)
		require.NotEqual(t, address, renewed)
		n.requireSigning(validator, renewed)
		n.eventually(func() error { return n.powerIs(validator, 500_000) }, "the power to move to the new key")
		require.False(t, n.signed(n.nodes[0], n.height(n.nodes[0])-1, address))
	})

	n.step("the network is whole", func(t *testing.T) {
		require.Positive(t, n.balance(n.nodes[0], alice))
		n.mustTx(validator, n.accounts(), "alice", "bank", "send", "alice", bob, "1uwang")
		n.requireAgreement(n.nodes...)
	})
}

// protectKeys restores the file modes that a copy may lose.
func (n *network) protectKeys(home string) {
	n.t.Helper()
	for _, file := range []string{"config/priv_validator_key.json", "config/node_key.json"} {
		require.NoError(n.t, os.Chmod(filepath.Join(home, file), 0o600))
	}
}

func (n *network) supply() int64 {
	n.t.Helper()
	var res struct {
		Amount struct {
			Amount string `json:"amount"`
		} `json:"amount"`
	}
	require.NoError(n.t, n.query(n.nodes[0], &res, "bank", "total-supply-of", "uwang"))
	return atoi(res.Amount.Amount)
}

// consensusAddress is the address that a node reports for its consensus key.
func (n *network) consensusAddress(node *node) string {
	n.t.Helper()
	var res struct {
		Info struct {
			Address string `json:"address"`
		} `json:"validator_info"`
	}
	n.eventually(func() error { return rpc(node, "status", &res) }, "%s to answer", node.name)
	require.NotEmpty(n.t, res.Info.Address)
	return res.Info.Address
}

// signState is the height that a validator or signer has signed last.
func (n *network) signState(dir string) int64 {
	n.t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "priv_validator_state.json"))
	require.NoError(n.t, err)
	var state struct {
		Height string `json:"height"`
	}
	require.NoError(n.t, json.Unmarshal(data, &state))
	return atoi(state.Height)
}

// signed tells whether the block at a height was signed by a validator.
func (n *network) signed(node *node, height int64, address string) bool {
	n.t.Helper()
	var res struct {
		SignedHeader struct {
			Commit struct {
				Signatures []struct {
					Address string `json:"validator_address"`
				} `json:"signatures"`
			} `json:"commit"`
		} `json:"signed_header"`
	}
	require.NoError(n.t, rpc(node, fmt.Sprintf("commit?height=%d", height), &res))
	for _, s := range res.SignedHeader.Commit.Signatures {
		if s.Address == address {
			return true
		}
	}
	return false
}

// requireSigning waits until new blocks carry the signature of a validator.
func (n *network) requireSigning(validator *node, address string) {
	n.t.Helper()
	from := n.height(n.nodes[0])
	n.eventually(func() error {
		h := n.height(n.nodes[0]) - 1 // the last commit can still change
		if h <= from || !n.signed(n.nodes[0], h, address) || !n.signed(n.nodes[0], h-1, address) {
			return fmt.Errorf("%s has not signed height %d", validator.name, h)
		}
		return nil
	}, "%s to sign", validator.name)
}
