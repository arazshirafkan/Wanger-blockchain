// Package store keeps the index of the chain and the state of the gateway in one SQLite file.
package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	_ "modernc.org/sqlite" // the driver, without cgo
)

// ErrNotFound is returned when there is no such row.
var ErrNotFound = errors.New("not found")

// migrations are applied in order and never changed after a release. blocks, txs and tx_accounts can be rebuilt from the
// chain; the other tables cannot.
var migrations = []string{
	`CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT NOT NULL) STRICT;
	CREATE TABLE blocks (
		height INTEGER PRIMARY KEY, hash TEXT NOT NULL UNIQUE, time TEXT NOT NULL, proposer TEXT NOT NULL,
		app_hash TEXT NOT NULL, txs INTEGER NOT NULL, gas_used INTEGER NOT NULL
	) STRICT;
	CREATE TABLE txs (
		height INTEGER NOT NULL, idx INTEGER NOT NULL, hash TEXT NOT NULL UNIQUE, code INTEGER NOT NULL, codespace TEXT NOT NULL,
		log TEXT NOT NULL, gas_wanted INTEGER NOT NULL, gas_used INTEGER NOT NULL, fee TEXT NOT NULL, memo TEXT NOT NULL,
		types TEXT NOT NULL, messages TEXT NOT NULL, events TEXT NOT NULL, PRIMARY KEY (height, idx)
	) STRICT, WITHOUT ROWID;
	CREATE TABLE tx_accounts (
		account TEXT NOT NULL, height INTEGER NOT NULL, idx INTEGER NOT NULL, PRIMARY KEY (account, height, idx)
	) STRICT, WITHOUT ROWID;`,
	`CREATE TABLE submissions (
		hash TEXT PRIMARY KEY, raw BLOB NOT NULL, sender TEXT NOT NULL, sequence INTEGER NOT NULL, timeout_height INTEGER NOT NULL,
		state TEXT NOT NULL, code TEXT NOT NULL DEFAULT '', message TEXT NOT NULL DEFAULT '', attempts INTEGER NOT NULL DEFAULT 0,
		created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL, next_at INTEGER NOT NULL
	) STRICT;
	CREATE INDEX submissions_open ON submissions (next_at) WHERE state = 'submitted';
	CREATE TABLE idempotency (
		client TEXT NOT NULL, key TEXT NOT NULL, hash TEXT NOT NULL, created_at INTEGER NOT NULL, PRIMARY KEY (client, key)
	) STRICT, WITHOUT ROWID;
	CREATE TABLE api_keys (
		id INTEGER PRIMARY KEY, name TEXT NOT NULL UNIQUE, hash TEXT NOT NULL UNIQUE, rate REAL NOT NULL,
		created_at INTEGER NOT NULL, revoked_at INTEGER
	) STRICT;
	CREATE TABLE usage (
		key_id INTEGER NOT NULL REFERENCES api_keys (id), day TEXT NOT NULL, requests INTEGER NOT NULL, errors INTEGER NOT NULL,
		PRIMARY KEY (key_id, day)
	) STRICT, WITHOUT ROWID;`,
	// The same transaction can be in the chain more than once: at most one of them did something.
	`CREATE TABLE txs_new (
		height INTEGER NOT NULL, idx INTEGER NOT NULL, hash TEXT NOT NULL, code INTEGER NOT NULL, codespace TEXT NOT NULL,
		log TEXT NOT NULL, gas_wanted INTEGER NOT NULL, gas_used INTEGER NOT NULL, fee TEXT NOT NULL, memo TEXT NOT NULL,
		types TEXT NOT NULL, messages TEXT NOT NULL, events TEXT NOT NULL, PRIMARY KEY (height, idx)
	) STRICT;
	INSERT INTO txs_new SELECT height, idx, hash, code, codespace, log, gas_wanted, gas_used, fee, memo, types, messages, events FROM txs;
	DROP TABLE txs;
	ALTER TABLE txs_new RENAME TO txs;
	CREATE INDEX txs_hash ON txs (hash);`,
}

// Store is safe for concurrent use.
type Store struct{ db *sql.DB }

// Open creates the file or brings it to the newest version.
func Open(path string) (*Store, error) {
	db, err := OpenDB(path)
	if err != nil {
		return nil, err
	}
	if err := Migrate(db, migrations); err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return &Store{db}, nil
}

// OpenDB opens an SQLite file with settings that survive a crash of the program.
func OpenDB(path string) (*sql.DB, error) {
	pragmas := url.Values{"_pragma": {"journal_mode(WAL)", "synchronous(NORMAL)", "busy_timeout(5000)", "foreign_keys(1)"}, "_txlock": {"immediate"}}
	db, err := sql.Open("sqlite", "file:"+path+"?"+pragmas.Encode())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(8)
	return db, nil
}

// Migrate applies the steps that the file does not have yet, each in a transaction.
func Migrate(db *sql.DB, steps []string) error {
	var version int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version > len(steps) {
		return fmt.Errorf("the database has version %d, this program knows %d: it was used by a newer program", version, len(steps))
	}
	for i := version; i < len(steps); i++ {
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		if _, err = tx.Exec(steps[i]); err == nil {
			_, err = tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", i+1))
		}
		if err == nil {
			err = tx.Commit()
		}
		if err != nil {
			return errors.Join(fmt.Errorf("database step %d: %w", i+1, err), tx.Rollback())
		}
	}
	return nil
}

func (s *Store) Close() error { return s.db.Close() }

// Ping fails when the file cannot be read.
func (s *Store) Ping(ctx context.Context) error {
	var n int
	return s.db.QueryRowContext(ctx, "SELECT count(*) FROM meta").Scan(&n)
}

// BindChain writes the chain id into a new file and refuses a file of another chain.
func (s *Store) BindChain(ctx context.Context, chainID string) error {
	if _, err := s.db.ExecContext(ctx, "INSERT OR IGNORE INTO meta VALUES ('chain_id', ?)", chainID); err != nil {
		return err
	}
	var found string
	if err := s.db.QueryRowContext(ctx, "SELECT value FROM meta WHERE key = 'chain_id'").Scan(&found); err != nil {
		return err
	}
	if found != chainID {
		return fmt.Errorf("the database belongs to %s, not to %s", found, chainID)
	}
	return nil
}

// Block is one block of the chain.
type Block struct {
	Height   int64  `json:"height,string"`
	Hash     string `json:"hash"`
	Time     string `json:"time"`
	Proposer string `json:"proposer"`
	AppHash  string `json:"app_hash"`
	Txs      int64  `json:"tx_count"`
	GasUsed  int64  `json:"gas_used,string"`
}

// Tx is a transaction in a block.
type Tx struct {
	Hash      string   `json:"hash"`
	Height    int64    `json:"height,string"`
	Index     int64    `json:"index"`
	Time      string   `json:"time"`
	Code      uint32   `json:"code"`
	Codespace string   `json:"codespace,omitempty"`
	Log       string   `json:"log,omitempty"`
	GasWanted int64    `json:"gas_wanted,string"`
	GasUsed   int64    `json:"gas_used,string"`
	Fee       string   `json:"fee"`
	Memo      string   `json:"memo,omitempty"`
	Types     string   `json:"-"`
	Messages  RawJSON  `json:"messages"`
	Events    RawJSON  `json:"events,omitempty"`
	Accounts  []string `json:"-"`
}

// Done tells whether the transaction used its sequence and paid its fee. A block can also have one that was refused before that, for
// example because the one before it was lost. That one did nothing, and a later block can still execute the same bytes. It needs the
// events, so only Store.Tx gives a transaction that can answer.
func (t Tx) Done() bool {
	return t.Code == 0 || strings.Contains(string(t.Events), `"acc_seq"`)
}

// RawJSON is content that is JSON already.
type RawJSON string

func (r RawJSON) MarshalJSON() ([]byte, error) {
	if r == "" {
		return []byte("null"), nil
	}
	return []byte(r), nil
}

// AddBlock stores a block with its transactions, or nothing.
func (s *Store) AddBlock(ctx context.Context, b Block, txs []Tx) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() // does nothing after Commit
	if _, err := tx.ExecContext(ctx, "INSERT INTO blocks VALUES (?, ?, ?, ?, ?, ?, ?)", b.Height, b.Hash, b.Time, b.Proposer, b.AppHash, b.Txs, b.GasUsed); err != nil {
		return err
	}
	for _, t := range txs {
		if _, err := tx.ExecContext(ctx, "INSERT INTO txs VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)", t.Height, t.Index, t.Hash, t.Code, t.Codespace, t.Log,
			t.GasWanted, t.GasUsed, t.Fee, t.Memo, t.Types, string(t.Messages), string(t.Events)); err != nil {
			return err
		}
		for _, account := range t.Accounts {
			if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO tx_accounts VALUES (?, ?, ?)", account, t.Height, t.Index); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

const blockColumns = "height, hash, time, proposer, app_hash, txs, gas_used FROM blocks"

func scanBlock(row interface{ Scan(...any) error }) (b Block, err error) {
	err = row.Scan(&b.Height, &b.Hash, &b.Time, &b.Proposer, &b.AppHash, &b.Txs, &b.GasUsed)
	return b, notFound(err)
}

func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// LastBlock returns the highest block of the index.
func (s *Store) LastBlock(ctx context.Context) (Block, error) {
	return scanBlock(s.db.QueryRowContext(ctx, "SELECT "+blockColumns+" ORDER BY height DESC LIMIT 1"))
}

// FirstHeight is higher than 1 when the node had no older blocks.
func (s *Store) FirstHeight(ctx context.Context) (height int64, err error) {
	err = s.db.QueryRowContext(ctx, "SELECT coalesce(min(height), 0) FROM blocks").Scan(&height)
	return height, err
}

func (s *Store) Block(ctx context.Context, height int64) (Block, error) {
	return scanBlock(s.db.QueryRowContext(ctx, "SELECT "+blockColumns+" WHERE height = ?", height))
}

func (s *Store) BlockByHash(ctx context.Context, hash string) (Block, error) {
	return scanBlock(s.db.QueryRowContext(ctx, "SELECT "+blockColumns+" WHERE hash = ?", hash))
}

// Blocks returns blocks below a height, newest first.
func (s *Store) Blocks(ctx context.Context, before int64, limit int) ([]Block, error) {
	return collect(scanBlock)(s.db.QueryContext(ctx, "SELECT "+blockColumns+" WHERE height < ? ORDER BY height DESC LIMIT ?", before, limit))
}

func collect[T any](scan func(interface{ Scan(...any) error }) (T, error)) func(*sql.Rows, error) ([]T, error) {
	return func(rows *sql.Rows, err error) ([]T, error) {
		if err != nil {
			return nil, err
		}
		defer func() { _ = rows.Close() }()
		list := []T{}
		for rows.Next() {
			item, err := scan(rows)
			if err != nil {
				return nil, err
			}
			list = append(list, item)
		}
		return list, rows.Err()
	}
}

const (
	txColumns   = "t.hash, t.height, t.idx, b.time, t.code, t.codespace, t.log, t.gas_wanted, t.gas_used, t.fee, t.memo, t.types, t.messages"
	txFrom      = " FROM txs t JOIN blocks b ON b.height = t.height"
	txOrder     = " ORDER BY t.height DESC, t.idx DESC LIMIT ?"
	txPosition  = "(t.height, t.idx) < (?, ?)"
	accountFrom = " FROM tx_accounts a JOIN txs t ON t.height = a.height AND t.idx = a.idx JOIN blocks b ON b.height = t.height"
)

func scanTx(row interface{ Scan(...any) error }) (t Tx, err error) {
	err = row.Scan(&t.Hash, &t.Height, &t.Index, &t.Time, &t.Code, &t.Codespace, &t.Log, &t.GasWanted, &t.GasUsed, &t.Fee, &t.Memo, &t.Types, &t.Messages)
	return t, notFound(err)
}

// Tx returns a transaction with its events. If the chain has it more than once, this is the one that was executed, or the newest.
func (s *Store) Tx(ctx context.Context, hash string) (Tx, error) {
	t, err := scanTx(s.db.QueryRowContext(ctx, "SELECT "+txColumns+txFrom+" WHERE t.hash = ? ORDER BY t.code <> 0, t.height DESC, t.idx DESC LIMIT 1", hash))
	if err != nil {
		return t, err
	}
	return t, s.db.QueryRowContext(ctx, "SELECT events FROM txs WHERE height = ? AND idx = ?", t.Height, t.Index).Scan(&t.Events)
}

// Position is the place of a transaction in the chain. Lists continue below it.
type Position struct{ Height, Index int64 }

// Txs returns transactions below a position, newest first; of one account, if it is not empty.
func (s *Store) Txs(ctx context.Context, account string, before Position, limit int) ([]Tx, error) {
	if account == "" {
		return collect(scanTx)(s.db.QueryContext(ctx, "SELECT "+txColumns+txFrom+" WHERE "+txPosition+txOrder, before.Height, before.Index, limit))
	}
	return collect(scanTx)(s.db.QueryContext(ctx, "SELECT "+txColumns+accountFrom+" WHERE a.account = ? AND (a.height, a.idx) < (?, ?) ORDER BY a.height DESC, a.idx DESC LIMIT ?",
		account, before.Height, before.Index, limit))
}

// BlockTxs returns the transactions of one block.
func (s *Store) BlockTxs(ctx context.Context, height int64, after int64, limit int) ([]Tx, error) {
	return collect(scanTx)(s.db.QueryContext(ctx, "SELECT "+txColumns+txFrom+" WHERE t.height = ? AND t.idx > ? ORDER BY t.idx LIMIT ?", height, after, limit))
}

// CountTxs counts all transactions of the index.
func (s *Store) CountTxs(ctx context.Context) (n int64, err error) {
	err = s.db.QueryRowContext(ctx, "SELECT coalesce(sum(txs), 0) FROM blocks").Scan(&n)
	return n, err
}

// Submission is a transaction that somebody gave to the gateway.
type Submission struct {
	Hash          string
	Raw           []byte
	Sender        string
	Sequence      uint64
	TimeoutHeight int64
	State         string
	Code, Message string
	Attempts      int
	CreatedAt     int64
	UpdatedAt     int64
}

// ErrIdempotency says that a client used one key for two transactions.
var ErrIdempotency = errors.New("the idempotency key was used for another transaction")

// ErrFull says that too many transactions are waiting.
var ErrFull = errors.New("too many transactions are waiting")

// AddSubmission stores a transaction before it is sent. fresh is false if it was there already.
func (s *Store) AddSubmission(ctx context.Context, sub Submission, client, key string, maxOpen int) (fresh bool, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	now := time.Now().Unix()
	if key != "" {
		var hash string
		err := tx.QueryRowContext(ctx, "SELECT hash FROM idempotency WHERE client = ? AND key = ?", client, key).Scan(&hash)
		if err == nil && hash != sub.Hash {
			return false, fmt.Errorf("%w: %s", ErrIdempotency, hash)
		}
		if errors.Is(err, sql.ErrNoRows) {
			_, err = tx.ExecContext(ctx, "INSERT INTO idempotency VALUES (?, ?, ?, ?)", client, key, sub.Hash, now)
		}
		if err != nil {
			return false, err
		}
	}
	var open int
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM submissions WHERE state = 'submitted'").Scan(&open); err != nil {
		return false, err
	}
	if open >= maxOpen {
		return false, ErrFull
	}
	// A transaction that a node refused may be tried again: the reason can be gone.
	res, err := tx.ExecContext(ctx, `INSERT INTO submissions (hash, raw, sender, sequence, timeout_height, state, created_at, updated_at, next_at)
		VALUES (?, ?, ?, ?, ?, 'submitted', ?, ?, ?)
		ON CONFLICT (hash) DO UPDATE SET state = 'submitted', code = '', message = '', updated_at = excluded.updated_at, next_at = excluded.next_at
		WHERE state = 'rejected'`, sub.Hash, sub.Raw, sub.Sender, sub.Sequence, sub.TimeoutHeight, now, now, now+5)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, tx.Commit()
}

const submissionColumns = "hash, raw, sender, sequence, timeout_height, state, code, message, attempts, created_at, updated_at FROM submissions"

func scanSubmission(row interface{ Scan(...any) error }) (x Submission, err error) {
	err = row.Scan(&x.Hash, &x.Raw, &x.Sender, &x.Sequence, &x.TimeoutHeight, &x.State, &x.Code, &x.Message, &x.Attempts, &x.CreatedAt, &x.UpdatedAt)
	return x, notFound(err)
}

func (s *Store) Submission(ctx context.Context, hash string) (Submission, error) {
	return scanSubmission(s.db.QueryRowContext(ctx, "SELECT "+submissionColumns+" WHERE hash = ?", hash))
}

// DueSubmissions returns open transactions that should be looked at now.
func (s *Store) DueSubmissions(ctx context.Context, limit int) ([]Submission, error) {
	return collect(scanSubmission)(s.db.QueryContext(ctx, "SELECT "+submissionColumns+" WHERE state = 'submitted' AND next_at <= ? ORDER BY next_at LIMIT ?", time.Now().Unix(), limit))
}

// OpenSubmissions counts transactions without an end.
func (s *Store) OpenSubmissions(ctx context.Context) (n int64, err error) {
	err = s.db.QueryRowContext(ctx, "SELECT count(*) FROM submissions WHERE state = 'submitted'").Scan(&n)
	return n, err
}

// CloseSubmission writes the end of a transaction.
func (s *Store) CloseSubmission(ctx context.Context, hash, state, code, message string) error {
	_, err := s.db.ExecContext(ctx, "UPDATE submissions SET state = ?, code = ?, message = ?, updated_at = ? WHERE hash = ? AND state = 'submitted'", state, code, message, time.Now().Unix(), hash)
	return err
}

// PostponeSubmission plans the next look.
func (s *Store) PostponeSubmission(ctx context.Context, hash string, after time.Duration, sent bool) error {
	_, err := s.db.ExecContext(ctx, "UPDATE submissions SET next_at = ?, attempts = attempts + ? WHERE hash = ?", time.Now().Add(after).Unix(), sent, hash)
	return err
}

// Forget deletes finished submissions and idempotency keys that are older than a time.
func (s *Store) Forget(ctx context.Context, before time.Time) error {
	for _, q := range []string{"DELETE FROM submissions WHERE state <> 'submitted' AND updated_at < ?", "DELETE FROM idempotency WHERE created_at < ?"} {
		if _, err := s.db.ExecContext(ctx, q, before.Unix()); err != nil {
			return err
		}
	}
	return nil
}

// APIKey is what the gateway knows about a client. The key itself is not stored.
type APIKey struct {
	ID   int64
	Name string
	Rate float64 // requests per second
}

func hashKey(key string) string {
	sum := sha256.Sum256([]byte(key)) // the key is 256 random bits, so a slow hash would add nothing
	return hex.EncodeToString(sum[:])
}

// AddKey creates a key and returns it once.
func (s *Store) AddKey(ctx context.Context, name string, rate float64) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	key := "wk_" + base64.RawURLEncoding.EncodeToString(raw)
	_, err := s.db.ExecContext(ctx, "INSERT INTO api_keys (name, hash, rate, created_at) VALUES (?, ?, ?, ?)", name, hashKey(key), rate, time.Now().Unix())
	return key, err
}

func (s *Store) Key(ctx context.Context, key string) (k APIKey, err error) {
	err = s.db.QueryRowContext(ctx, "SELECT id, name, rate FROM api_keys WHERE hash = ? AND revoked_at IS NULL", hashKey(key)).Scan(&k.ID, &k.Name, &k.Rate)
	return k, notFound(err)
}

func (s *Store) RevokeKey(ctx context.Context, name string) error {
	res, err := s.db.ExecContext(ctx, "UPDATE api_keys SET revoked_at = ? WHERE name = ? AND revoked_at IS NULL", time.Now().Unix(), name)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, ErrNotFound)
	}
	return nil
}

// Usage of one key on one day.
type Usage struct {
	Day      string `json:"day"`
	Requests int64  `json:"requests"`
	Errors   int64  `json:"errors"`
}

func (s *Store) AddUsage(ctx context.Context, id int64, day string, requests, failed int64) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO usage VALUES (?, ?, ?, ?) ON CONFLICT DO UPDATE SET
		requests = requests + excluded.requests, errors = errors + excluded.errors`, id, day, requests, failed)
	return err
}

func (s *Store) Usage(ctx context.Context, id int64) ([]Usage, error) {
	return collect(func(row interface{ Scan(...any) error }) (u Usage, err error) {
		return u, row.Scan(&u.Day, &u.Requests, &u.Errors)
	})(s.db.QueryContext(ctx, "SELECT day, requests, errors FROM usage WHERE key_id = ? ORDER BY day DESC LIMIT 90", id))
}
