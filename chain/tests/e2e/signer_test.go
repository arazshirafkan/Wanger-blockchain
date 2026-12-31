//go:build e2e

package e2e

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cometbft/cometbft/crypto"
	"github.com/cometbft/cometbft/crypto/ed25519"
	"github.com/cometbft/cometbft/libs/log"
	"github.com/cometbft/cometbft/lp2p"
	"github.com/cometbft/cometbft/privval"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	"github.com/stretchr/testify/require"
)

// signer is a wanger-signer process.
type signer struct {
	node
	address string
}

func (n *network) newSigner(name string) *signer {
	s := &signer{node: node{name: name, home: filepath.Join(n.dir, name)}}
	n.t.Cleanup(func() {
		if n.t.Failed() {
			n.t.Logf("last log lines of %s:\n%s", name, tail(filepath.Join(n.dir, name+".log"), 15))
		}
		n.kill(&s.node)
	})
	return s
}

func (s *signer) run(args ...string) (string, error) {
	out, err := exec.Command(os.Getenv("SIGNER"), append(args, "--home", s.home)...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func (n *network) startSigner(s *signer) {
	n.launch(&s.node, exec.Command(os.Getenv("SIGNER"), "start", "--home", s.home, "--chain-id", chainID, "--node", s.address))
}

// TestSignerNetwork moves the key of a validator into a separate process and
// checks what happens when either side fails or somebody else tries to connect.
func TestSignerNetwork(t *testing.T) {
	t.Parallel()
	require.NotEmpty(t, os.Getenv("SIGNER"), "set SIGNER to the wanger-signer binary, or run the test with make")
	n := newNetwork(t, 32000, longWindow)
	validator := n.nodes[3]
	address := n.consensusAddress(validator)
	remote := n.newSigner("signer")

	n.step("move the key from the node to the signer", func(t *testing.T) {
		n.stop(validator)
		require.NoError(t, os.MkdirAll(remote.home, 0o700))
		require.NoError(t, os.Rename(filepath.Join(validator.home, "config", "priv_validator_key.json"), filepath.Join(remote.home, "priv_validator_key.json")))
		require.NoError(t, os.Rename(filepath.Join(validator.home, "data", "priv_validator_state.json"), filepath.Join(remote.home, "priv_validator_state.json")))
		signerID, err := remote.run("init")
		require.NoError(t, err, signerID)
		nodeID, err := remote.run("id", filepath.Join(validator.home, "config", "node_key.json"))
		require.NoError(t, err, nodeID)
		n.must(validator.home, "config", "set", "config", "priv_validator_laddr", "noise://"+signerID+"@127.0.0.1:32503", "--skip-validate")
		remote.address = "noise://" + nodeID + "@127.0.0.1:32503"

		n.startSigner(remote)
		n.start(validator)
		n.requireSigning(validator, address)
	})

	n.step("a signer with another identity is refused", func(t *testing.T) {
		n.stop(&remote.node)
		thief := n.newSigner("thief") // killed at the end of this step
		out, err := thief.run("init")
		require.NoError(t, err, out)
		thief.address = remote.address
		n.startSigner(thief)
		n.waitLog(validator, "rejecting non-allowlisted signer peer")
		n.kill(&thief.node)
		n.startSigner(remote)
		n.requireSigning(validator, address)
	})

	n.step("the signer does not talk to another node", func(t *testing.T) {
		n.stop(&remote.node)
		right := remote.address
		out, err := remote.run("id", filepath.Join(n.nodes[0].home, "config", "node_key.json"))
		require.NoError(t, err, out)
		remote.address = "noise://" + out + "@127.0.0.1:32503"
		n.startSigner(remote)
		n.waitLog(&remote.node, "the node is not the expected one")
		n.stop(&remote.node)
		remote.address = right
		n.startSigner(remote)
		n.requireSigning(validator, address)
	})

	n.step("a second signer on the same files does not start", func(t *testing.T) {
		out, err := remote.run("start", "--chain-id", chainID, "--node", remote.address)
		require.Error(t, err)
		require.Contains(t, out, "another signer uses")
	})

	n.step("the signer crashes and comes back", func(t *testing.T) {
		before := n.signState(remote.home)
		n.kill(&remote.node)
		n.requireProgress(n.nodes[0]) // the other three go on
		n.startSigner(remote)
		n.requireSigning(validator, address)
		require.Greater(t, n.signState(remote.home), before)
	})

	n.step("the node crashes and comes back", func(t *testing.T) {
		n.kill(validator)
		n.requireProgress(n.nodes[0])
		n.start(validator)
		n.requireSigning(validator, address)
	})

	n.step("the node does not start without its signer", func(t *testing.T) {
		n.stop(validator)
		n.kill(&remote.node)
		n.start(validator)
		select {
		case <-validator.exited:
			validator.cmd = nil
		case <-time.After(20 * time.Second):
			_, err := n.status(validator)
			require.Error(t, err, "a node without a key must not serve")
			n.kill(validator)
		}
		n.startSigner(remote)
		n.start(validator)
		n.requireSigning(validator, address)
	})

	n.step("the validator was never punished", func(t *testing.T) {
		var res struct {
			Info []struct {
				Tombstoned bool `json:"tombstoned"`
			} `json:"info"`
		}
		require.NoError(t, n.query(n.nodes[0], &res, "slashing", "signing-infos"))
		require.Len(t, res.Info, 4)
		for _, info := range res.Info {
			require.False(t, info.Tombstoned)
		}
		require.NoError(t, n.powerIs(validator, 500_000))
	})
	n.requireAgreement(n.nodes...)
}

// TestSignerRefusesToSignTwice plays a node that lies to the signer.
func TestSignerRefusesToSignTwice(t *testing.T) {
	t.Parallel()
	require.NotEmpty(t, os.Getenv("SIGNER"), "set SIGNER to the wanger-signer binary, or run the test with make")
	n := &network{t: t, dir: t.TempDir()}
	s := n.newSigner("signer")
	signerID, err := s.run("init")
	require.NoError(t, err, signerID)
	nodeKey := ed25519.GenPrivKey()
	nodeID, err := lp2p.IDFromPrivateKey(nodeKey)
	require.NoError(t, err)
	s.address = fmt.Sprintf("noise://%s@127.0.0.1:32600", nodeID)
	endpoint, err := privval.NewSignerListenerFromAddr("noise://"+signerID+"@127.0.0.1:32600", nodeKey, log.NewNopLogger())
	require.NoError(t, err)
	n.startSigner(s)
	client, err := privval.NewSignerClient(endpoint, chainID)
	require.NoError(t, err)
	defer client.Close()
	key, err := client.GetPubKey()
	require.NoError(t, err)

	vote := func(height int64, round int32, block byte) *cmtproto.Vote {
		hash := make([]byte, 32)
		hash[0] = block
		return &cmtproto.Vote{
			Type: cmtproto.PrecommitType, Height: height, Round: round, Timestamp: time.Unix(height, 0).UTC(), ValidatorAddress: key.Address(),
			BlockID: cmtproto.BlockID{Hash: hash, PartSetHeader: cmtproto.PartSetHeader{Total: 1, Hash: hash}},
		}
	}
	refuseOld := func(t *testing.T) {
		require.NoError(t, client.SignVote(chainID, vote(10, 2, 1)), "the same vote again gets the same signature")
		require.ErrorContains(t, client.SignVote(chainID, vote(10, 2, 2)), "conflicting data")
		require.ErrorContains(t, client.SignVote(chainID, vote(10, 1, 2)), "round regression")
		require.ErrorContains(t, client.SignVote(chainID, vote(9, 2, 1)), "height regression")
		proposal := &cmtproto.Proposal{Type: cmtproto.ProposalType, Height: 10, Round: 2, Timestamp: time.Unix(10, 0).UTC(), BlockID: vote(10, 2, 1).BlockID}
		require.ErrorContains(t, client.SignProposal(chainID, proposal), "step regression")
	}
	reconnect := func() {
		n.startSigner(s)
		n.eventually(func() error {
			got, err := client.GetPubKey()
			if err == nil && !sameKey(got, key) {
				err = fmt.Errorf("another key")
			}
			return err
		}, "the signer to connect again")
	}

	require.NoError(t, client.SignVote(chainID, vote(10, 2, 1)))
	t.Run("while it runs", refuseOld)
	t.Run("after it was killed", func(t *testing.T) {
		n.kill(&s.node)
		reconnect()
		refuseOld(t)
	})
	t.Run("on another chain", func(t *testing.T) {
		require.Error(t, client.SignVote("wanger-local-1", vote(11, 0, 1)))
	})
	require.NoError(t, client.SignVote(chainID, vote(11, 0, 2)), "later heights are signed")
	t.Run("a height in the far future", func(t *testing.T) {
		require.ErrorContains(t, client.SignVote(chainID, vote(1<<32, 0, 1)), "too far ahead")
		require.NoError(t, client.SignVote(chainID, vote(12, 0, 1)), "the validator can go on")
	})
	t.Run("a vote of an unknown type", func(t *testing.T) {
		strange := vote(13, 0, 1)
		strange.Type = 77
		require.ErrorContains(t, client.SignVote(chainID, strange), "malformed")
	})
	t.Run("every request is in the audit log", func(t *testing.T) {
		text, err := os.ReadFile(filepath.Join(s.home, "audit.jsonl"))
		require.NoError(t, err)
		require.Contains(t, string(text), "too far ahead")
		require.Contains(t, string(text), "conflicting data")
	})

	refuseStart := func(t *testing.T, reason string, args ...string) {
		out, err := s.run(append([]string{"start"}, args...)...)
		require.Error(t, err)
		require.Contains(t, out, reason)
	}
	n.kill(&s.node)
	t.Run("a chain that is not a test network", func(t *testing.T) {
		refuseStart(t, "not a Wanger test network", "--chain-id", "wanger-1", "--node", s.address)
	})
	t.Run("a key that others can read", func(t *testing.T) {
		path := filepath.Join(s.home, "priv_validator_key.json")
		require.NoError(t, os.Chmod(path, 0o644))
		refuseStart(t, "can be read by other users", "--chain-id", chainID, "--node", s.address)
		require.NoError(t, os.Chmod(path, 0o600))
	})
	t.Run("a connection without authentication", func(t *testing.T) {
		refuseStart(t, "not a noise address", "--chain-id", chainID, "--node", "tcp://127.0.0.1:32600")
	})
	t.Run("without its signing state", func(t *testing.T) {
		require.NoError(t, os.Remove(filepath.Join(s.home, "priv_validator_state.json")))
		refuseStart(t, "the signing state is missing", "--chain-id", chainID, "--node", s.address)
		out, err := s.run("init")
		require.Error(t, err, "init must not invent a state for an existing key")
		require.Contains(t, out, "found only one of")
	})
}

func sameKey(a, b crypto.PubKey) bool { return a != nil && b != nil && a.Equals(b) }
