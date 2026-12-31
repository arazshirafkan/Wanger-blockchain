// Package faucet gives test tokens to whoever asks, within limits. Test tokens have no value.
package faucet

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/arazshirafkan/Wanger-blockchain/gateway/internal/store"
	wanger "github.com/arazshirafkan/Wanger-blockchain/sdk/go"
)

var steps = []string{`CREATE TABLE grants (
	id INTEGER PRIMARY KEY, address TEXT NOT NULL, client TEXT NOT NULL, amount INTEGER NOT NULL, hash TEXT NOT NULL DEFAULT '', time INTEGER NOT NULL
) STRICT;
CREATE INDEX grants_time ON grants (time);`}

// Faucet pays from one account.
type Faucet struct {
	Client *wanger.Client
	Key    wanger.Key
	Log    *slog.Logger
	// Amount of one grant and of all grants in a day, in uwang.
	Amount, Daily int64
	// PerClient is the number of grants for one network address in a day. An account gets one.
	PerClient int
	// ClientOf returns the network address of a request.
	ClientOf func(*http.Request) string

	db *sql.DB
	mu sync.Mutex // one payment at a time: they share an account
}

// Open prepares the file with the past grants.
func (f *Faucet) Open(path string) error {
	id := f.Client.ChainID()
	if !strings.HasPrefix(id, "wanger-local-") && !strings.HasPrefix(id, "wanger-integration-") && !strings.HasPrefix(id, "wanger-testnet-") {
		return fmt.Errorf("a faucet is for test networks only, not for %s", id)
	}
	db, err := store.OpenDB(path)
	if err != nil {
		return err
	}
	if err := store.Migrate(db, steps); err != nil {
		return errors.Join(err, db.Close())
	}
	f.db = db
	return nil
}

func (f *Faucet) Close() error { return f.db.Close() }

type refusal struct {
	status        int
	code, message string
}

func (r *refusal) Error() string { return r.code + ": " + r.message }

const day = 24 * time.Hour

// reserve writes the grant before it is paid, so that a crash or a slow answer cannot lead to a second payment.
func (f *Faucet) reserve(ctx context.Context, address, client string) (int64, error) {
	tx, err := f.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	since := time.Now().Add(-day).Unix()
	var account, network, total int64
	err = tx.QueryRowContext(ctx, `SELECT coalesce(sum(address = ?), 0), coalesce(sum(client = ?), 0), coalesce(sum(amount), 0) FROM grants WHERE time > ?`,
		address, client, since).Scan(&account, &network, &total)
	switch {
	case err != nil:
		return 0, err
	case account > 0:
		return 0, &refusal{http.StatusTooManyRequests, "rate_limited", "this account got test tokens in the last 24 hours"}
	case network >= int64(f.PerClient):
		return 0, &refusal{http.StatusTooManyRequests, "rate_limited", "your network address got test tokens in the last 24 hours"}
	case total+f.Amount > f.Daily:
		return 0, &refusal{http.StatusServiceUnavailable, "empty", "the faucet gave away everything for today"}
	}
	res, err := tx.ExecContext(ctx, "INSERT INTO grants (address, client, amount, time) VALUES (?, ?, ?, ?)", address, client, f.Amount, time.Now().Unix())
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

// Grant pays once and waits for the block.
func (f *Faucet) Grant(ctx context.Context, address, client string) (string, error) {
	if _, err := sdk.AccAddressFromBech32(address); err != nil {
		return "", &refusal{http.StatusBadRequest, "invalid_request", "this is no account address"}
	}
	id, err := f.reserve(ctx, address, client)
	if err != nil {
		return "", err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	result, err := f.Client.Send(ctx, f.Key, []sdk.Msg{wanger.Transfer(f.Key.Address(), address, f.Amount)}, wanger.Options{Memo: "test tokens without value"})
	if err != nil {
		f.Log.Error("grant failed", "address", address, "error", err)
		if code := wanger.CodeOf(err); code != wanger.Uncertain && code != wanger.Unavailable { // surely not paid
			if _, e := f.db.ExecContext(context.WithoutCancel(ctx), "DELETE FROM grants WHERE id = ?", id); e != nil {
				f.Log.Error("grant was not taken back", "id", id, "error", e)
			}
		}
		return "", &refusal{http.StatusBadGateway, "unavailable", "the test tokens could not be sent, try again later"}
	}
	_, err = f.db.ExecContext(ctx, "UPDATE grants SET hash = ? WHERE id = ?", result.Hash, id)
	return result.Hash, err
}

// Handler serves POST /v1/fund {"address":"wanger1..."}.
func (f *Faucet) Handler(origins []string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		balance, err := f.Client.Balance(r.Context(), f.Key.Address())
		if err != nil || balance.Int64() < f.Amount {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	})
	mux.HandleFunc("POST /v1/fund", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
		defer cancel()
		var body struct{ Address string }
		err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&body)
		var hash string
		if err != nil {
			err = &refusal{http.StatusBadRequest, "invalid_request", `the body must be {"address":"wanger1..."}`}
		} else {
			hash, err = f.Grant(ctx, body.Address, f.ClientOf(r))
		}
		status, answer := http.StatusOK, any(map[string]any{"hash": hash, "amount": fmt.Sprint(f.Amount)})
		if err != nil {
			var no *refusal
			if !errors.As(err, &no) {
				f.Log.Error("internal error", "error", err)
				no = &refusal{http.StatusInternalServerError, "internal", "internal error"}
			}
			status, answer = no.status, map[string]any{"error": map[string]string{"code": no.code, "message": no.message}}
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(answer) // the client is gone if this fails
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, origin := range origins {
			if r.Header.Get("Origin") == origin {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
			}
		}
		w.Header().Add("Vary", "Origin")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

// Serve answers until ctx ends.
func Serve(ctx context.Context, address string, handler http.Handler) error {
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: time.Minute, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8 << 10}
	failed := make(chan error, 1)
	go func() { failed <- server.Serve(listener) }()
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	last, cancel := context.WithTimeout(context.Background(), 50*time.Second)
	defer cancel()
	return server.Shutdown(last)
}
