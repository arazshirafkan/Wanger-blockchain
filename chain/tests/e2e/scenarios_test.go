//go:build e2e

package e2e

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestUse covers what people do on a healthy network: pay, stake and vote.
func TestUse(t *testing.T) {
	t.Parallel()
	n := newNetwork(t, 27000)
	alice, bob := n.address(n.accounts(), "alice"), n.address(n.accounts(), "bob")

	n.step("nodes are connected and agree", func(t *testing.T) {
		for _, node := range n.nodes {
			n.eventually(func() error {
				var info struct {
					Peers string `json:"n_peers"`
				}
				if err := rpc(node, "net_info", &info); err != nil {
					return err
				}
				if info.Peers != "3" {
					return fmt.Errorf("%s has %s peers", node.name, info.Peers)
				}
				return nil
			}, "3 peers")
			s, err := n.status(node)
			require.NoError(t, err)
			require.Equal(t, int64(500_000), s.Power)
		}
		n.requireAgreement(n.nodes...)
	})

	n.step("a transfer through one node is visible on all", func(t *testing.T) {
		aliceBefore, bobBefore := n.balance(n.nodes[0], alice), n.balance(n.nodes[0], bob)
		res := n.mustTx(n.nodes[2], n.accounts(), "alice", "bank", "send", "alice", bob, "1234uwang")
		for _, node := range n.nodes {
			n.waitHeight(node, atoi(res.Height))
			require.Equal(t, aliceBefore-1234-5000, n.balance(node, alice))
			require.Equal(t, bobBefore+1234, n.balance(node, bob))
		}
	})

	n.step("a fee below the floor is refused", func(t *testing.T) {
		out := n.must(n.accounts(), "tx", "bank", "send", "alice", bob, "1uwang", "--fees", "1uwang", "--yes", "--node", tcp(n.nodes[0]), "-o", "json")
		var res txResult
		require.NoError(t, json.Unmarshal([]byte(out), &res))
		require.Equal(t, 13, res.Code, res.RawLog) // ErrInsufficientFee
	})

	validator := n.address(n.nodes[1].home, "operator1", "--bech", "val")
	var unbondingStarted time.Time
	var afterUndelegate int64
	n.step("stake can be delegated and withdrawn", func(t *testing.T) {
		n.mustTx(n.nodes[0], n.accounts(), "alice", "staking", "delegate", validator, "2000000uwang")
		n.eventually(func() error { return n.powerIs(n.nodes[1], 500_002) }, "delegated power")
		n.mustTx(n.nodes[0], n.accounts(), "alice", "staking", "unbond", validator, "2000000uwang")
		unbondingStarted = time.Now()
		afterUndelegate = n.balance(n.nodes[0], alice)
		n.eventually(func() error { return n.powerIs(n.nodes[1], 500_000) }, "power without the delegation")
	})

	n.step("validators can change a parameter by vote", func(t *testing.T) {
		gov := n.moduleAddress("gov")
		params := json.RawMessage(n.must(n.accounts(), "query", "staking", "params", "-o", "json", "--node", tcp(n.nodes[0])))
		var current struct {
			Params map[string]any `json:"params"`
		}
		require.NoError(t, json.Unmarshal(params, &current))
		require.EqualValues(t, 10, current.Params["max_validators"])
		current.Params["max_validators"] = 11
		proposal, err := json.Marshal(map[string]any{
			"title": "Raise the number of validators", "summary": "Test proposal", "metadata": "", "deposit": "10000000uwang",
			"messages": []any{map[string]any{"@type": "/cosmos.staking.v1beta1.MsgUpdateParams", "authority": gov, "params": current.Params}},
		})
		require.NoError(t, err)
		file := filepath.Join(n.dir, "proposal.json")
		require.NoError(t, os.WriteFile(file, proposal, 0o600))
		n.mustTx(n.nodes[0], n.accounts(), "bob", "gov", "submit-proposal", file)
		for i, node := range n.nodes {
			n.mustTx(node, node.home, fmt.Sprintf("operator%d", i), "gov", "vote", "1", "yes")
		}
		n.eventually(func() error {
			if err := n.query(n.nodes[3], &current, "staking", "params"); err != nil {
				return err
			}
			if fmt.Sprint(current.Params["max_validators"]) != "11" {
				return fmt.Errorf("max_validators is %v", current.Params["max_validators"])
			}
			return nil
		}, "the parameter to change")
	})

	n.step("unbonded stake returns after the unbonding time", func(t *testing.T) {
		n.eventually(func() error {
			if got := n.balance(n.nodes[0], alice); got < afterUndelegate+2_000_000 {
				return fmt.Errorf("balance %d", got)
			}
			return nil
		}, "the stake to return")
		require.GreaterOrEqual(t, time.Since(unbondingStarted), 29*time.Second)
	})

	n.step("nobody created tokens", func(t *testing.T) {
		var supply struct {
			Amount struct {
				Amount string `json:"amount"`
			} `json:"amount"`
		}
		require.NoError(t, n.query(n.nodes[0], &supply, "bank", "total-supply-of", "uwang"))
		require.Equal(t, "4200000000000", supply.Amount.Amount)
	})
	n.requireAgreement(n.nodes...)
}

// TestFaults covers nodes that crash, freeze or have a wrong setup.
func TestFaults(t *testing.T) {
	t.Parallel()
	n := newNetwork(t, 28000)
	bob := n.address(n.accounts(), "bob")
	send := func() { n.mustTx(n.nodes[0], n.accounts(), "alice", "bank", "send", "alice", bob, "1uwang") }

	n.step("one of four crashes: the network goes on and the node recovers", func(t *testing.T) {
		n.kill(n.nodes[3])
		send()
		n.requireProgress(n.nodes[0])
		n.start(n.nodes[3])
		n.requireAgreement(n.nodes...)
		require.Equal(t, n.balance(n.nodes[0], bob), n.balance(n.nodes[3], bob))
	})

	n.step("two of four are gone: the network stops instead of forking", func(t *testing.T) {
		n.stop(n.nodes[2])
		n.stop(n.nodes[3])
		time.Sleep(3 * time.Second) // a block in progress may still be committed
		halted := n.height(n.nodes[0])
		time.Sleep(6 * time.Second)
		require.Equal(t, halted, n.height(n.nodes[0]), "2 of 4 validators must not commit blocks")
		n.start(n.nodes[2])
		n.waitHeight(n.nodes[0], halted+3)
		n.start(n.nodes[3])
		n.requireAgreement(n.nodes...)
	})

	n.step("one peer becomes unreachable for a while", func(t *testing.T) {
		require.NoError(t, n.nodes[1].cmd.Process.Signal(syscall.SIGSTOP))
		before := n.height(n.nodes[0])
		n.waitHeight(n.nodes[0], before+3)
		require.NoError(t, n.nodes[1].cmd.Process.Signal(syscall.SIGCONT))
		n.requireAgreement(n.nodes...)
	})

	n.step("a node with an invalid configuration does not start", func(t *testing.T) {
		bad := n.addFullNode("badconfig")
		path := filepath.Join(bad.home, "config", "config.toml")
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(path, []byte(strings.Replace(string(data), `timeout_commit = "500ms"`, `timeout_commit = "-1s"`, 1)), 0o600))
		n.requireExit(bad, "timeout_commit")
	})

	n.step("a node with another genesis cannot join", func(t *testing.T) {
		bad := n.addFullNode("badgenesis")
		path := filepath.Join(bad.home, "config", "genesis.json")
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		// Same chain id, but one voting rule is different.
		changed := strings.Replace(string(data), `"veto_threshold": "0.334`, `"veto_threshold": "0.434`, 1)
		require.NotEqual(t, string(data), changed)
		require.NoError(t, os.WriteFile(path, []byte(changed), 0o600))
		n.start(bad)
		select {
		case <-bad.exited:
		case <-time.After(10 * time.Second):
			s, err := n.status(bad)
			require.NoError(t, err)
			// The header of block 1 has no state hash yet, block 2 has the hash of
			// the state after block 1. That is where the difference shows.
			require.LessOrEqual(t, s.Height, int64(1), "the node must not follow the real network")
		}
		log := tail(filepath.Join(n.dir, bad.name+".log"), 1_000_000)
		require.Contains(t, log, "wrong Block.Header.AppHash")
		n.requireProgress(n.nodes[0])
	})
	n.requireAgreement(n.nodes[:4]...)
}

// TestValidatorLifecycle covers an independent operator: join, validate, fail, come back.
func TestValidatorLifecycle(t *testing.T) {
	t.Parallel()
	n := newNetwork(t, 29000)

	joiner := n.addFullNode("joiner")
	n.step("a new node syncs every block", func(t *testing.T) {
		n.start(joiner)
		n.requireAgreement(n.nodes[0], joiner)
		s, err := n.status(joiner)
		require.NoError(t, err)
		require.Equal(t, int64(1), s.Earliest)
	})

	n.step("a new node starts from a snapshot", func(t *testing.T) {
		n.waitHeight(n.nodes[0], 45) // snapshots are taken every 20 blocks
		quick := n.addFullNode("quick")
		n.useStateSync(quick)
		n.start(quick)
		n.requireAgreement(n.nodes[0], quick)
		s, err := n.status(quick)
		require.NoError(t, err)
		require.Greater(t, s.Earliest, int64(1), "old blocks must not have been downloaded")
	})

	n.step("anybody with stake can become a validator", func(t *testing.T) {
		file := filepath.Join(n.dir, "validator.json")
		spec := fmt.Sprintf(`{"pubkey": %s, "amount": "50000000000uwang", "moniker": "joiner", "commission-rate": "0.05",
			"commission-max-rate": "0.2", "commission-max-change-rate": "0.01", "min-self-delegation": "1"}`,
			n.must(joiner.home, "comet", "show-validator"))
		require.NoError(t, os.WriteFile(file, []byte(spec), 0o600))
		n.mustTx(n.nodes[0], n.accounts(), "alice", "staking", "create-validator", file)
		n.eventually(func() error { return n.powerIs(joiner, 50_000) }, "the new validator to get power")
		n.requireProgress(joiner)
	})

	n.step("a validator that is offline is jailed and can return", func(t *testing.T) {
		operator := n.address(n.accounts(), "alice", "--bech", "val")
		n.stop(joiner)
		var res struct {
			Validator struct {
				Jailed bool   `json:"jailed"`
				Tokens string `json:"tokens"`
			} `json:"validator"`
		}
		n.eventually(func() error {
			if err := n.query(n.nodes[0], &res, "staking", "validator", operator); err != nil {
				return err
			}
			if !res.Validator.Jailed {
				return fmt.Errorf("not jailed yet")
			}
			return nil
		}, "the offline validator to be jailed")
		jailed := time.Now()
		require.Equal(t, int64(50_000_000_000-5_000_000), atoi(res.Validator.Tokens), "0.01%% is slashed")

		n.start(joiner)
		n.requireAgreement(n.nodes[0], joiner)
		early := n.tx(n.nodes[0], n.accounts(), "alice", "slashing", "unjail")
		require.NotZero(t, early.Code, "unjailing before the jail time is over must fail")
		time.Sleep(time.Until(jailed.Add(62 * time.Second)))
		n.mustTx(n.nodes[0], n.accounts(), "alice", "slashing", "unjail")
		n.eventually(func() error { return n.powerIs(joiner, 49_995) }, "the validator to be active again")
		n.requireProgress(joiner)
	})
	n.requireAgreement(n.nodes[0], n.nodes[1], n.nodes[2], n.nodes[3], joiner)
}

// useStateSync lets a new node start from a snapshot of the first two nodes.
func (n *network) useStateSync(node *node) {
	n.t.Helper()
	trusted := n.height(n.nodes[0]) - 3
	var block struct {
		BlockID struct {
			Hash string `json:"hash"`
		} `json:"block_id"`
	}
	require.NoError(n.t, rpc(n.nodes[0], fmt.Sprintf("block?height=%d", trusted), &block))
	for key, value := range map[string]string{
		"statesync.enable": "true", "statesync.rpc_servers": tcp(n.nodes[0]) + "," + tcp(n.nodes[1]),
		"statesync.trust_height": fmt.Sprint(trusted), "statesync.trust_hash": block.BlockID.Hash,
		"statesync.trust_period": "29s", "statesync.discovery_time": "5s",
	} {
		n.must(node.home, "config", "set", "config", key, value, "--skip-validate")
	}
}

func (n *network) powerIs(node *node, want int64) error {
	s, err := n.status(node)
	if err == nil && s.Power != want {
		err = fmt.Errorf("%s has power %d, want %d", node.name, s.Power, want)
	}
	return err
}

func (n *network) moduleAddress(name string) string {
	n.t.Helper()
	var res struct {
		Account struct {
			Value struct {
				Address     string `json:"address"`
				BaseAccount struct {
					Address string `json:"address"`
				} `json:"base_account"`
			} `json:"value"`
		} `json:"account"`
	}
	require.NoError(n.t, n.query(n.nodes[0], &res, "auth", "module-account", name))
	return res.Account.Value.Address + res.Account.Value.BaseAccount.Address
}

// requireExit starts a node and checks that it stops by itself and says why.
func (n *network) requireExit(node *node, reason string) {
	n.t.Helper()
	n.start(node)
	select {
	case <-node.exited:
		require.NotZero(n.t, node.cmd.ProcessState.ExitCode())
		require.Contains(n.t, tail(filepath.Join(n.dir, node.name+".log"), 50), reason)
	case <-time.After(10 * time.Second):
		n.t.Fatalf("%s keeps running", node.name)
	}
}
