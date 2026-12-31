// Command wanger-gateway answers questions about the chain over HTTP and follows submitted transactions. The chain does not
// need it.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/net/netutil"

	"github.com/arazshirafkan/Wanger-blockchain/gateway/internal/api"
	"github.com/arazshirafkan/Wanger-blockchain/gateway/internal/index"
	"github.com/arazshirafkan/Wanger-blockchain/gateway/internal/store"
	"github.com/arazshirafkan/Wanger-blockchain/gateway/internal/track"
	wanger "github.com/arazshirafkan/Wanger-blockchain/sdk/go"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "wanger-gateway:", err)
		os.Exit(1)
	}
}

var errUsage = errors.New(`usage:
  wanger-gateway serve   [flags]        answer requests
  wanger-gateway check   [flags]        does the gateway on this computer serve?
  wanger-gateway add-key [flags] <name> create an API key and print it once
  wanger-gateway revoke-key [flags] <name>`)

func run(args []string) error {
	if len(args) == 0 {
		return errUsage
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	database := flags.String("db", "gateway.db", "SQLite file")
	rate := flags.Float64("rate", 10, "requests per second: for a client without a key, or of the new key")
	listen := flags.String("listen", "127.0.0.1:8080", "address of the API")
	metrics := flags.String("metrics", "127.0.0.1:9464", "address of the metrics; keep it internal")
	chainID := flags.String("chain-id", "wanger-local-1", "the chain")
	rpc := flags.String("rpc", "tcp://127.0.0.1:26657", "CometBFT RPC of a node")
	grpc := flags.String("grpc", "127.0.0.1:9090", "gRPC of the same node")
	grpcTLS := flags.Bool("grpc-tls", false, "the gRPC port uses TLS")
	rest := flags.String("rest", "http://127.0.0.1:1317", "REST interface of the same node")
	proxies := flags.String("trusted-proxies", "", "networks of own proxies that set X-Forwarded-For, such as 10.0.0.0/24, separated by commas")
	origins := flags.String("origins", "", "web pages that may use the API, such as https://wallet.example, separated by commas")
	maxConns := flags.Int("max-connections", 1000, "open connections of all clients")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if args[0] == "check" {
		return api.Healthy(*listen, "/readyz")
	}
	s, err := store.Open(*database)
	if err != nil {
		return err
	}
	defer func() { _ = s.Close() }()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	switch args[0] {
	case "add-key", "revoke-key":
		if flags.NArg() != 1 {
			return errUsage
		}
		if args[0] == "revoke-key" {
			return s.RevokeKey(ctx, flags.Arg(0))
		}
		key, err := s.AddKey(ctx, flags.Arg(0), *rate)
		if err == nil {
			fmt.Println(key)
		}
		return err
	case "serve":
	default:
		return errUsage
	}

	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	var trusted []netip.Prefix
	for _, text := range split(*proxies) {
		p, err := netip.ParsePrefix(text)
		if err != nil {
			return err
		}
		trusted = append(trusted, p)
	}
	client, err := api.Dial(ctx, wanger.Config{ChainID: *chainID, Endpoint: *grpc, Insecure: !*grpcTLS}, log)
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }()
	indexer, err := index.New(ctx, *rpc, *chainID, s, log)
	if err != nil {
		return err
	}
	tracker := &track.Tracker{Store: s, Client: client, Height: indexer.Height.Load, Log: log}
	public, internal, count, err := api.New(api.Options{
		Store: s, Index: indexer, Track: tracker, Client: client, Log: log, NodeURL: *rest, Rate: *rate, Proxies: trusted, Origins: split(*origins),
	})
	if err != nil {
		return err
	}
	var work sync.WaitGroup
	for _, job := range []func(context.Context){indexer.Run, tracker.Run, count} {
		work.Go(func() { job(ctx) })
	}
	defer work.Wait()
	defer stop()

	failed := make(chan error, 2)
	var servers []*http.Server
	for address, handler := range map[string]http.Handler{*listen: public, *metrics: internal} {
		listener, err := net.Listen("tcp", address)
		if err != nil {
			return err
		}
		server := &http.Server{
			Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second,
			IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10, ErrorLog: slog.NewLogLogger(log.Handler(), slog.LevelWarn),
		}
		servers = append(servers, server)
		go func() { failed <- server.Serve(netutil.LimitListener(listener, *maxConns)) }()
	}
	log.Info("serving", "api", *listen, "metrics", *metrics, "chain", *chainID)
	select {
	case err = <-failed:
	case <-ctx.Done():
	}
	last, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, server := range servers {
		err = errors.Join(err, server.Shutdown(last))
	}
	return err
}

func split(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool { return r == ',' || r == ' ' })
}
