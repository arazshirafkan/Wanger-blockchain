// Package track follows transactions from their submission to their end, as docs/architecture/TRANSACTION_LIFECYCLE.md says.
package track

import (
	"context"
	"errors"
	"log/slog"
	"time"

	sdk "github.com/cosmos/cosmos-sdk/types"
	authsigning "github.com/cosmos/cosmos-sdk/x/auth/signing"

	"github.com/arazshirafkan/Wanger-blockchain/chain/encoding"
	"github.com/arazshirafkan/Wanger-blockchain/gateway/internal/store"
	wanger "github.com/arazshirafkan/Wanger-blockchain/sdk/go"
)

const (
	maxLifetime = 10_000 // blocks
	maxOpen     = 10_000 // transactions
	batch       = 100
	keep        = 7 * 24 * time.Hour
)

// Tracker submits transactions and looks after them.
type Tracker struct {
	Store  *store.Store
	Client *wanger.Client
	// Height is the newest block of the index.
	Height func() int64
	Log    *slog.Logger
}

func invalid(message string) error {
	return &wanger.Error{Code: wanger.InvalidTransaction, Message: message}
}

// Submit stores the transaction, then sends it. After an error with a code other than wanger.Unavailable it was not accepted.
func (t *Tracker) Submit(ctx context.Context, raw []byte, client, idempotencyKey string) (store.Submission, error) {
	decoded, err := encoding.Default().TxConfig.TxDecoder()(raw)
	if err != nil {
		return store.Submission{}, invalid("the bytes are no transaction")
	}
	tx, ok := decoded.(authsigning.Tx)
	if !ok {
		return store.Submission{}, invalid("the transaction is not supported")
	}
	signatures, err := tx.GetSignaturesV2()
	if err != nil || len(signatures) == 0 {
		return store.Submission{}, invalid("the transaction is not signed")
	}
	timeout, height := tx.GetTimeoutHeight(), uint64(t.Height())
	if timeout == 0 || timeout > height+maxLifetime {
		return store.Submission{}, invalid("the transaction needs a timeout height at most 10000 blocks ahead: without it nobody could say that it will never be committed")
	}
	signers, err := tx.GetSigners()
	if err != nil || len(signers) == 0 {
		return store.Submission{}, invalid("the transaction has no signer")
	}
	sub := store.Submission{
		Hash: wanger.Hash(raw), Raw: raw, Sender: sdk.AccAddress(signers[0]).String(), Sequence: signatures[0].Sequence, TimeoutHeight: int64(timeout),
	}
	ctx = context.WithoutCancel(ctx) // from here on the client may leave
	fresh, err := t.Store.AddSubmission(ctx, sub, client, idempotencyKey, maxOpen)
	if err != nil {
		return sub, err
	}
	if fresh {
		if err := t.send(ctx, sub); err != nil {
			return sub, err
		}
	}
	return t.Store.Submission(ctx, sub.Hash)
}

// send gives the transaction to the node. It returns an error only when the node refused it.
func (t *Tracker) send(ctx context.Context, sub store.Submission) error {
	short, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	err := t.Client.Submit(short, &wanger.Signed{Bytes: sub.Raw, Hash: sub.Hash})
	code := wanger.CodeOf(err)
	if code == "" || code == wanger.Unavailable || code == wanger.MempoolFull {
		return nil // stays open: it is sent again
	}
	if sub.Attempts > 0 {
		// Other nodes may still have it from the first time, so a refusal now is not its end.
		t.Log.Info("a repeated transaction was refused", "hash", sub.Hash, "error", err)
		return nil
	}
	var e *wanger.Error
	errors.As(err, &e)
	return errors.Join(err, t.Store.CloseSubmission(ctx, sub.Hash, "rejected", string(code), e.Message))
}

// Run looks at open transactions until ctx ends.
func (t *Tracker) Run(ctx context.Context) {
	lastClean := time.Time{}
	for ctx.Err() == nil {
		due, err := t.Store.DueSubmissions(ctx, batch)
		for _, sub := range due {
			err = errors.Join(err, t.check(ctx, sub))
		}
		if time.Since(lastClean) > time.Hour {
			err = errors.Join(err, t.Store.Forget(ctx, time.Now().Add(-keep)))
			lastClean = time.Now()
		}
		if err != nil && ctx.Err() == nil {
			t.Log.Warn("cannot follow transactions", "error", err)
		}
		if err == nil && len(due) == batch {
			continue // there are more
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}

// closeIfDone writes the end of a transaction that a block has executed.
func (t *Tracker) closeIfDone(ctx context.Context, hash string) (bool, error) {
	found, err := t.Store.Tx(ctx, hash)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return false, nil
	case err != nil || !found.Done():
		return false, err
	case found.Code == 0:
		return true, t.Store.CloseSubmission(ctx, hash, "committed", "", "")
	}
	return true, t.Store.CloseSubmission(ctx, hash, "failed", "failed", found.Log)
}

func (t *Tracker) check(ctx context.Context, sub store.Submission) error {
	height := t.Height() // before looking into the index
	if closed, err := t.closeIfDone(ctx, sub.Hash); closed || err != nil {
		return err
	}
	if height > sub.TimeoutHeight {
		return t.Store.CloseSubmission(ctx, sub.Hash, "expired", "expired", "the chain passed its timeout height without it")
	}
	short, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_, sequence, seenAt, err := t.Client.AccountAt(short, sub.Sender)
	head, _, headErr := t.Client.Height(short) // after the sequence: all blocks that changed it are up to here
	if err = errors.Join(headErr, err); err != nil {
		return errors.Join(err, t.Store.PostponeSubmission(ctx, sub.Hash, 5*time.Second, false))
	}
	if sequence > sub.Sequence {
		// Something used the sequence. It was another transaction only if the index has all these blocks and not this one.
		if t.Height() >= max(head, seenAt) {
			if closed, err := t.closeIfDone(ctx, sub.Hash); closed || err != nil {
				return err
			}
			return t.Store.CloseSubmission(ctx, sub.Hash, "replaced", "replaced", "another transaction used its sequence")
		}
		return t.Store.PostponeSubmission(ctx, sub.Hash, time.Second, false)
	}
	// It is in no block, or in one that refused it before it cost anything: its sequence is free, so it can still be executed.
	sub.Attempts++
	if err := t.send(ctx, sub); err != nil {
		return err
	}
	return t.Store.PostponeSubmission(ctx, sub.Hash, min(time.Minute, 5*time.Second<<min(sub.Attempts, 4)), true)
}
