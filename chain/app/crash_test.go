package app_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"time"

	abci "github.com/cometbft/cometbft/abci/types"
	dbm "github.com/cosmos/cosmos-db"
	"github.com/stretchr/testify/require"

	"github.com/cosmos/cosmos-sdk/baseapp"
	"github.com/cosmos/cosmos-sdk/store/v2/snapshots"
	snapshottypes "github.com/cosmos/cosmos-sdk/store/v2/snapshots/types"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"

	"github.com/arazshirafkan/Wanger-blockchain/chain/app"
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

// interrupted is a chain that is about to commit a large block, with every write of that commit.
type interrupted struct {
	*testChain
	before     dbm.DB
	start      int64
	changes    [][]change
	large      [][]byte
	next       [][]byte
	want       storetypes.CommitID
	wantNext   storetypes.CommitID
	beforeTime time.Time
}

func newInterrupted(t *testing.T) *interrupted {
	t.Helper()
	const accounts = 700
	c := &interrupted{testChain: newFixture(t, 1, accounts).start(t)}
	transfers := func() (txs [][]byte) {
		for i := range accounts {
			txs = append(txs, c.tx(i, nil, c.send(i, (i+1)%accounts, int64(1_000+i))))
		}
		return txs
	}
	c.block(transfers()...)
	c.before, c.start, c.beforeTime = copyDB(t, c.db), c.app.LastBlockHeight(), c.now
	log := &writeLog{DB: copyDB(t, c.before)}
	c.db = log
	c.open()
	log.changes = nil
	c.large = transfers()
	c.block(c.large...)
	c.want, c.changes = c.app.LastCommitID(), log.changes
	c.next = transfers() // reads and changes every balance again
	c.block(c.next...)
	c.wantNext = c.app.LastCommitID()
	return c
}

// recover starts a node on a database and requires that it reaches the state of the others. It returns how many blocks were lost.
func (c *interrupted) recover(t *testing.T, db dbm.DB) (lost int64) {
	t.Helper()
	r := &testChain{t: t, db: db, home: t.TempDir(), valSet: c.valSet, keys: c.keys, now: c.beforeTime}
	r.open()
	lost = c.start + 1 - r.app.LastBlockHeight()
	if lost == 1 {
		r.block(c.large...)
	} else {
		r.now = r.now.Add(time.Second)
	}
	require.Equal(t, c.want, r.app.LastCommitID())
	r.block(c.next...)
	require.Equal(t, c.wantNext, r.app.LastCommitID())
	r.open()
	require.Equal(t, c.wantNext, r.app.LastCommitID(), "after a normal restart")
	return lost
}

// A node can die between any two writes of a block: no power, no memory, a full disk. After the start it gets the block
// again and must reach the state of the others. The block is so large that single stores are written in several parts,
// unless the protection against that is on.
func TestCrashInsideTheCommitOfALargeBlock(t *testing.T) {
	for name, parts := range map[string]bool{"each store in one write": false, "stores in several parts": true} {
		t.Run(name, func(t *testing.T) {
			if parts {
				app.WriteStoresInParts(t)
			}
			c := newInterrupted(t)
			if parts {
				require.Greater(t, len(c.changes), 20, "no store was written in several parts")
			} else {
				require.Len(t, c.changes, 18, "one for each of the 17 stores, and the record")
			}
			for n := range len(c.changes) + 1 {
				t.Run(fmt.Sprintf("after %d of %d writes", n, len(c.changes)), func(t *testing.T) {
					t.Parallel()
					lost := c.recover(t, replay(t, c.before, c.changes[:n]))
					if n < len(c.changes) {
						require.EqualValues(t, 1, lost, "the block counts before all stores are written")
					} else {
						require.Zero(t, lost, "a complete block was removed")
					}
				})
			}
		})
	}
}

// When the power fails, the disk may have kept any of the writes that nobody asked it to keep, not only the first ones.
func TestLossOfPowerKeepsAnyOfTheUnfinishedWrites(t *testing.T) {
	c := newInterrupted(t)
	random := rand.New(rand.NewSource(1))
	for i := range 40 {
		var kept [][]change
		for _, w := range c.changes[:len(c.changes)-1] { // the record is synced, and everything before it with it: see storage
			if random.Intn(2) == 0 {
				kept = append(kept, w)
			}
		}
		t.Run(fmt.Sprintf("case %d: %d writes", i, len(kept)), func(t *testing.T) {
			t.Parallel()
			require.EqualValues(t, 1, c.recover(t, replay(t, c.before, kept)))
		})
	}
}

// The repair can be interrupted, too, again and again.
func TestCrashInsideTheRepair(t *testing.T) {
	app.WriteStoresInParts(t)
	c := newInterrupted(t)
	broken := replay(t, c.before, c.changes[:len(c.changes)-1])
	log := &writeLog{DB: copyDB(t, broken)}
	(&testChain{t: t, db: log, home: t.TempDir()}).open()
	require.Greater(t, len(log.changes), 16, "the repair changes every store")
	for n := range len(log.changes) + 1 {
		t.Run(fmt.Sprintf("after %d of %d writes", n, len(log.changes)), func(t *testing.T) {
			t.Parallel()
			half := &writeLog{DB: replay(t, broken, log.changes[:n])}
			(&testChain{t: t, db: half, home: t.TempDir()}).open() // the second try, which dies in the middle
			again := replay(t, replay(t, broken, log.changes[:n]), half.changes[:len(half.changes)/2])
			require.EqualValues(t, 1, c.recover(t, again))
		})
	}
}

// failingDB refuses writes, like a full disk.
type failingDB struct{ dbm.DB }

var errNoSpace = errors.New("no space left on device")

func (failingDB) Set(_, _ []byte) error     { return errNoSpace }
func (failingDB) SetSync(_, _ []byte) error { return errNoSpace }
func (failingDB) Delete([]byte) error       { return errNoSpace }
func (failingDB) DeleteSync([]byte) error   { return errNoSpace }
func (d failingDB) NewBatch() dbm.Batch     { return failingBatch{d.DB.NewBatch()} }
func (d failingDB) NewBatchWithSize(size int) dbm.Batch {
	return failingBatch{d.DB.NewBatchWithSize(size)}
}

type failingBatch struct{ dbm.Batch }

func (failingBatch) Write() error     { return errNoSpace }
func (failingBatch) WriteSync() error { return errNoSpace }

func TestTheRepairStopsOnAFullDisk(t *testing.T) {
	c := newInterrupted(t)
	broken := replay(t, c.before, c.changes[:5])
	copied := copyDB(t, broken)
	require.PanicsWithError(t, "error repairing an interrupted commit: "+repairError(t, failingDB{copied}), func() {
		(&testChain{t: t, db: failingDB{copied}, home: t.TempDir()}).open()
	})
	require.EqualValues(t, 1, c.recover(t, copied), "with free space it goes on")
}

func repairError(t *testing.T, db dbm.DB) (text string) {
	t.Helper()
	defer func() {
		err, ok := recover().(error)
		require.True(t, ok)
		require.ErrorIs(t, err, errNoSpace)
		text = strings.TrimPrefix(err.Error(), "error repairing an interrupted commit: ")
	}()
	(&testChain{t: t, db: db, home: t.TempDir()}).open()
	return ""
}

// The repair must never take damage for an unfinished block: that would delete state which the network has agreed on.
func TestTheRepairRefusesDamage(t *testing.T) {
	c := newInterrupted(t) // two more blocks after c.before
	head := c.app.LastBlockHeight()
	older, err := c.before.Get([]byte("s/latest"))
	require.NoError(t, err)
	for name, damage := range map[string]func(db dbm.DB) error{
		"the record of the last block is gone":        func(db dbm.DB) error { return db.Delete([]byte("s/latest")) },
		"the record of the last block is garbage":     func(db dbm.DB) error { return db.Set([]byte("s/latest"), []byte{0xff, 0xff, 0xff}) },
		"the record of the last block is empty":       func(db dbm.DB) error { return db.Set([]byte("s/latest"), []byte{}) },
		"the record names an older block":             func(db dbm.DB) error { return db.Set([]byte("s/latest"), older) },
		"the commit info is gone":                     func(db dbm.DB) error { return db.Delete(fmt.Appendf(nil, "s/%d", head)) },
		"the commit info is garbage":                  func(db dbm.DB) error { return db.Set(fmt.Appendf(nil, "s/%d", head), []byte{1, 2, 3}) },
		"the commit info belongs to another block":    func(db dbm.DB) error { return copyKey(db, head-1, head) },
		"the newest version of a store is gone":       func(db dbm.DB) error { return dropVersion(db, "bank", head) },
		"a store is gone":                             func(db dbm.DB) error { return dropStore(db, "bank") },
		"the root of a store is the one of a sibling": func(db dbm.DB) error { return swapRoots(db, "bank", "acc", head) },
	} {
		t.Run(name, func(t *testing.T) {
			db := copyDB(t, c.db)
			require.NoError(t, damage(db))
			log := &writeLog{DB: db}
			func() {
				defer func() {
					err, ok := recover().(error)
					require.True(t, ok, "it starts")
					require.ErrorIs(t, err, app.ErrInconsistent)
				}()
				(&testChain{t: t, db: log, home: t.TempDir()}).open()
			}()
			require.Empty(t, log.changes, "it changed a damaged database")
		})
	}
}

func rootKey(store string, version int64) []byte {
	key := append([]byte("s/k:"+store+"/s"), binary.BigEndian.AppendUint64(nil, uint64(version))...)
	return binary.BigEndian.AppendUint32(key, 1)
}

func copyKey(db dbm.DB, from, to int64) error {
	value, err := db.Get(fmt.Appendf(nil, "s/%d", from))
	return errors.Join(err, db.Set(fmt.Appendf(nil, "s/%d", to), value))
}

func swapRoots(db dbm.DB, a, b string, version int64) error {
	value, err := db.Get(rootKey(b, version))
	return errors.Join(err, db.Set(rootKey(a, version), value))
}

func deleteRange(db dbm.DB, start, end []byte) error {
	it, err := db.Iterator(start, end)
	if err != nil {
		return err
	}
	var keys [][]byte
	for ; it.Valid(); it.Next() {
		keys = append(keys, bytes.Clone(it.Key()))
	}
	err = it.Close()
	for _, key := range keys {
		err = errors.Join(err, db.Delete(key))
	}
	return err
}

func dropVersion(db dbm.DB, store string, version int64) error {
	return deleteRange(db, rootKey(store, version)[:len(rootKey(store, version))-4], rootKey(store, version+1))
}

func dropStore(db dbm.DB, store string) error {
	return deleteRange(db, []byte("s/k:"+store+"/"), []byte("s/k:"+store+"0"))
}

// In the first block no store has a committed version. The same is true for the new stores of an upgrade.
func TestCrashInsideTheFirstCommit(t *testing.T) {
	app.WriteStoresInParts(t)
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

// A new node can start from a snapshot of others. When it dies meanwhile, it must be able to begin again.
func TestCrashWhileASnapshotIsRestored(t *testing.T) {
	withSnapshots := func(t *testing.T) func(*baseapp.BaseApp) {
		t.Helper()
		store, err := snapshots.NewStore(dbm.NewMemDB(), t.TempDir())
		require.NoError(t, err)
		return baseapp.SetSnapshot(store, snapshottypes.NewSnapshotOptions(4, 2))
	}
	c := newFixture(t, 1, 700).start(t, withSnapshots(t))
	for i := range 700 / 7 {
		require.Zero(t, c.block(c.tx(i, nil, c.send(i, i+1, 5)))[0].Code)
		if c.app.LastBlockHeight() == 4 {
			break
		}
	}
	var offer *abci.Snapshot
	require.Eventually(t, func() bool { // made in the background
		list, err := c.app.ListSnapshots(&abci.RequestListSnapshots{})
		require.NoError(t, err)
		for _, s := range list.Snapshots {
			if s.Height == 4 {
				offer = s
			}
		}
		return offer != nil
	}, 20*time.Second, 50*time.Millisecond)
	want, now := c.app.LastCommitID(), c.now

	restore := func(t *testing.T, db dbm.DB) *testChain {
		t.Helper()
		r := &testChain{t: t, db: db, home: t.TempDir(), valSet: c.valSet, keys: c.keys, now: now}
		r.open(withSnapshots(t))
		if r.app.LastBlockHeight() == 0 {
			res, err := r.app.OfferSnapshot(&abci.RequestOfferSnapshot{Snapshot: offer, AppHash: want.Hash})
			require.NoError(t, err)
			require.Equal(t, abci.ResponseOfferSnapshot_ACCEPT, res.Result)
			for i := range offer.Chunks {
				chunk, err := c.app.LoadSnapshotChunk(&abci.RequestLoadSnapshotChunk{Height: offer.Height, Format: offer.Format, Chunk: i})
				require.NoError(t, err)
				applied, err := r.app.ApplySnapshotChunk(&abci.RequestApplySnapshotChunk{Index: i, Chunk: chunk.Chunk})
				require.NoError(t, err)
				require.Equal(t, abci.ResponseApplySnapshotChunk_ACCEPT, applied.Result)
			}
		}
		return r
	}
	log := &writeLog{DB: dbm.NewMemDB()}
	require.Equal(t, want, restore(t, log).app.LastCommitID())
	transfer := c.tx(9, nil, c.send(9, 8, 5))
	c.block(transfer)
	next := c.app.LastCommitID()
	for n := range len(log.changes) + 1 {
		t.Run(fmt.Sprintf("after %d of %d writes", n, len(log.changes)), func(t *testing.T) {
			r := restore(t, replay(t, dbm.NewMemDB(), log.changes[:n]))
			require.Equal(t, want, r.app.LastCommitID())
			r.block(transfer)
			require.Equal(t, next, r.app.LastCommitID())
		})
	}
}
