package app_test

import (
	"bytes"
	"fmt"
	"testing"
	"time"

	abci "github.com/cometbft/cometbft/abci/types"
	dbm "github.com/cosmos/cosmos-db"
	"github.com/stretchr/testify/require"
)

// writeLog remembers every change of a database in the order in which it reached the disk. A batch is one change.
type writeLog struct {
	dbm.DB
	changes [][]change
}

type change struct {
	key, value []byte
	del        bool
}

func (d *writeLog) add(c ...change) { d.changes = append(d.changes, c) }

func (d *writeLog) Set(k, v []byte) error {
	d.add(change{key: bytes.Clone(k), value: bytes.Clone(v)})
	return d.DB.Set(k, v)
}

func (d *writeLog) SetSync(k, v []byte) error { return d.Set(k, v) }

func (d *writeLog) Delete(k []byte) error {
	d.add(change{key: bytes.Clone(k), del: true})
	return d.DB.Delete(k)
}

func (d *writeLog) DeleteSync(k []byte) error { return d.Delete(k) }

func (d *writeLog) NewBatch() dbm.Batch { return &loggedBatch{Batch: d.DB.NewBatch(), log: d} }
func (d *writeLog) NewBatchWithSize(n int) dbm.Batch {
	return &loggedBatch{Batch: d.DB.NewBatchWithSize(n), log: d}
}

type loggedBatch struct {
	dbm.Batch
	log     *writeLog
	pending []change
}

func (b *loggedBatch) Set(k, v []byte) error {
	b.pending = append(b.pending, change{key: bytes.Clone(k), value: bytes.Clone(v)})
	return b.Batch.Set(k, v)
}

func (b *loggedBatch) Delete(k []byte) error {
	b.pending = append(b.pending, change{key: bytes.Clone(k), del: true})
	return b.Batch.Delete(k)
}

func (b *loggedBatch) Write() error {
	b.log.add(b.pending...)
	return b.Batch.Write()
}

func (b *loggedBatch) WriteSync() error { return b.Write() }

func copyDB(t *testing.T, from dbm.DB) *dbm.MemDB {
	t.Helper()
	to := dbm.NewMemDB()
	it, err := from.Iterator(nil, nil)
	require.NoError(t, err)
	defer it.Close()
	for ; it.Valid(); it.Next() {
		require.NoError(t, to.Set(bytes.Clone(it.Key()), bytes.Clone(it.Value())))
	}
	return to
}

// replay returns the database of a node that died after the first changes.
func replay(t *testing.T, before dbm.DB, changes [][]change) dbm.DB {
	t.Helper()
	db := copyDB(t, before)
	for _, batch := range changes {
		for _, w := range batch {
			if w.del {
				require.NoError(t, db.Delete(w.key))
			} else {
				require.NoError(t, db.Set(w.key, w.value))
			}
		}
	}
	return db
}

// A node can die between any two writes of a block: no power, no memory, a full disk. After the start it gets the block
// again and must reach the state of the others. The block is so large that single stores are written in several parts.
func TestCrashInsideTheCommitOfALargeBlock(t *testing.T) {
	const accounts = 700
	c := newFixture(t, 1, accounts).start(t)
	transfers := func() (txs [][]byte) {
		for i := range accounts {
			txs = append(txs, c.tx(i, nil, c.send(i, (i+1)%accounts, int64(1_000+i))))
		}
		return txs
	}
	c.block(transfers()...)

	before, start, now := copyDB(t, c.db), c.app.LastBlockHeight(), c.now
	log := &writeLog{DB: copyDB(t, before)}
	c.db = log
	c.open()
	log.changes = nil
	large := transfers()
	c.block(large...)
	want := c.app.LastCommitID()
	changes := log.changes
	next := transfers() // reads and changes every balance again
	c.block(next...)
	wantNext := c.app.LastCommitID()
	require.Greater(t, len(changes), 20, "no store was written in several parts")

	again := 0
	for n := range len(changes) + 1 {
		t.Run(fmt.Sprintf("after %d of %d writes", n, len(changes)), func(t *testing.T) {
			r := &testChain{t: t, db: replay(t, before, changes[:n]), home: t.TempDir(), valSet: c.valSet, keys: c.keys, now: now}
			r.open()
			if r.app.LastBlockHeight() == start {
				again++
				r.block(large...)
			} else {
				r.now = r.now.Add(time.Second)
			}
			require.Equal(t, want, r.app.LastCommitID())
			r.block(next...)
			require.Equal(t, wantNext, r.app.LastCommitID())
			r.open()
			require.Equal(t, wantNext, r.app.LastCommitID(), "after a normal restart")
		})
	}
	require.GreaterOrEqual(t, again, len(changes)-1, "the block counts before all stores are written")
}

// In the first block no store has a committed version. The same is true for the new stores of an upgrade.
func TestCrashInsideTheFirstCommit(t *testing.T) {
	f := newFixture(t, 1, 700)
	begin := func(t *testing.T, db dbm.DB) *testChain {
		c := &testChain{t: t, db: db, home: t.TempDir(), valSet: f.valSet, keys: f.keys, now: f.time}
		c.open()
		if c.app.LastBlockHeight() == 0 {
			_, err := c.app.InitChain(&abci.RequestInitChain{
				ChainId: testChainID, Time: f.time, ConsensusParams: testConsensusParams(), AppStateBytes: f.state, InitialHeight: 1,
			})
			require.NoError(t, err)
			c.block()
		}
		return c
	}
	log := &writeLog{DB: dbm.NewMemDB()}
	want := begin(t, log).app.LastCommitID()
	for n := range len(log.changes) + 1 {
		t.Run(fmt.Sprintf("after %d of %d writes", n, len(log.changes)), func(t *testing.T) {
			require.Equal(t, want, begin(t, replay(t, dbm.NewMemDB(), log.changes[:n])).app.LastCommitID())
		})
	}
}
