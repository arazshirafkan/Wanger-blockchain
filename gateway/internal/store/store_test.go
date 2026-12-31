package store

import (
	"math"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMigrationsKeepTheData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.db")
	db, err := OpenDB(path)
	require.NoError(t, err)
	require.NoError(t, Migrate(db, migrations[:1]))
	_, err = db.Exec("INSERT INTO blocks VALUES (1, 'A', '2026-01-01T00:00:00Z', 'p', 'h', 0, 0)")
	require.NoError(t, err)
	require.Error(t, Migrate(db, append(migrations[:1:1], "CREATE TABLE half (x); INSERT INTO nowhere VALUES (1)")), "a broken step")
	require.NoError(t, db.Close())

	for range 2 { // the second time nothing is left to do
		s, err := Open(path)
		require.NoError(t, err)
		b, err := s.LastBlock(t.Context())
		require.NoError(t, err)
		require.Equal(t, "A", b.Hash)
		var n int
		require.NoError(t, s.db.QueryRow("SELECT count(*) FROM sqlite_master WHERE name = 'half'").Scan(&n))
		require.Zero(t, n, "a broken step leaves nothing behind")
		require.NoError(t, s.Close())
	}

	db, err = OpenDB(path)
	require.NoError(t, err)
	require.ErrorContains(t, Migrate(db, migrations[:1]), "newer program")
	require.NoError(t, db.Close())
}

func open(t *testing.T) *Store {
	s, err := Open(filepath.Join(t.TempDir(), "x.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, s.Close()) })
	return s
}

func TestPagesAreComplete(t *testing.T) {
	s, ctx := open(t), t.Context()
	n := 0
	for h := int64(1); h <= 7; h++ {
		var txs []Tx
		for i := range h {
			n++
			txs = append(txs, Tx{Hash: strconv.Itoa(n), Height: h, Index: i, Messages: "[]", Events: "[]", Accounts: []string{"all", strconv.FormatInt(i%2, 10)}})
		}
		require.NoError(t, s.AddBlock(ctx, Block{Height: h, Hash: "b" + strconv.FormatInt(h, 10), Txs: h}, txs))
	}
	require.Error(t, s.AddBlock(ctx, Block{Height: 7, Hash: "x"}, nil))
	require.Error(t, s.AddBlock(ctx, Block{Height: 8, Hash: "b8"}, []Tx{{Hash: "1", Height: 8}}), "a hash that exists")
	_, err := s.Block(ctx, 8)
	require.ErrorIs(t, err, ErrNotFound, "a block is stored completely or not at all")

	for _, account := range []string{"", "all"} {
		var seen []string
		for before := (Position{Height: math.MaxInt64}); ; {
			page, err := s.Txs(ctx, account, before, 3)
			require.NoError(t, err)
			for _, tx := range page {
				seen = append(seen, tx.Hash)
			}
			if len(page) < 3 {
				break
			}
			before = Position{page[2].Height, page[2].Index}
		}
		require.Len(t, seen, n)
		for i, hash := range seen {
			require.Equal(t, strconv.Itoa(n-i), hash)
		}
	}
	require.NoError(t, s.BindChain(ctx, "a"))
	require.Error(t, s.BindChain(ctx, "b"))
}

func TestSubmissions(t *testing.T) {
	s, ctx := open(t), t.Context()
	add := func(hash, client, key string, most int) (bool, error) {
		return s.AddSubmission(ctx, Submission{Hash: hash, Raw: []byte{1}, Sender: "x"}, client, key, most)
	}
	fresh, err := add("A", "c", "k", 2)
	require.NoError(t, err)
	require.True(t, fresh)
	fresh, err = add("A", "c", "k", 2)
	require.NoError(t, err)
	require.False(t, fresh, "the same again is no second submission")
	_, err = add("B", "c", "k", 2)
	require.ErrorIs(t, err, ErrIdempotency)
	_, err = add("B", "other client", "k", 2)
	require.NoError(t, err)
	_, err = add("C", "c", "", 2)
	require.ErrorIs(t, err, ErrFull)

	require.NoError(t, s.CloseSubmission(ctx, "A", "committed", "", ""))
	require.NoError(t, s.CloseSubmission(ctx, "A", "expired", "", ""))
	sub, err := s.Submission(ctx, "A")
	require.NoError(t, err)
	require.Equal(t, "committed", sub.State, "an end is final")
	require.NoError(t, s.CloseSubmission(ctx, "B", "rejected", "", ""))
	fresh, err = add("B", "c", "", 2)
	require.NoError(t, err)
	require.True(t, fresh, "a refused transaction may be tried again")
}

func TestKeys(t *testing.T) {
	s, ctx := open(t), t.Context()
	key, err := s.AddKey(ctx, "shop", 5)
	require.NoError(t, err)
	k, err := s.Key(ctx, key)
	require.NoError(t, err)
	require.Equal(t, "shop", k.Name)
	var stored string
	require.NoError(t, s.db.QueryRow("SELECT hash FROM api_keys").Scan(&stored))
	require.NotContains(t, stored, key[3:])
	require.NoError(t, s.AddUsage(ctx, k.ID, "2026-01-01", 2, 1))
	require.NoError(t, s.AddUsage(ctx, k.ID, "2026-01-01", 2, 1))
	usage, err := s.Usage(ctx, k.ID)
	require.NoError(t, err)
	require.Equal(t, []Usage{{"2026-01-01", 4, 2}}, usage)
	require.NoError(t, s.RevokeKey(ctx, "shop"))
	_, err = s.Key(ctx, key)
	require.ErrorIs(t, err, ErrNotFound)
	require.ErrorIs(t, s.RevokeKey(ctx, "shop"), ErrNotFound)
}
