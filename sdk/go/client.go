// Package wanger is the Go SDK of the Wanger network. It talks to the gRPC port of any node.
//
//	client, err := wanger.Dial(ctx, wanger.Config{ChainID: "wanger-local-1", Endpoint: "127.0.0.1:9090", Insecure: true})
//	key, err := wanger.KeyFromMnemonic(words, 0)
//	result, err := client.Send(ctx, key, []sdk.Msg{wanger.Transfer(key.Address(), to, 1_000_000)}, wanger.Options{})
//
// The SDK is in the 0.x series: names can still change.
package wanger

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	abci "github.com/cometbft/cometbft/abci/types"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	sdkmath "cosmossdk.io/math"

	"github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/cosmos-sdk/client/grpc/cmtservice"
	clienttx "github.com/cosmos/cosmos-sdk/client/tx"
	"github.com/cosmos/cosmos-sdk/codec"
	sdk "github.com/cosmos/cosmos-sdk/types"
	grpctypes "github.com/cosmos/cosmos-sdk/types/grpc"
	"github.com/cosmos/cosmos-sdk/types/tx"
	"github.com/cosmos/cosmos-sdk/types/tx/signing"
	authsigning "github.com/cosmos/cosmos-sdk/x/auth/signing"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"

	"github.com/arazshirafkan/Wanger-blockchain/chain/app"
	"github.com/arazshirafkan/Wanger-blockchain/chain/encoding"
	feestypes "github.com/arazshirafkan/Wanger-blockchain/chain/x/fees/types"
)

// Version of this SDK.
const Version = "0.1.0"

// Config selects a network and one of its nodes.
type Config struct {
	ChainID  string
	Endpoint string // host:port of the gRPC server
	Insecure bool   // no TLS; for a node on the same computer
}

// Client is safe for use by several goroutines. Transactions of one account must be sent one after the other.
type Client struct {
	chainID  string
	conn     *grpc.ClientConn
	codec    codec.Codec
	txConfig client.TxConfig
	service  tx.ServiceClient
	nodes    cmtservice.ServiceClient
}

// Dial connects and checks that the node belongs to the chain.
func Dial(ctx context.Context, cfg Config) (*Client, error) {
	transport := credentials.NewTLS(&tls.Config{MinVersion: tls.VersionTLS12})
	if cfg.Insecure {
		transport = insecure.NewCredentials()
	}
	enc := encoding.Default()
	conn, err := grpc.NewClient(cfg.Endpoint, grpc.WithTransportCredentials(transport),
		grpc.WithDefaultCallOptions(grpc.ForceCodec(codec.NewProtoCodec(enc.InterfaceRegistry).GRPCCodec())))
	if err != nil {
		return nil, err
	}
	c := &Client{
		chainID: cfg.ChainID, conn: conn, codec: enc.Codec, txConfig: enc.TxConfig,
		service: tx.NewServiceClient(conn), nodes: cmtservice.NewServiceClient(conn),
	}
	block, err := c.nodes.GetLatestBlock(ctx, &cmtservice.GetLatestBlockRequest{})
	if err == nil && block.SdkBlock.Header.ChainID != cfg.ChainID {
		err = &Error{Code: WrongChain, Message: fmt.Sprintf("the node belongs to %s, not to %s", block.SdkBlock.Header.ChainID, cfg.ChainID)}
	}
	if err != nil {
		_ = conn.Close()
		return nil, unavailable(err)
	}
	return c, nil
}

func unavailable(err error) error {
	if err == nil || CodeOf(err) != "" {
		return err
	}
	return &Error{Code: Unavailable, Message: err.Error(), cause: err}
}

func (c *Client) Close() error { return c.conn.Close() }

// Conn gives access to all queries of the chain, for example stakingtypes.NewQueryClient(client.Conn()).
func (c *Client) Conn() grpc.ClientConnInterface { return c.conn }

func (c *Client) ChainID() string { return c.chainID }

// Height returns the height of the last block and its time.
func (c *Client) Height(ctx context.Context) (int64, time.Time, error) {
	block, err := c.nodes.GetLatestBlock(ctx, &cmtservice.GetLatestBlockRequest{})
	if err != nil {
		return 0, time.Time{}, unavailable(err)
	}
	return block.SdkBlock.Header.Height, block.SdkBlock.Header.Time, nil
}

// Balance returns the free balance in uwang.
func (c *Client) Balance(ctx context.Context, address string) (sdkmath.Int, error) {
	res, err := banktypes.NewQueryClient(c.conn).Balance(ctx, &banktypes.QueryBalanceRequest{Address: address, Denom: app.BaseDenom})
	if err != nil {
		return sdkmath.Int{}, unavailable(err)
	}
	return res.Balance.Amount, nil
}

// Account returns number and sequence. An address that never received anything has no account.
func (c *Client) Account(ctx context.Context, address string) (number, sequence uint64, err error) {
	number, sequence, _, err = c.AccountAt(ctx, address)
	return number, sequence, err
}

// heightOf is the height of the node when it gave an answer, or 0 if the answer does not say.
func heightOf(header metadata.MD) int64 {
	if values := header.Get(grpctypes.GRPCBlockHeightHeader); len(values) == 1 {
		height, _ := strconv.ParseInt(values[0], 10, 64)
		return height
	}
	return 0
}

// AccountAt is Account with the height at which the node answered, or 0 if the answer does not say.
func (c *Client) AccountAt(ctx context.Context, address string) (number, sequence uint64, height int64, err error) {
	var header metadata.MD
	res, err := authtypes.NewQueryClient(c.conn).AccountInfo(ctx, &authtypes.QueryAccountInfoRequest{Address: address}, grpc.Header(&header))
	if status.Code(err) == codes.NotFound {
		return 0, 0, 0, &Error{Code: InsufficientFunds, Message: "the account does not exist yet: send tokens to it first", cause: err}
	}
	if err != nil {
		return 0, 0, 0, unavailable(err)
	}
	return res.Info.AccountNumber, res.Info.Sequence, heightOf(header), nil
}

// MinGasPrice returns the fee floor of the chain in uwang per unit of gas.
func (c *Client) MinGasPrice(ctx context.Context) (sdkmath.LegacyDec, error) {
	res, err := feestypes.NewQueryClient(c.conn).Params(ctx, &feestypes.QueryParamsRequest{})
	if err != nil {
		return sdkmath.LegacyDec{}, unavailable(err)
	}
	return res.Params.MinGasPrice.Amount, nil
}

// Options of a transaction. The zero value is right for most.
type Options struct {
	Memo string // public for ever
	// GasLimit 0: simulate and add 30% and 20,000.
	GasLimit uint64
	// Fee in uwang. 0: the floor of the chain for the gas limit.
	Fee int64
	// MaxFee protects against a surprise. 0: 1 WANG.
	MaxFee int64
	// Lifetime in blocks. 0: 60.
	Lifetime uint64
	// Granter pays the fee, if it gave an allowance.
	Granter string
}

const defaultMaxFee = 1_000_000

// Signed is a transaction that is ready to be sent, now or later. Store it before sending it if the program may crash.
type Signed struct {
	Bytes         []byte
	Hash          string
	Sender        string
	Sequence      uint64
	TimeoutHeight uint64
	SignedHeight  uint64 // the chain was here when it was signed: no earlier block can have it
	Fee           int64
	GasLimit      uint64
}

// Hash returns the hash under which the chain knows a transaction.
func Hash(txBytes []byte) string {
	sum := sha256.Sum256(txBytes)
	return strings.ToUpper(hex.EncodeToString(sum[:]))
}

// Sign builds and signs a transaction but does not send it.
func (c *Client) Sign(ctx context.Context, key Key, msgs []sdk.Msg, o Options) (*Signed, error) {
	return c.signAhead(ctx, key, msgs, o, 0)
}

// signAhead leaves room for transactions that come first.
func (c *Client) signAhead(ctx context.Context, key Key, msgs []sdk.Msg, o Options, before uint64) (*Signed, error) {
	number, sequence, err := c.Account(ctx, key.Address())
	if err != nil {
		return nil, err
	}
	sequence += before
	height, _, err := c.Height(ctx)
	if err != nil {
		return nil, err
	}
	if o.Lifetime == 0 {
		o.Lifetime = 60
	}
	builder := c.txConfig.NewTxBuilder()
	if err := builder.SetMsgs(msgs...); err != nil {
		return nil, &Error{Code: InvalidTransaction, Message: err.Error(), cause: err}
	}
	builder.SetMemo(o.Memo)
	builder.SetTimeoutHeight(uint64(height) + o.Lifetime)
	if o.Granter != "" {
		granter, err := sdk.AccAddressFromBech32(o.Granter)
		if err != nil {
			return nil, &Error{Code: InvalidTransaction, Message: "granter: " + err.Error(), cause: err}
		}
		builder.SetFeeGranter(granter)
	}
	placeholder := signing.SignatureV2{
		PubKey: key.private.PubKey(), Sequence: sequence, Data: &signing.SingleSignatureData{SignMode: signing.SignMode_SIGN_MODE_DIRECT},
	}
	if err := builder.SetSignatures(placeholder); err != nil {
		return nil, err
	}

	if o.GasLimit == 0 {
		raw, err := c.txConfig.TxEncoder()(builder.GetTx())
		if err != nil {
			return nil, err
		}
		res, err := c.service.Simulate(ctx, &tx.SimulateRequest{TxBytes: raw})
		if err != nil {
			return nil, simulationError(err)
		}
		o.GasLimit = res.GasInfo.GasUsed*13/10 + 20_000
	}
	if o.Fee == 0 {
		price, err := c.MinGasPrice(ctx)
		if err != nil {
			return nil, err
		}
		o.Fee = price.MulInt(sdkmath.NewIntFromUint64(o.GasLimit)).Ceil().TruncateInt64()
	}
	if o.MaxFee == 0 {
		o.MaxFee = defaultMaxFee
	}
	if o.Fee > o.MaxFee {
		return nil, &Error{Code: FeeTooHigh, Message: fmt.Sprintf("the fee of %d uwang is above the limit of %d", o.Fee, o.MaxFee)}
	}
	builder.SetGasLimit(o.GasLimit)
	builder.SetFeeAmount(sdk.NewCoins(sdk.NewInt64Coin(app.BaseDenom, o.Fee)))

	signature, err := clienttx.SignWithPrivKey(ctx, signing.SignMode_SIGN_MODE_DIRECT, authsigning.SignerData{
		Address: key.Address(), ChainID: c.chainID, AccountNumber: number, Sequence: sequence, PubKey: key.private.PubKey(),
	}, builder, key.private, c.txConfig, sequence)
	if err != nil {
		return nil, err
	}
	if err := builder.SetSignatures(signature); err != nil {
		return nil, err
	}
	raw, err := c.txConfig.TxEncoder()(builder.GetTx())
	if err != nil {
		return nil, err
	}
	return &Signed{
		Bytes: raw, Hash: Hash(raw), Sender: key.Address(), Sequence: sequence,
		TimeoutHeight: uint64(height) + o.Lifetime, SignedHeight: uint64(height), Fee: o.Fee, GasLimit: o.GasLimit,
	}, nil
}

// simulationError keeps the reason that the chain gave.
func simulationError(err error) error {
	text := err.Error()
	switch {
	case status.Code(err) == codes.Unavailable || status.Code(err) == codes.DeadlineExceeded:
		return unavailable(err)
	case strings.Contains(text, "insufficient funds"):
		return &Error{Code: InsufficientFunds, Message: text, cause: err}
	}
	return &Error{Code: InvalidTransaction, Message: text, cause: err}
}

// Result is a transaction in a block.
type Result struct {
	Hash    string
	Height  int64
	GasUsed int64
	Events  []sdk.StringEvent
	Log     string
}

// Submit sends the transaction once. No error means that a node accepted it, not that it is in a block.
func (c *Client) Submit(ctx context.Context, s *Signed) error {
	res, err := c.service.BroadcastTx(ctx, &tx.BroadcastTxRequest{TxBytes: s.Bytes, Mode: tx.BroadcastMode_BROADCAST_MODE_SYNC})
	if err != nil {
		if strings.Contains(err.Error(), "mempool is full") {
			return &Error{Code: MempoolFull, Message: "the node is overloaded", Hash: s.Hash, cause: err}
		}
		return &Error{Code: Unavailable, Message: err.Error(), Hash: s.Hash, cause: err}
	}
	r := res.TxResponse
	if r.Code == 0 || (r.Codespace == "sdk" && r.Code == alreadyInMempool) {
		return nil
	}
	return &Error{Code: Classify(r.Codespace, r.Code), Message: r.RawLog, Hash: s.Hash}
}

// Lookup returns the result of a transaction, or nil if the node knows no block with it.
func (c *Client) Lookup(ctx context.Context, hash string) (*Result, error) {
	result, _, err := c.lookupAt(ctx, hash)
	return result, err
}

// charged tells whether a transaction used its sequence and paid its fee. A block can also have one that was refused before that,
// for example because the one before it was lost. That one did nothing, and a later block can still execute the same bytes.
func charged(events []abci.Event) bool {
	return slices.ContainsFunc(events, func(e abci.Event) bool {
		return e.Type == sdk.EventTypeTx && slices.ContainsFunc(e.Attributes, func(a abci.EventAttribute) bool {
			return a.Key == sdk.AttributeKeyAccountSequence
		})
	})
}

func (c *Client) lookupAt(ctx context.Context, hash string) (*Result, int64, error) {
	var header metadata.MD
	res, err := c.service.GetTx(ctx, &tx.GetTxRequest{Hash: hash}, grpc.Header(&header))
	if status.Code(err) == codes.NotFound {
		return nil, heightOf(header), nil
	}
	if err != nil {
		return nil, 0, unavailable(err)
	}
	r := res.TxResponse
	if r.Code != 0 && !charged(r.Events) {
		return nil, heightOf(header), nil
	}
	result := &Result{Hash: r.TxHash, Height: r.Height, GasUsed: r.GasUsed, Log: r.RawLog, Events: sdk.StringifyEvents(r.Events)}
	if r.Code != 0 {
		return result, heightOf(header), &Error{Code: Failed, Message: r.RawLog, Hash: r.TxHash}
	}
	return result, heightOf(header), nil
}

// indexLag is how far a node must be ahead of a block before "not found" means that the block does not have a transaction: a node
// indexes a block while it already works on the next one.
const indexLag = 2

// Wait follows a submitted transaction to its end and sends the same bytes again while it is in no block.
// It gives up when ctx ends, with the code Uncertain.
//
// Expired and Replaced allow the caller to pay again, so they need proof: the node that does not find the transaction must have
// all blocks since it was signed and be past every block that could have it.
func (c *Client) Wait(ctx context.Context, s *Signed) (*Result, error) {
	// Each round is one small question. When a network is overloaded, thousands wait at once, and they must not make it worse.
	const slowest = 5 * time.Second
	poll, pause := 500*time.Millisecond, 2*time.Second
	next := time.Now().Add(pause) // look at the account and send again
	var usedAt int64              // the node had the sequence in use at this height
	for {
		result, at, err := c.lookupAt(ctx, s.Hash)
		if result != nil {
			return result, err
		}
		if err == nil && at == 0 { // the node does not say its height: ask, and look once more, because it may have a new block now
			if at, _, err = c.Height(ctx); err == nil {
				if result, _, err = c.lookupAt(ctx, s.Hash); result != nil {
					return result, err
				}
			}
		}
		if err == nil {
			if end := c.end(ctx, s, at, usedAt); end != nil {
				return nil, end
			}
			if usedAt == 0 && time.Now().After(next) {
				_, sequence, height, err := c.AccountAt(ctx, s.Sender)
				switch {
				case err != nil: // the next round asks again
				case sequence > s.Sequence:
					usedAt = max(height, at)
				default:
					if s.TimeoutHeight == 0 || uint64(at) < s.TimeoutHeight {
						_ = c.Submit(ctx, s) // the block decides, not this answer
					}
					pause = min(2*pause, time.Minute)
					next = time.Now().Add(pause)
				}
			}
		}
		select {
		case <-ctx.Done():
			return nil, &Error{
				Code: Uncertain, Message: fmt.Sprintf("it can still be committed until height %d", s.TimeoutHeight), Hash: s.Hash, cause: ctx.Err(),
			}
		case <-time.After(poll):
			poll = min(poll*5/4, slowest)
		}
	}
}

// end returns an error when the transaction, which a node at this height does not have, can never be committed.
func (c *Client) end(ctx context.Context, s *Signed, at, usedAt int64) error {
	var end *Error
	switch {
	case usedAt > 0 && at >= usedAt+indexLag:
		end = &Error{Code: Replaced, Message: "another transaction used its sequence", Hash: s.Hash}
	case s.TimeoutHeight > 0 && at >= int64(s.TimeoutHeight)+indexLag:
		end = &Error{Code: Expired, Message: fmt.Sprintf("in no block up to height %d", s.TimeoutHeight), Hash: s.Hash}
	}
	if end == nil {
		return nil
	}
	// A node that began with a snapshot does not know the blocks before it.
	if _, err := c.nodes.GetBlockByHeight(ctx, &cmtservice.GetBlockByHeightRequest{Height: int64(max(s.SignedHeight, 1))}); err != nil {
		return nil //nolint:nilerr // no proof: it stays uncertain
	}
	return end
}

// Send signs, submits and waits. After an error with the code Uncertain, call Wait or Lookup with the hash; do not send again.
func (c *Client) Send(ctx context.Context, key Key, msgs []sdk.Msg, o Options) (*Result, error) {
	signed, err := c.Sign(ctx, key, msgs, o)
	if err != nil {
		return nil, err
	}
	if err := c.Submit(ctx, signed); err != nil && CodeOf(err) != MempoolFull && CodeOf(err) != Unavailable {
		return nil, err
	}
	return c.Wait(ctx, signed)
}
