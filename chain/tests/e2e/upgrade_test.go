//go:build e2e

package e2e

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const rehearsalPlan = "rehearsal-v2" // app.RehearsalUpgrade, only in binaries with the build tag

// TestUpgradeRehearsal takes four validators from one version of the software to
// the next, with the mistakes that operators make. docs/operations/UPGRADE_RUNBOOK.md
// describes the same steps for people.
func TestUpgradeRehearsal(t *testing.T) {
	t.Parallel()
	next, defective := otherBinary(t, "WANGERD_V2"), otherBinary(t, "WANGERD_V2_DEFECT")
	n := newNetwork(t, 30000)
	bob := n.address(n.accounts(), "bob")
	n.mustTx(n.nodes[0], n.accounts(), "alice", "bank", "send", "alice", bob, "1234uwang")
	late := n.nodes[3]
	height := n.scheduleUpgrade(rehearsalPlan, 80)

	n.step("a release that is started too early stops by itself", func(t *testing.T) {
		n.stop(late)
		late.bin = next
		n.start(late)
		n.waitLog(late, "new stores should be added using StoreUpgrades")
		n.kill(late)
		late.bin = ""
		n.start(late)
		n.requireAgreement(n.nodes...)
	})

	var before string
	var bobBefore int64
	n.step("all validators stop at the same height with the same state", func(t *testing.T) {
		before = n.waitHalt(rehearsalPlan, height)
		bobBefore = n.balance(n.nodes[0], bob)
	})

	n.step("a defective release changes nothing", func(t *testing.T) {
		for _, node := range n.nodes {
			n.kill(node)
			node.bin = defective
			n.start(node)
		}
		for _, node := range n.nodes {
			n.waitLog(node, "the migration is defective on purpose")
			n.kill(node)
		}
	})

	n.step("three of four validators with the fixed release are enough", func(t *testing.T) {
		for _, node := range n.nodes[:3] {
			node.bin = next
			n.start(node)
		}
		started := time.Now()
		n.waitHeight(n.nodes[0], height+2)
		t.Logf("first blocks of the new release %.1fs after the start", time.Since(started).Seconds())
		// The header of the upgrade block holds the state hash of the last old block.
		require.Equal(t, before, n.appHash(n.nodes[0], height))
		require.Equal(t, "4200000000000uwang", n.rehearsalValue(n.nodes[0]), "the migration must have run on the new store")
		require.Equal(t, bobBefore, n.balance(n.nodes[0], bob))
	})

	n.step("a validator that skips the upgrade alone is cut off and can be repaired", func(t *testing.T) {
		late.bin = ""
		n.start(late, "--unsafe-skip-upgrades", fmt.Sprint(height))
		n.waitLog(late, "wrong Block.Header.AppHash")
		n.kill(late)
		n.requireProgress(n.nodes[0])

		n.must(late.home, "rollback") // undoes its one wrong block
		late.bin = next
		n.start(late)
		n.requireAgreement(n.nodes...)
	})

	n.step("the old release cannot run after the upgrade", func(t *testing.T) {
		n.stop(late)
		late.bin = ""
		n.start(late)
		n.waitLog(late, "upgrade handler is missing for "+rehearsalPlan)
		n.kill(late)
		late.bin = next
		n.start(late)
		n.requireAgreement(n.nodes...)
	})

	n.step("the upgraded network works and survives a restart of all nodes", func(t *testing.T) {
		n.mustTx(n.nodes[3], n.accounts(), "alice", "bank", "send", "alice", bob, "1uwang")
		for _, node := range n.nodes {
			n.stop(node)
		}
		for _, node := range n.nodes {
			n.start(node)
		}
		n.waitHeight(n.nodes[0], height+5)
		n.requireAgreement(n.nodes...)
		require.Equal(t, bobBefore+1, n.balance(n.nodes[3], bob))
		require.Equal(t, "4200000000000uwang", n.rehearsalValue(n.nodes[3]))
	})
}

// TestUpgradeAbandoned: the release cannot be repaired, so all validators agree to go on without it.
func TestUpgradeAbandoned(t *testing.T) {
	t.Parallel()
	defective := otherBinary(t, "WANGERD_V2_DEFECT")
	n := newNetwork(t, 31000)
	height := n.scheduleUpgrade(rehearsalPlan, 60)
	before := n.waitHalt(rehearsalPlan, height)

	n.step("the defective release cannot go on", func(t *testing.T) {
		for _, node := range n.nodes {
			n.kill(node)
			node.bin = defective
			n.start(node)
		}
		for _, node := range n.nodes {
			n.waitLog(node, "the migration is defective on purpose")
			n.kill(node)
		}
	})
	n.step("the old release goes on when everybody skips the plan", func(t *testing.T) {
		for _, node := range n.nodes {
			node.bin = ""
			n.start(node, "--unsafe-skip-upgrades", fmt.Sprint(height))
		}
		n.waitHeight(n.nodes[0], height+3)
		require.Equal(t, before, n.appHash(n.nodes[0], height))
		n.requireAgreement(n.nodes...)
		require.Empty(t, n.rehearsalValue(n.nodes[0]), "nothing of the abandoned release may be left")
	})
	n.step("the flag is not needed any more after that height", func(t *testing.T) {
		for _, node := range n.nodes {
			n.stop(node)
			n.start(node)
			n.waitHeight(node, height+3)
		}
		bob := n.address(n.accounts(), "bob")
		n.mustTx(n.nodes[1], n.accounts(), "alice", "bank", "send", "alice", bob, "1uwang")
		n.requireAgreement(n.nodes...)
	})
}

// TestUpgradeFromTheFirstVersion runs the real upgrade "v2" on a network that was created and
// used with the last version before it (V1_COMMIT in the Makefile).
func TestUpgradeFromTheFirstVersion(t *testing.T) {
	t.Parallel()
	n := newNetworkOf(t, otherBinary(t, "WANGERD_V1"), 32000)
	next := otherBinary(t, "WANGERD")
	node, alice, bob := n.nodes[0], n.address(n.accounts(), "alice"), n.address(n.accounts(), "bob")
	validator := n.address(n.nodes[1].home, "operator1", "--bech", "val")
	n.mustTx(node, n.accounts(), "alice", "staking", "delegate", validator, "5000000uwang")
	n.mustTx(node, n.accounts(), "alice", "feegrant", "grant", alice, bob, "--spend-limit", "100000uwang")
	height := n.scheduleUpgrade("v2", 60)
	n.waitHalt("v2", height)
	before, err := n.stateSummary(node, alice, bob)
	require.NoError(t, err)

	n.step("the state of the first version is unchanged", func(t *testing.T) {
		for _, node := range n.nodes {
			n.kill(node)
			node.bin = next
			n.start(node)
		}
		n.bin = next
		n.waitHeight(node, height+2)
		after, err := n.stateSummary(node, alice, bob)
		require.NoError(t, err)
		require.Equal(t, before, after)
		n.requireAgreement(n.nodes...)
	})
	n.step("the new modules work and have safe settings", func(t *testing.T) {
		require.Contains(t, n.must(node.home, "query", "fees", "params", "--node", tcp(node), "-o", "json"), `"0.025000000000000000uwang"`)
		require.Regexp(t, `\[\s*"07-tendermint"\s*\]`, n.must(node.home, "query", "ibc", "client", "params", "--node", tcp(node), "-o", "json"))
		var transfer struct {
			Params map[string]bool `json:"params"`
		}
		require.NoError(t, n.query(node, &transfer, "ibc-transfer", "params"))
		require.False(t, transfer.Params["send_enabled"] || transfer.Params["receive_enabled"])
		n.mustTx(n.nodes[2], n.accounts(), "alice", "assets", "create-collection", "after-upgrade", "--policy", "open", "--metadata", "{}")
		n.mustTx(n.nodes[2], n.accounts(), "alice", "assets", "register-asset", "after-upgrade", "one", bob, "--metadata", "{}")
		n.requireAgreement(n.nodes...)
	})
	n.step("the state can be exported and is valid", func(t *testing.T) {
		n.stop(node)
		file := filepath.Join(n.dir, "exported.json")
		n.must(node.home, "export", "--output-document", file)
		n.must(node.home, "genesis", "validate", file)
		n.start(node)
		n.waitHeight(node, n.height(n.nodes[1]))
		n.requireAgreement(n.nodes...)
	})
}

// stateSummary returns what the users own, in a form that can be compared.
func (n *network) stateSummary(node *node, users ...string) (string, error) {
	var out strings.Builder
	for _, args := range [][]string{
		{"bank", "balances", users[0]},
		{"bank", "balances", users[1]},
		{"bank", "total"},
		{"staking", "delegations", users[0]},
		{"staking", "validators"},
		{"feegrant", "grants-by-grantee", users[1]},
	} {
		bz, err := n.run(node.home, append(append([]string{"query"}, args...), "--node", tcp(node), "-o", "json")...)
		if err != nil {
			return "", err
		}
		out.Write(bz)
	}
	return out.String(), nil
}

// scheduleUpgrade lets the validators vote for the plan and returns its height.
func (n *network) scheduleUpgrade(name string, blocksAhead int64) int64 {
	n.t.Helper()
	height := n.height(n.nodes[0]) + blocksAhead
	proposal, err := json.Marshal(map[string]any{
		"title": "Rehearse an upgrade", "summary": "Test proposal", "metadata": "", "deposit": "10000000uwang",
		"messages": []any{map[string]any{
			"@type": "/cosmos.upgrade.v1beta1.MsgSoftwareUpgrade", "authority": n.moduleAddress("gov"),
			"plan": map[string]any{"name": name, "height": fmt.Sprint(height), "info": "rehearsal"},
		}},
	})
	require.NoError(n.t, err)
	file := filepath.Join(n.dir, "upgrade.json")
	require.NoError(n.t, os.WriteFile(file, proposal, 0o600))
	n.mustTx(n.nodes[0], n.accounts(), "bob", "gov", "submit-proposal", file)
	for i, node := range n.nodes {
		n.mustTx(node, node.home, fmt.Sprintf("operator%d", i), "gov", "vote", "1", "yes")
	}
	n.eventually(func() error {
		var res struct {
			Plan struct {
				Name string `json:"name"`
			} `json:"plan"`
		}
		if err := n.query(n.nodes[0], &res, "upgrade", "plan"); err != nil {
			return err
		}
		if res.Plan.Name != name {
			return fmt.Errorf("plan is %q", res.Plan.Name)
		}
		return nil
	}, "the vote to pass")
	require.Less(n.t, n.height(n.nodes[0]), height-10, "the vote took too long for this test")
	return height
}

// waitHalt waits until all nodes stopped before the upgrade block and returns the state hash they agree on.
func (n *network) waitHalt(name string, height int64) string {
	n.t.Helper()
	var hash string
	for _, node := range n.nodes {
		n.waitLog(node, fmt.Sprintf("UPGRADE %q NEEDED at height: %d", name, height))
		var info struct {
			Response struct {
				Height string `json:"last_block_height"`
				Hash   string `json:"last_block_app_hash"`
			} `json:"response"`
		}
		require.NoError(n.t, rpc(node, "abci_info", &info), "the node still answers queries")
		require.Equal(n.t, height-1, atoi(info.Response.Height), node.name)
		if hash == "" {
			hash = info.Response.Hash
		}
		require.Equal(n.t, hash, info.Response.Hash, node.name)
		require.FileExists(n.t, filepath.Join(node.home, "data", "upgrade-info.json"))
	}
	raw, err := base64.StdEncoding.DecodeString(hash)
	require.NoError(n.t, err)
	return fmt.Sprintf("%X", raw)
}

func (n *network) appHash(node *node, height int64) string {
	n.t.Helper()
	var res struct {
		Header struct {
			AppHash string `json:"app_hash"`
		} `json:"header"`
	}
	require.NoError(n.t, rpc(node, fmt.Sprintf("header?height=%d", height), &res))
	return res.Header.AppHash
}

// rehearsalValue reads what the migration of the second version wrote.
func (n *network) rehearsalValue(node *node) string {
	n.t.Helper()
	var res struct {
		Response struct {
			Value []byte `json:"value"`
		} `json:"response"`
	}
	require.NoError(n.t, rpc(node, fmt.Sprintf("abci_query?path=%%22/store/rehearsal/key%%22&data=0x%x", "supply"), &res))
	return string(res.Response.Value)
}
