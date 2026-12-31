package signer

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cometbft/cometbft/crypto"
	"github.com/cometbft/cometbft/crypto/ed25519"
	"github.com/cometbft/cometbft/privval"
	privvalproto "github.com/cometbft/cometbft/proto/tendermint/privval"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	cmttypes "github.com/cometbft/cometbft/types"
	"github.com/stretchr/testify/require"
)

const chain = "wanger-local-1"

// module stands for a key whose secret cannot be read, like one in a hardware module. It is a test double, not a proof for any hardware.
type module struct {
	secret crypto.PrivKey
	broken error
}

func (m *module) PubKey() crypto.PubKey { return m.secret.PubKey() }
func (m *module) Sign(b []byte) ([]byte, error) {
	if m.broken != nil {
		return nil, m.broken
	}
	return m.secret.Sign(b)
}

func vote(height int64, round int32, block byte) *cmtproto.Vote {
	hash := make([]byte, 32)
	hash[0] = block
	return &cmtproto.Vote{
		Type: cmtproto.PrecommitType, Height: height, Round: round, Timestamp: time.Unix(1, 0).UTC(),
		BlockID: cmtproto.BlockID{Hash: hash, PartSetHeader: cmtproto.PartSetHeader{Total: 1, Hash: hash}},
	}
}

type clock struct{ time.Time }

func setup(t *testing.T) (*Guard, *module, *clock, *[]Record) {
	t.Helper()
	key, c, log := &module{secret: ed25519.GenPrivKey()}, &clock{time.Unix(1_000_000, 0)}, &[]Record{}
	g := New(key, privval.FilePVLastSignState{}, filepath.Join(t.TempDir(), "state.json"), c.Time, DefaultLimits, func(r Record) error { *log = append(*log, r); return nil })
	g.now = func() time.Time { c.Time = c.Add(20 * time.Millisecond); return c.Time }
	return g, key, c, log
}

func TestSignsWithoutTheSecret(t *testing.T) {
	g, key, _, log := setup(t)
	v := vote(1_000_000, 0, 1)
	require.NoError(t, g.SignVote(chain, v), "a new key may start at any height")
	require.True(t, key.PubKey().VerifySignature(cmttypes.VoteSignBytes(chain, v), v.Signature))
	require.ErrorContains(t, g.SignVote(chain, vote(1_000_000, 0, 2)), "conflicting data")
	require.Len(t, *log, 2)
	require.Contains(t, (*log)[1].Error, "conflicting data")

	key.broken = errors.New("module removed")
	failed := vote(1_000_001, 0, 1)
	require.ErrorContains(t, g.SignVote(chain, failed), "module removed")
	require.Empty(t, failed.Signature)
	require.EqualValues(t, 1_000_000, g.Height(), "nothing was signed, so the height is still free")
}

// A node that was taken over asks for a height in the far future. If it got that signature, the validator could not sign until then.
func TestTheFutureCannotBeUsedUp(t *testing.T) {
	g, _, c, _ := setup(t)
	require.NoError(t, g.SignVote(chain, vote(100, 0, 1)))
	require.ErrorContains(t, g.SignVote(chain, vote(math.MaxInt64, 0, 1)), "too far ahead")
	reached := int64(100)
	start := c.Time
	for h := int64(101); c.Sub(start) < time.Minute; {
		if g.SignVote(chain, vote(h, 0, 1)) == nil {
			reached = h
			h += 50
		}
	}
	require.Less(t, reached, int64(100+200+4*61+50), "an attacker for one minute wins a few minutes of heights at most")

	c.Time = c.Add(72 * time.Hour)
	require.NoError(t, g.SignVote(chain, vote(reached+72*3600/2, 0, 1)), "after three days of downtime it goes on by itself")
	require.Error(t, g.SignVote(chain, vote(reached+72*3600*4, 0, 1)), "but the pause is used only once")
	for _, bad := range []*cmtproto.Vote{vote(0, 0, 1), vote(-5, 0, 1), vote(g.Height()+1, -1, 1), vote(g.Height()+1, math.MaxInt32, 1)} {
		require.ErrorContains(t, g.SignVote(chain, bad), "out of range")
	}
}

func TestFlood(t *testing.T) {
	g, _, c, _ := setup(t)
	g.now = func() time.Time { return c.Time }
	refused := 0
	for range 500 {
		if errors.Is(g.SignVote(chain, vote(1, 0, 1)), errRate) {
			refused++
		}
	}
	require.Equal(t, 450, refused)
	c.Time = c.Add(time.Second)
	require.NoError(t, g.SignVote(chain, vote(2, 0, 1)))
}

func TestNoSignatureWithoutALogAndNoneAfterTheEnd(t *testing.T) {
	g, _, _, _ := setup(t)
	g.record = func(Record) error { return errors.New("disk full") }
	require.ErrorContains(t, g.SignVote(chain, vote(1, 0, 1)), "disk full")
	g.record = func(Record) error { return nil }
	var all sync.WaitGroup
	for h := range int64(20) {
		all.Go(func() { _ = g.SignVote(chain, vote(h+2, 0, 1)) })
	}
	g.Close()
	height := g.Height()
	all.Wait()
	require.Equal(t, height, g.Height())
	require.ErrorIs(t, g.SignVote(chain, vote(100, 0, 1)), errClosed)
}

func TestAuditRotation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	a, err := OpenAudit(path)
	require.NoError(t, err)
	a.max = 1000
	for i := range 500 {
		require.NoError(t, a.Write(Record{Kind: "prevote", Height: int64(i)}))
	}
	require.NoError(t, a.Close())
	files, err := filepath.Glob(path + "*")
	require.NoError(t, err)
	require.Len(t, files, auditFiles)
	text, err := os.ReadFile(path)
	require.NoError(t, err)
	require.True(t, strings.HasSuffix(string(text), "\n"))
	require.Contains(t, string(text), `"height":499`)
}

// Any bytes from the node: no crash, and never two signatures for the same step.
func FuzzRequests(f *testing.F) {
	for _, m := range []privvalproto.Message{
		{Sum: &privvalproto.Message_SignVoteRequest{SignVoteRequest: &privvalproto.SignVoteRequest{ChainId: chain}}},
		{Sum: &privvalproto.Message_SignVoteRequest{SignVoteRequest: &privvalproto.SignVoteRequest{ChainId: chain, Vote: &cmtproto.Vote{Type: 77}}}},
		{Sum: &privvalproto.Message_SignVoteRequest{SignVoteRequest: &privvalproto.SignVoteRequest{ChainId: chain, Vote: vote(3, 0, 1)}}},
		{Sum: &privvalproto.Message_SignProposalRequest{SignProposalRequest: &privvalproto.SignProposalRequest{ChainId: chain}}},
		{Sum: &privvalproto.Message_SignProposalRequest{SignProposalRequest: &privvalproto.SignProposalRequest{ChainId: chain, Proposal: &cmtproto.Proposal{Type: 32, Height: 4}}}},
		{Sum: &privvalproto.Message_PubKeyRequest{PubKeyRequest: &privvalproto.PubKeyRequest{ChainId: "other"}}},
		{},
	} {
		bz, err := m.Marshal()
		require.NoError(f, err)
		f.Add(bz)
	}
	f.Fuzz(func(t *testing.T, bz []byte) {
		var m privvalproto.Message
		if m.Unmarshal(bz) != nil {
			return
		}
		g, _, _, log := setup(t)
		require.NoError(t, g.SignVote(chain, vote(3, 0, 1)))
		_, _ = Handle(g, m, chain)
		require.LessOrEqual(t, len(*log), 2)
		require.GreaterOrEqual(t, g.Height(), int64(3))
		require.Error(t, g.SignVote(chain, vote(3, 0, 2)))
	})
}
