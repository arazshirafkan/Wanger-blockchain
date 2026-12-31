// Command wanger-signer holds the consensus key of a validator in a process of
// its own, away from the node that is connected to the network.
//
// It connects parts of CometBFT: privval.FilePV signs and prevents double
// signing, privval.SignerServer speaks the protocol, and libp2p Noise
// authenticates both sides. Package signer limits what the node can ask for. The key is a file, not a hardware module.
// docs/security/REMOTE_SIGNER.md describes the setup and its limits.
package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/cometbft/cometbft/libs/log"
	cmtos "github.com/cometbft/cometbft/libs/os"
	"github.com/cometbft/cometbft/lp2p"
	"github.com/cometbft/cometbft/p2p"
	"github.com/cometbft/cometbft/privval"
	privvalproto "github.com/cometbft/cometbft/proto/tendermint/privval"
	cmttypes "github.com/cometbft/cometbft/types"
	"github.com/libp2p/go-libp2p/core/peer"
	libp2pnoise "github.com/libp2p/go-libp2p/p2p/security/noise"
	"github.com/spf13/cobra"

	"github.com/arazshirafkan/Wanger-blockchain/chain/networks"
	"github.com/arazshirafkan/Wanger-blockchain/chain/signer"
)

const dialTimeout = 3 * time.Second

type files struct{ identity, key, state, lock, audit string }

func in(home string) files {
	return files{
		identity: filepath.Join(home, "signer_identity.json"),
		key:      filepath.Join(home, "priv_validator_key.json"),
		state:    filepath.Join(home, "priv_validator_state.json"),
		lock:     filepath.Join(home, "signer.lock"),
		audit:    filepath.Join(home, "audit.jsonl"),
	}
}

func main() {
	if err := newRootCmd().Execute(); err != nil {
		os.Exit(1)
	}
}

func newRootCmd() *cobra.Command {
	var home string
	root := &cobra.Command{Use: "wanger-signer", Short: "Remote signer for test networks", SilenceUsage: true}
	root.PersistentFlags().StringVar(&home, "home", "", "directory of the keys and the signing state")
	_ = root.MarkPersistentFlagRequired("home")

	root.AddCommand(&cobra.Command{
		Use:   "init",
		Short: "Create the identity of this signer, and a consensus key unless one was copied here",
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, _ []string) error { return initHome(cmd, home) },
	}, &cobra.Command{
		Use:   "id [node_key.json]",
		Short: "Print the peer id of this signer, or the one of a node",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path := in(home).identity
			if len(args) == 1 {
				path = args[0]
			}
			id, err := peerID(path)
			if err == nil {
				cmd.Println(id)
			}
			return err
		},
	})

	root.AddCommand(&cobra.Command{
		Use:   "pubkey",
		Short: "Print the public consensus key, as \"wangerd genesis gentx --pubkey\" wants it",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if _, err := os.Stat(in(home).key); err != nil {
				return err
			}
			key := privval.LoadFilePVEmptyState(in(home).key, "").Key.PubKey
			cmd.Printf("{\"@type\":\"/cosmos.crypto.ed25519.PubKey\",\"key\":%q}\n", base64.StdEncoding.EncodeToString(key.Bytes()))
			return nil
		},
	})

	var node, idFile, chainID, metrics string
	start := &cobra.Command{
		Use:   "start",
		Short: "Connect to the node and sign for it",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			if idFile != "" {
				id, err := os.ReadFile(idFile) // #nosec G304 -- the operator names the file
				if err != nil {
					return err
				}
				node = "noise://" + strings.TrimSpace(string(id)) + "@" + node
			}
			return run(home, node, chainID, metrics)
		},
	}
	start.Flags().StringVar(&node, "node", "", "node to sign for: noise://<peer id of the node>@<ip>:<port>")
	start.Flags().StringVar(&idFile, "node-id-file", "", "file with the peer id of the node; --node is then only <ip>:<port>")
	start.Flags().StringVar(&chainID, "chain-id", "", "the only chain to sign for")
	start.Flags().StringVar(&metrics, "metrics", "", "address of the metrics such as 127.0.0.1:9470; keep it internal")
	_ = start.MarkFlagRequired("node")
	_ = start.MarkFlagRequired("chain-id")
	root.AddCommand(start)
	root.SetOut(os.Stdout)
	return root
}

func initHome(cmd *cobra.Command, home string) error {
	if err := os.MkdirAll(home, 0o700); err != nil {
		return err
	}
	f := in(home)
	if _, err := p2p.LoadOrGenNodeKey(f.identity); err != nil {
		return err
	}
	// Half of a pair is an accident. A key without its state could sign twice.
	if key, state := cmtos.FileExists(f.key), cmtos.FileExists(f.state); key != state {
		return fmt.Errorf("found only one of %s and %s: copy both from the validator", f.key, f.state)
	} else if !key {
		privval.GenFilePV(f.key, f.state).Save()
	}
	id, err := peerID(f.identity)
	if err == nil {
		cmd.Println(id)
	}
	return err
}

func peerID(path string) (peer.ID, error) {
	key, err := p2p.LoadNodeKey(path)
	if err != nil {
		return "", err
	}
	return lp2p.IDFromPrivateKey(key.PrivKey)
}

// knownChain refuses every chain without a profile. There is none for mainnet.
func knownChain(chainID string) error {
	for _, name := range networks.Names() {
		if p, err := networks.Get(name); err == nil && p.ChainID == chainID {
			return nil
		}
	}
	return fmt.Errorf("chain id %q is not a Wanger test network", chainID)
}

func run(home, node, chainID, metrics string) error {
	if err := knownChain(chainID); err != nil {
		return err
	}
	f := in(home)
	for _, path := range []string{f.identity, f.key} {
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		if info.Mode().Perm()&0o077 != 0 {
			return fmt.Errorf("%s can be read by other users: chmod 600 it", path)
		}
	}
	lock, err := os.OpenFile(f.lock, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = lock.Close() }()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return fmt.Errorf("another signer uses %s: %w", home, err)
	}

	dial, err := noiseDialer(f.identity, node)
	if err != nil {
		return err
	}
	if !cmtos.FileExists(f.state) {
		return errors.New("the signing state is missing: restore it, never start without it")
	}
	validator, audit, err := load(f)
	if err != nil {
		return err
	}
	defer func() { _ = audit.Close() }()

	logger := log.NewTMLogger(log.NewSyncWriter(os.Stdout)).With("module", "signer")
	watch := newWatch(validator)
	// With a limit, CometBFT's server would end its loop after some failed
	// attempts and leave a process that looks alive but does not sign.
	endpoint := privval.NewSignerDialerEndpoint(logger, dial(logger),
		privval.SignerDialerEndpointConnRetries(math.MaxInt), privval.SignerDialerEndpointRetryWaitInterval(500*time.Millisecond))
	server := privval.NewSignerServer(endpoint, chainID, watch)
	server.SetRequestHandler(func(pv cmttypes.PrivValidator, req privvalproto.Message, chainID string) (privvalproto.Message, error) {
		watch.request.SetToCurrentTime()
		return signer.Handle(pv, req, chainID)
	})
	failed := make(chan error, 1)
	if metrics != "" {
		listener, err := net.Listen("tcp", metrics)
		if err != nil {
			return err
		}
		web := &http.Server{Handler: watch.handler(), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second}
		defer func() { _ = web.Close() }()
		go func() { failed <- web.Serve(listener) }()
	}
	if err := server.Start(); err != nil {
		return err
	}
	logger.Info("signer started", "validator", validator.Address(), "height", validator.Height(), "node", node)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	select {
	case <-ctx.Done():
	case err = <-failed:
	}
	validator.Close() // waits for a signature that is being made
	logger.Info("signer stopped", "height", validator.Height())
	return errors.Join(err, server.Stop())
}

// load opens the key, the signing state and the audit log.
func load(f files) (*signer.Guard, *signer.Audit, error) {
	info, err := os.Stat(f.state)
	if err != nil {
		return nil, nil, err
	}
	pv := privval.LoadFilePV(f.key, f.state)
	audit, err := signer.OpenAudit(f.audit)
	if err != nil {
		return nil, nil, err
	}
	return signer.New(pv.Key.PrivKey, pv.LastSignState, f.state, info.ModTime(), signer.DefaultLimits, audit.Write), audit, nil
}

// noiseDialer connects to exactly one node: the handshake fails if the other side does not hold the key of that peer id.
func noiseDialer(identity, address string) (func(log.Logger) privval.SocketDialer, error) {
	id, hostport, err := privval.ParseNoiseAddr(address)
	if err != nil {
		return nil, err
	}
	own, err := p2p.LoadNodeKey(identity)
	if err != nil {
		return nil, err
	}
	key, err := lp2p.PrivateKeyFromCosmosKey(own.PrivKey)
	if err != nil {
		return nil, err
	}
	transport, err := libp2pnoise.New(libp2pnoise.ID, key, nil)
	if err != nil {
		return nil, err
	}
	return func(logger log.Logger) privval.SocketDialer {
		return func() (net.Conn, error) {
			ctx, cancel := context.WithTimeout(context.Background(), dialTimeout)
			defer cancel()
			raw, err := (&net.Dialer{}).DialContext(ctx, "tcp", hostport)
			if err != nil {
				return nil, err
			}
			conn, err := transport.SecureOutbound(ctx, raw, id)
			if err != nil {
				_ = raw.Close()
				logger.Error("the node is not the expected one or refused this signer", "err", err)
				return nil, err
			}
			logger.Info("connected", "node", id)
			return &connection{conn}, nil
		}
	}, nil
}

// connection reports every error as a timeout, because CometBFT v0.40.1 gives up
// a connection, and dials again, only after a timeout. After any other error,
// such as the end of the stream when the node crashes, its signer would read
// from the dead connection for ever.
type connection struct{ net.Conn }

type lostError struct{ error }

func (lostError) Timeout() bool   { return true }
func (e lostError) Unwrap() error { return e.error }

func (c *connection) Read(b []byte) (int, error) {
	n, err := c.Conn.Read(b)
	return n, lost(err)
}

func (c *connection) Write(b []byte) (int, error) {
	n, err := c.Conn.Write(b)
	return n, lost(err)
}

func lost(err error) error {
	if err == nil {
		return nil
	}
	return lostError{err}
}
