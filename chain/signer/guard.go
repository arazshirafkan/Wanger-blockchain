// Package signer checks what a node asks a validator key to sign, before CometBFT's FilePV decides about double signing.
//
// The node is connected to the public network, so the signer treats it as possibly taken over. A node that lies can not get a
// second signature for a height (FilePV) and can not use up the heights of the future or flood the signer (Guard).
package signer

import (
	"errors"
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/cometbft/cometbft/crypto"
	"github.com/cometbft/cometbft/privval"
	privvalproto "github.com/cometbft/cometbft/proto/tendermint/privval"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	cmttypes "github.com/cometbft/cometbft/types"
	"golang.org/x/time/rate"
)

// Key makes signatures. A file key and a hardware module look the same from here: Guard and FilePV never ask for the secret bytes.
// Only file keys exist and were tested.
type Key interface {
	PubKey() crypto.PubKey
	Sign(message []byte) ([]byte, error)
}

// Limits of a Guard.
type Limits struct {
	// HeightsPerSecond is faster than any Wanger network makes blocks. The next height may be ahead of the last signed one by
	// HeightBurst plus this for each second since then.
	HeightsPerSecond, HeightBurst float64
	MaxRound                      int32
	// Requests per second.
	Requests rate.Limit
}

// DefaultLimits suit all test networks.
var DefaultLimits = Limits{HeightsPerSecond: 4, HeightBurst: 200, MaxRound: 10_000, Requests: 50}

// Record says what happened to one request.
type Record struct {
	Time   time.Time `json:"time"`
	Kind   string    `json:"kind"`
	Height int64     `json:"height"`
	Round  int32     `json:"round"`
	Block  string    `json:"block"`
	Error  string    `json:"error,omitempty"`
}

// Guard is the validator that the node talks to.
type Guard struct {
	mu       sync.Mutex
	key      Key
	pv       *privval.FilePV
	limits   Limits
	requests *rate.Limiter
	ahead    float64 // heights that may be skipped now
	since    time.Time
	now      func() time.Time
	record   func(Record) error
	closed   bool
}

var (
	errClosed = errors.New("the signer is shutting down")
	errRate   = errors.New("too many requests")
)

// New returns a guard. lastSigned is when state was written; the chain may have gone on since then.
func New(key Key, state privval.FilePVLastSignState, statePath string, lastSigned time.Time, limits Limits, record func(Record) error) *Guard {
	// FilePV has the path of the state in a private field, so it is made by the constructor and filled afterwards.
	pv := privval.NewFilePV(external{key}, "", statePath)
	pv.LastSignState.Height, pv.LastSignState.Round, pv.LastSignState.Step = state.Height, state.Round, state.Step
	pv.LastSignState.Signature, pv.LastSignState.SignBytes = state.Signature, state.SignBytes
	//nolint:forbidigo // the signer is no part of the state machine
	g := &Guard{key: key, pv: pv, limits: limits, requests: rate.NewLimiter(limits.Requests, int(limits.Requests)), now: time.Now, record: record, since: lastSigned, ahead: limits.HeightBurst}
	if state.Height == 0 {
		g.ahead = math.Inf(1) // a new key: any height may be the first
	}
	return g
}

// GetPubKey implements types.PrivValidator.
func (g *Guard) GetPubKey() (crypto.PubKey, error) { return g.key.PubKey(), nil }

// SignVote implements types.PrivValidator.
func (g *Guard) SignVote(chainID string, v *cmtproto.Vote) error {
	kind := "prevote"
	if v.Type == cmtproto.PrecommitType {
		kind = "precommit"
	}
	return g.sign(kind, v.Height, v.Round, v.BlockID.Hash, func() error { return g.pv.SignVote(chainID, v) })
}

// SignProposal implements types.PrivValidator.
func (g *Guard) SignProposal(chainID string, p *cmtproto.Proposal) error {
	return g.sign("proposal", p.Height, p.Round, p.BlockID.Hash, func() error { return g.pv.SignProposal(chainID, p) })
}

func (g *Guard) sign(kind string, height int64, round int32, block []byte, do func() error) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed {
		return errClosed
	}
	err := g.allow(height, round)
	if err == nil {
		err = do()
	}
	r := Record{Time: g.now().UTC(), Kind: kind, Height: height, Round: round, Block: fmt.Sprintf("%X", block)}
	if err != nil {
		r.Error = err.Error()
	}
	// A signature that is not in the log must not leave: the caller sends nothing after an error.
	return errors.Join(err, g.record(r))
}

func (g *Guard) allow(height int64, round int32) error {
	now := g.now()
	if !g.requests.AllowN(now, 1) {
		return errRate
	}
	if height < 1 || round < 0 || round > g.limits.MaxRound {
		return fmt.Errorf("height %d, round %d is out of range", height, round)
	}
	last := g.pv.LastSignState.Height
	if last > 0 {
		g.ahead = min(g.ahead, g.limits.HeightBurst) + max(0, now.Sub(g.since).Seconds())*g.limits.HeightsPerSecond
		g.since = now
	}
	if height <= last {
		return nil // FilePV decides
	}
	if jump := float64(height) - float64(last); last > 0 && jump > g.ahead {
		return fmt.Errorf("height %d is too far ahead of the last signed height %d", height, last)
	} else if last > 0 {
		g.ahead -= jump
	} else {
		g.ahead, g.since = g.limits.HeightBurst, now
	}
	return nil
}

// Address of the validator.
func (g *Guard) Address() crypto.Address { return g.key.PubKey().Address() }

// Height of the last signature.
func (g *Guard) Height() int64 {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.pv.LastSignState.Height
}

// Close waits for the signature that is being made. After it nothing is signed.
func (g *Guard) Close() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.closed = true
}

// Handle answers one message of the node. CometBFT's handler ends the process when a message has no vote or a vote of an unknown type.
func Handle(pv cmttypes.PrivValidator, req privvalproto.Message, chainID string) (privvalproto.Message, error) {
	malformed := errors.New("malformed request")
	switch r := req.Sum.(type) {
	case *privvalproto.Message_SignVoteRequest:
		if v := r.SignVoteRequest.GetVote(); v == nil || (v.Type != cmtproto.PrevoteType && v.Type != cmtproto.PrecommitType) {
			return privvalproto.Message{Sum: &privvalproto.Message_SignedVoteResponse{SignedVoteResponse: &privvalproto.SignedVoteResponse{
				Error: &privvalproto.RemoteSignerError{Description: malformed.Error()},
			}}}, malformed
		}
	case *privvalproto.Message_SignProposalRequest:
		if r.SignProposalRequest.GetProposal() == nil {
			return privvalproto.Message{Sum: &privvalproto.Message_SignedProposalResponse{SignedProposalResponse: &privvalproto.SignedProposalResponse{
				Error: &privvalproto.RemoteSignerError{Description: malformed.Error()},
			}}}, malformed
		}
	case *privvalproto.Message_PubKeyRequest:
		if r.PubKeyRequest == nil {
			return privvalproto.Message{}, malformed
		}
	}
	return privval.DefaultValidationRequestHandler(pv, req, chainID)
}

// external makes a Key look like the private key that FilePV expects.
type external struct{ Key }

func (external) Bytes() []byte              { panic("the secret of this key is not available") }
func (external) Equals(crypto.PrivKey) bool { return false }
func (e external) Type() string             { return e.PubKey().Type() }
