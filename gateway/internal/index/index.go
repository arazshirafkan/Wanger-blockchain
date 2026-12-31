// Package index copies blocks from a node into the store.
package index

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync/atomic"
	"time"

	rpchttp "github.com/cometbft/cometbft/rpc/client/http"
	coretypes "github.com/cometbft/cometbft/rpc/core/types"

	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/arazshirafkan/Wanger-blockchain/chain/encoding"
	"github.com/arazshirafkan/Wanger-blockchain/gateway/internal/store"
	wanger "github.com/arazshirafkan/Wanger-blockchain/sdk/go"
)

// ErrOtherHistory stops the indexer: the node and the index disagree about the past. A person must look at it.
var ErrOtherHistory = errors.New("the node has another history than the index")

// Indexer follows one node.
type Indexer struct {
	node  *rpchttp.HTTP
	store *store.Store
	log   *slog.Logger
	// Head is the newest height of the node, Height the newest one of the index.
	Head, Height atomic.Int64
	// broken holds the reason after which the indexer gave up.
	broken atomic.Pointer[error]
}

// New checks that node and database belong to the chain.
func New(ctx context.Context, rpc, chainID string, s *store.Store, log *slog.Logger) (*Indexer, error) {
	node, err := rpchttp.NewWithTimeout(rpc, "/websocket", 10)
	if err != nil {
		return nil, err
	}
	status, err := node.Status(ctx)
	if err != nil {
		return nil, fmt.Errorf("the node does not answer: %w", err)
	}
	if found := status.NodeInfo.Network; found != chainID {
		return nil, fmt.Errorf("the node belongs to %s, not to %s", found, chainID)
	}
	if err := s.BindChain(ctx, chainID); err != nil {
		return nil, err
	}
	x := &Indexer{node: node, store: s, log: log}
	x.Head.Store(status.SyncInfo.LatestBlockHeight)
	return x, nil
}

// Err returns the reason for which the indexer stopped for good.
func (x *Indexer) Err() error {
	if err := x.broken.Load(); err != nil {
		return *err
	}
	return nil
}

// Run copies blocks until ctx ends. It waits and goes on when the node is away.
func (x *Indexer) Run(ctx context.Context) {
	for ctx.Err() == nil {
		behind, err := x.step(ctx)
		if errors.Is(err, ErrOtherHistory) {
			x.log.Error("indexing stopped", "error", err)
			x.broken.Store(&err)
			return
		}
		if err != nil && ctx.Err() == nil {
			x.log.Warn("cannot index", "error", err)
		}
		if err != nil || !behind {
			select {
			case <-ctx.Done():
			case <-time.After(500 * time.Millisecond):
			}
		}
	}
}

// step copies the next block, if there is one.
func (x *Indexer) step(ctx context.Context) (behind bool, err error) {
	last, err := x.store.LastBlock(ctx)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return false, err
	}
	x.Height.Store(last.Height)
	next := last.Height + 1
	if next > x.Head.Load() || last.Height == 0 {
		status, err := x.node.Status(ctx)
		if err != nil {
			return false, err
		}
		head := status.SyncInfo.LatestBlockHeight
		x.Head.Store(head)
		if head < last.Height {
			// A node that is still catching up. If it was rebuilt with another history, the next block will show it.
			return false, fmt.Errorf("the node is at %d, the index at %d", head, last.Height)
		}
		if last.Height == 0 {
			next = max(1, status.SyncInfo.EarliestBlockHeight)
		}
		if next > head {
			return false, nil
		}
	}
	block, err := x.node.Block(ctx, &next)
	if err != nil {
		return false, err
	}
	if block.Block == nil {
		return false, fmt.Errorf("the node has no block %d", next)
	}
	if last.Height > 0 && block.Block.LastBlockID.Hash.String() != last.Hash {
		return false, fmt.Errorf("%w: block %d follows %s, the index has %s", ErrOtherHistory, next, block.Block.LastBlockID.Hash, last.Hash)
	}
	results, err := x.node.BlockResults(ctx, &next)
	if err != nil {
		return false, err
	}
	b, txs, err := convert(block, results)
	if err != nil {
		return false, err
	}
	if err := x.store.AddBlock(ctx, b, txs); err != nil {
		return false, err
	}
	x.Height.Store(next)
	return next < x.Head.Load(), nil
}

func convert(block *coretypes.ResultBlock, results *coretypes.ResultBlockResults) (store.Block, []store.Tx, error) {
	header := block.Block.Header
	b := store.Block{
		Height: header.Height, Hash: block.BlockID.Hash.String(), Time: header.Time.UTC().Format(time.RFC3339Nano),
		Proposer: sdk.ConsAddress(header.ProposerAddress).String(), AppHash: header.AppHash.String(), Txs: int64(len(block.Block.Txs)),
	}
	if len(results.TxsResults) != len(block.Block.Txs) {
		return b, nil, fmt.Errorf("block %d has %d transactions but %d results", header.Height, len(block.Block.Txs), len(results.TxsResults))
	}
	enc := encoding.Default()
	txs := make([]store.Tx, 0, len(block.Block.Txs))
	for i, raw := range block.Block.Txs {
		r := results.TxsResults[i]
		t := store.Tx{
			Hash: wanger.Hash(raw), Height: header.Height, Index: int64(i), Code: r.Code, Codespace: r.Codespace,
			GasWanted: r.GasWanted, GasUsed: r.GasUsed, Messages: "[]", Fee: "0",
		}
		b.GasUsed += r.GasUsed
		if r.Code != 0 {
			t.Log = r.Log
		}
		accounts := map[string]bool{}
		events := sdk.StringifyEvents(r.Events)
		for _, e := range events {
			for _, a := range e.Attributes {
				if strings.HasPrefix(a.Value, sdk.GetConfig().GetBech32AccountAddrPrefix()+"1") {
					if _, err := sdk.AccAddressFromBech32(a.Value); err == nil {
						accounts[a.Value] = true
					}
				}
			}
		}
		// A proposer can put bytes into a block that are no transaction. They get a row without content.
		if decoded, err := enc.TxConfig.TxDecoder()(raw); err != nil {
			t.Log = "not a transaction: " + err.Error()
		} else if tx, ok := decoded.(sdk.FeeTx); ok {
			t.Fee = tx.GetFee().String()
			if memo, ok := decoded.(sdk.TxWithMemo); ok {
				t.Memo = memo.GetMemo()
			}
			accounts[sdk.AccAddress(tx.FeePayer()).String()] = true
			var types, messages []string
			for _, m := range tx.GetMsgs() {
				content, err := enc.Codec.MarshalInterfaceJSON(m)
				if err != nil {
					return b, nil, fmt.Errorf("transaction %s: %w", t.Hash, err)
				}
				types, messages = append(types, sdk.MsgTypeURL(m)), append(messages, string(content))
			}
			t.Types, t.Messages = strings.Join(types, ","), store.RawJSON("["+strings.Join(messages, ",")+"]")
		}
		encoded, err := json.Marshal(events)
		if err != nil {
			return b, nil, err
		}
		t.Events = store.RawJSON(encoded)
		for a := range accounts {
			t.Accounts = append(t.Accounts, a)
		}
		txs = append(txs, t)
	}
	return b, txs, nil
}
