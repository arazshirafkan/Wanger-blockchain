package wanger

import (
	"context"
	"net"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/cosmos/cosmos-sdk/client/grpc/cmtservice"
	"github.com/cosmos/cosmos-sdk/codec"
	sdk "github.com/cosmos/cosmos-sdk/types"
	grpctypes "github.com/cosmos/cosmos-sdk/types/grpc"
	"github.com/cosmos/cosmos-sdk/types/tx"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"

	"github.com/arazshirafkan/Wanger-blockchain/chain/encoding"
)

const never = int64(1e9)

type (
	unusedBlocks = cmtservice.UnimplementedServiceServer
	unusedTxs    = tx.UnimplementedServiceServer
)

// fakeNode is slow, new, or loses transactions. Its height grows by one with each question for the transaction.
type fakeNode struct {
	unusedBlocks
	unusedTxs
	authtypes.UnimplementedQueryServer
	lock                                                                 sync.Mutex
	height, firstBlock, sequenceFrom, committedAt, refusedAt, growsUntil int64
	indexAfter                                                           int
	silent                                                               bool // about its height
	submitted                                                            []string
}

func (n *fakeNode) sayHeight(ctx context.Context) {
	if !n.silent {
		_ = grpc.SetHeader(ctx, metadata.Pairs(grpctypes.GRPCBlockHeightHeader, strconv.FormatInt(n.height, 10)))
	}
}

func (n *fakeNode) GetLatestBlock(context.Context, *cmtservice.GetLatestBlockRequest) (*cmtservice.GetLatestBlockResponse, error) {
	n.lock.Lock()
	defer n.lock.Unlock()
	return &cmtservice.GetLatestBlockResponse{SdkBlock: &cmtservice.Block{Header: cmtservice.Header{Height: n.height, ChainID: "c"}}}, nil
}

func (n *fakeNode) GetBlockByHeight(_ context.Context, r *cmtservice.GetBlockByHeightRequest) (*cmtservice.GetBlockByHeightResponse, error) {
	if r.Height < n.firstBlock {
		return nil, status.Error(codes.InvalidArgument, "not available")
	}
	return &cmtservice.GetBlockByHeightResponse{}, nil
}

func (n *fakeNode) AccountInfo(ctx context.Context, _ *authtypes.QueryAccountInfoRequest) (*authtypes.QueryAccountInfoResponse, error) {
	n.lock.Lock()
	defer n.lock.Unlock()
	n.sayHeight(ctx)
	account := &authtypes.BaseAccount{Sequence: 7}
	if n.height >= n.sequenceFrom {
		account.Sequence++
	}
	return &authtypes.QueryAccountInfoResponse{Info: account}, nil
}

func (n *fakeNode) BroadcastTx(_ context.Context, r *tx.BroadcastTxRequest) (*tx.BroadcastTxResponse, error) {
	n.lock.Lock()
	defer n.lock.Unlock()
	n.submitted = append(n.submitted, string(r.TxBytes))
	return &tx.BroadcastTxResponse{TxResponse: &sdk.TxResponse{}}, nil
}

func (n *fakeNode) GetTx(ctx context.Context, _ *tx.GetTxRequest) (*tx.GetTxResponse, error) {
	n.lock.Lock()
	defer n.lock.Unlock()
	n.height = min(n.height+1, n.growsUntil)
	n.sayHeight(ctx)
	if n.refusedAt <= n.height && n.height < n.committedAt { // without events: it did not use its sequence
		return &tx.GetTxResponse{TxResponse: &sdk.TxResponse{Height: 11, Code: 32}}, nil
	}
	if n.height >= n.committedAt {
		if n.indexAfter--; n.indexAfter < 0 {
			return &tx.GetTxResponse{TxResponse: &sdk.TxResponse{Height: n.committedAt}}, nil
		}
	}
	return nil, status.Error(codes.NotFound, "tx not found")
}

func TestWait(t *testing.T) {
	for name, tc := range map[string]struct {
		node      *fakeNode
		wait      time.Duration
		want      Code
		submitted int
	}{
		// The transaction itself used the sequence, but the node takes long to write its index and stays at this block.
		"a slow index is not the end": {
			node: &fakeNode{committedAt: 13, sequenceFrom: 13, growsUntil: 13, indexAfter: 6}, wait: 20 * time.Second,
		},
		"a slow index of a node that does not say its height": {
			node: &fakeNode{committedAt: 13, sequenceFrom: 13, growsUntil: 13, indexAfter: 6, silent: true}, wait: 20 * time.Second,
		},
		"another transaction used the sequence":              {node: &fakeNode{sequenceFrom: 12}, wait: 20 * time.Second, want: Replaced},
		"a block refuses it, a later one does not":           {node: &fakeNode{refusedAt: 11, committedAt: 14, sequenceFrom: 14}, wait: 20 * time.Second},
		"a block refuses it, then another uses the sequence": {node: &fakeNode{refusedAt: 11, sequenceFrom: 14}, wait: 20 * time.Second, want: Replaced},
		"the timeout height is past":                         {node: &fakeNode{height: 17}, wait: 20 * time.Second, want: Expired},
		"a new node cannot say replaced":                     {node: &fakeNode{height: 18, firstBlock: 15, sequenceFrom: 12}, wait: 4 * time.Second, want: Uncertain},
		"a new node cannot say expired":                      {node: &fakeNode{height: 18, firstBlock: 15}, wait: 4 * time.Second, want: Uncertain},
		"the same bytes are sent again":                      {node: &fakeNode{growsUntil: 15}, wait: 8 * time.Second, want: Uncertain, submitted: 2},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			n := tc.node
			for _, value := range []*int64{&n.sequenceFrom, &n.committedAt, &n.refusedAt, &n.growsUntil} {
				if *value == 0 {
					*value = never
				}
			}
			n.height = max(n.height, 10)
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			require.NoError(t, err)
			server := grpc.NewServer(grpc.ForceServerCodec(codec.NewProtoCodec(encoding.Default().InterfaceRegistry).GRPCCodec()))
			cmtservice.RegisterServiceServer(server, n)
			tx.RegisterServiceServer(server, n)
			authtypes.RegisterQueryServer(server, n)
			go func() { _ = server.Serve(listener) }()
			t.Cleanup(server.Stop)
			c, err := Dial(t.Context(), Config{ChainID: "c", Endpoint: listener.Addr().String(), Insecure: true})
			require.NoError(t, err)
			t.Cleanup(func() { _ = c.Close() })

			ctx, cancel := context.WithTimeout(t.Context(), tc.wait)
			defer cancel()
			_, err = c.Wait(ctx, &Signed{Bytes: []byte("bytes"), Hash: Hash([]byte("bytes")), Sender: "s", Sequence: 7, TimeoutHeight: 20, SignedHeight: 10})
			require.Equal(t, tc.want, CodeOf(err), "%v", err)
			require.Len(t, n.submitted, tc.submitted)
			for _, raw := range n.submitted {
				require.Equal(t, "bytes", raw)
			}
		})
	}
}
