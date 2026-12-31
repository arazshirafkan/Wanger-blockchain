//go:build e2e

package e2e

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestIBC connects two networks with a relayer in a process of its own and moves test tokens there and back.
func TestIBC(t *testing.T) {
	t.Parallel()
	bin := otherBinary(t, "RELAYER")
	// The light client of the second network trusts headers of the first one for 85% of its unbonding time.
	a := newNetwork(t, 28000, replacing(`"unbonding_time": "30s"`, `"unbonding_time": "60s"`))
	b := newNetworkIn(t, "local", otherBinary(t, "WANGERD"), 28500,
		replacing(`"voting_period": "60s"`, `"voting_period": "15s"`), replacing(`"expedited_voting_period": "30s"`, `"expedited_voting_period": "8s"`))
	r := &relayer{t: t, bin: bin, home: filepath.Join(a.dir, "relayer")}
	r.must("config", "init")
	for _, n := range []*network{a, b} {
		file := filepath.Join(n.dir, "chain.json")
		require.NoError(t, os.WriteFile(file, []byte(fmt.Sprintf(`{"type":"cosmos","value":{"key":"relay","chain-id":%q,"rpc-addr":%q,
			"account-prefix":"wanger","keyring-backend":"test","gas-adjustment":1.5,"gas-prices":"0.03uwang","min-gas-amount":0,
			"debug":false,"timeout":"20s","output-format":"json","sign-mode":"direct","coin-type":118}}`, n.id, n.nodes[0].rpc)), 0o600))
		r.must("chains", "add", "--file", file, n.id)
		address := strings.TrimSpace(r.must("keys", "add", n.id, "relay"))
		address = address[strings.Index(address, `"address":"`)+len(`"address":"`):]
		address = address[:strings.Index(address, `"`)]
		n.mustTx(n.nodes[0], n.accounts(), "alice", "bank", "send", "alice", address, "1000000000uwang")
	}
	r.must("paths", "new", a.id, b.id, "test")
	r.must("transact", "link", "test", "--timeout", "30s")

	alice, bob := a.address(a.accounts(), "alice"), b.address(b.accounts(), "bob")
	send := func(from *network, key, to, coin string, more ...string) {
		from.mustTx(from.nodes[1], from.accounts(), key, append([]string{"ibc-transfer", "transfer", "transfer", "channel-0", to, coin}, more...)...)
	}
	voucher := func() (denom string, amount int64) {
		var res struct {
			Balances []struct{ Denom, Amount string } `json:"balances"`
		}
		require.NoError(t, b.query(b.nodes[2], &res, "bank", "balances", bob))
		for _, c := range res.Balances {
			if strings.HasPrefix(c.Denom, "ibc/") {
				return c.Denom, atoi(c.Amount)
			}
		}
		return "", 0
	}
	before := a.balance(a.nodes[0], alice)

	a.step("a transfer arrives as a voucher", func(t *testing.T) {
		send(a, "alice", bob, "1000uwang")
		r.must("transact", "flush", "test")
		_, amount := voucher()
		require.Equal(t, int64(1000), amount)
	})
	a.step("the voucher goes back and is exchanged for the original", func(t *testing.T) {
		denom, _ := voucher()
		send(b, "bob", alice, "1000"+denom)
		r.must("transact", "flush", "test")
		_, amount := voucher()
		require.Zero(t, amount)
		require.Equal(t, before-5000, a.balance(a.nodes[0], alice))
	})
	a.step("without a relayer the tokens come back after the timeout", func(t *testing.T) {
		held := a.balance(a.nodes[0], alice)
		send(a, "alice", bob, "777uwang", "--packet-timeout-timestamp", "3000000000", "--packet-timeout-height", "0-0")
		require.Equal(t, held-777-5000, a.balance(a.nodes[0], alice))
		b.waitHeight(b.nodes[0], b.height(b.nodes[0])+12)
		r.must("transact", "flush", "test")
		require.Equal(t, held-5000, a.balance(a.nodes[0], alice))
		_, amount := voucher()
		require.Zero(t, amount)
	})
	a.step("a light client that expired is repaired by a vote", func(t *testing.T) {
		send(a, "alice", bob, "5uwang")
		status := func(client string) string {
			var res struct{ Status string }
			require.NoError(t, b.query(b.nodes[0], &res, "ibc", "client", "status", client))
			return res.Status
		}
		for deadline := time.Now().Add(2 * time.Minute); status("07-tendermint-0") != "Expired"; time.Sleep(time.Second) {
			require.True(t, time.Now().Before(deadline), "the client did not expire")
		}
		r.must("paths", "new", a.id, b.id, "substitute")
		r.must("transact", "clients", "substitute", "--override")
		require.Equal(t, "Active", status("07-tendermint-1"))
		proposal := filepath.Join(b.dir, "recover.json")
		require.NoError(t, os.WriteFile(proposal, []byte(fmt.Sprintf(`{"title":"Repair","summary":"Repair the client","deposit":"10000000uwang","messages":[
			{"@type":"/ibc.core.client.v1.MsgRecoverClient","subject_client_id":"07-tendermint-0","substitute_client_id":"07-tendermint-1","signer":%q}]}`,
			b.moduleAddress("gov"))), 0o600))
		b.mustTx(b.nodes[0], b.accounts(), "bob", "gov", "submit-proposal", proposal)
		var vote sync.WaitGroup
		for i, node := range b.nodes {
			vote.Go(func() { b.mustTx(node, node.home, fmt.Sprintf("operator%d", i), "gov", "vote", "1", "yes") })
		}
		vote.Wait()
		b.eventually(func() error {
			if s := status("07-tendermint-0"); s != "Active" {
				return fmt.Errorf("the client is %s", s)
			}
			return nil
		}, "the vote to repair the client")
		r.must("transact", "flush", "test")
		_, amount := voucher()
		require.Equal(t, int64(5), amount, "the packet that waited is delivered")
		a.requireAgreement(a.nodes...)
		b.requireAgreement(b.nodes...)
	})
}

func replacing(old, new string) func(string) string {
	return func(genesis string) string { return strings.Replace(genesis, old, new, 1) }
}

type relayer struct {
	t         *testing.T
	bin, home string
}

func (r *relayer) must(args ...string) string {
	r.t.Helper()
	out, err := exec.Command(r.bin, append(args, "--home", r.home)...).CombinedOutput()
	require.NoError(r.t, err, "relayer %s\n%s", strings.Join(args, " "), out)
	return string(out)
}
