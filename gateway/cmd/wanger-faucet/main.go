// Command wanger-faucet gives away test tokens. It runs apart from the gateway, because it holds a key.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/arazshirafkan/Wanger-blockchain/gateway/internal/api"
	"github.com/arazshirafkan/Wanger-blockchain/gateway/internal/faucet"
	wanger "github.com/arazshirafkan/Wanger-blockchain/sdk/go"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "wanger-faucet:", err)
		os.Exit(1)
	}
}

func run() error {
	listen := flag.String("listen", "127.0.0.1:8081", "address")
	chainID := flag.String("chain-id", "wanger-local-1", "a test network")
	grpc := flag.String("grpc", "127.0.0.1:9090", "gRPC of a node")
	words := flag.String("mnemonic-file", "", "file with the recovery phrase of the faucet account, readable by its owner only")
	database := flag.String("db", "faucet.db", "SQLite file")
	amount := flag.Int64("amount", 10_000_000, "uwang for each grant")
	daily := flag.Int64("daily", 10_000_000_000, "uwang for all grants in 24 hours")
	perClient := flag.Int("per-client", 3, "grants for one network address in 24 hours")
	proxies := flag.String("trusted-proxies", "", "networks of own proxies that set X-Forwarded-For")
	origins := flag.String("origins", "", "web pages that may use the faucet, separated by commas")
	check := flag.Bool("check", false, "ask whether the faucet on this computer serves")
	flag.Parse()
	if *check {
		return api.Healthy(*listen, "/healthz")
	}

	info, err := os.Stat(*words)
	if err != nil {
		return err
	}
	if info.Mode().Perm()&0o077 != 0 {
		return errors.New("others can read the recovery phrase: chmod 600")
	}
	phrase, err := os.ReadFile(*words)
	if err != nil {
		return err
	}
	key, err := wanger.KeyFromMnemonic(strings.TrimSpace(string(phrase)), 0)
	if err != nil {
		return err
	}
	var trusted []netip.Prefix
	for _, text := range strings.FieldsFunc(*proxies, func(r rune) bool { return r == ',' }) {
		p, err := netip.ParsePrefix(text)
		if err != nil {
			return err
		}
		trusted = append(trusted, p)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	client, err := api.Dial(ctx, wanger.Config{ChainID: *chainID, Endpoint: *grpc, Insecure: true}, log)
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }()
	f := &faucet.Faucet{
		Client: client, Key: key, Log: log, Amount: *amount, Daily: *daily, PerClient: *perClient,
		ClientOf: func(r *http.Request) string { return api.ClientAddress(r, trusted) },
	}
	if err := f.Open(*database); err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	log.Info("serving", "address", *listen, "account", key.Address(), "chain", *chainID)
	return faucet.Serve(ctx, *listen, f.Handler(strings.FieldsFunc(*origins, func(r rune) bool { return r == ',' })))
}
