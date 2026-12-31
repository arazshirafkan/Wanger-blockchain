package storage_test

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
	"unsafe"

	dbm "github.com/cosmos/cosmos-db"
	"github.com/stretchr/testify/require"
	"github.com/syndtr/goleveldb/leveldb"
	levelstorage "github.com/syndtr/goleveldb/leveldb/storage"

	"github.com/arazshirafkan/Wanger-blockchain/chain/storage"
)

// disk knows for each file how much of it the operating system was asked to keep. The rest is gone when the power fails.
type disk struct {
	levelstorage.Storage
	dir  string
	lock sync.Mutex
	kept map[string]int64
}

func (d *disk) keep(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	d.lock.Lock()
	defer d.lock.Unlock()
	d.kept[filepath.Base(path)] = info.Size()
	return nil
}

func (d *disk) Create(fd levelstorage.FileDesc) (levelstorage.Writer, error) {
	if fd.Type == levelstorage.TypeTable {
		time.Sleep(300 * time.Millisecond) // a slow disk: the full journal is needed for a while
	}
	w, err := d.Storage.Create(fd)
	return &file{Writer: w, disk: d, path: filepath.Join(d.dir, fmt.Sprintf("%06d.%s", fd.Num, map[levelstorage.FileType]string{
		levelstorage.TypeJournal: "log", levelstorage.TypeTable: "ldb", levelstorage.TypeTemp: "tmp",
	}[fd.Type]))}, err
}

type file struct {
	levelstorage.Writer
	disk *disk
	path string
}

func (f *file) Sync() error {
	if err := f.Writer.Sync(); err != nil {
		return err
	}
	if ext := filepath.Ext(f.path); ext != ".log" && ext != ".ldb" {
		return nil // the list of files; it is copied as it is
	}
	return f.disk.keep(f.path)
}

// afterPowerLoss copies what the disk still has.
func (d *disk) afterPowerLoss(t *testing.T) string {
	t.Helper()
	d.lock.Lock()
	defer d.lock.Unlock()
	out := t.TempDir()
	files, err := os.ReadDir(d.dir)
	require.NoError(t, err)
	for _, entry := range files {
		in, err := os.Open(filepath.Join(d.dir, entry.Name()))
		if os.IsNotExist(err) {
			continue
		}
		require.NoError(t, err)
		data, err := io.ReadAll(in)
		require.NoError(t, err)
		require.NoError(t, in.Close())
		if ext := filepath.Ext(entry.Name()); ext == ".log" || ext == ".ldb" {
			data = data[:min(int64(len(data)), d.kept[entry.Name()])]
		}
		require.NoError(t, os.WriteFile(filepath.Join(out, entry.Name()), data, 0o600))
	}
	return out
}

// lostWrites makes many blocks of writes, each closed by a synced record, cuts the power after a record and counts for how many
// blocks the record is there but a write from before it is not.
func lostWrites(t *testing.T, protect bool) (cuts, broken int) {
	t.Helper()
	dir := t.TempDir()
	files, err := levelstorage.OpenFile(dir, false)
	require.NoError(t, err)
	d := &disk{Storage: files, dir: dir, kept: map[string]int64{}}
	level, err := leveldb.Open(d, nil)
	require.NoError(t, err)
	defer level.Close()
	var db dbm.DB = wrap(level)
	if protect {
		db = storage.Durable(db, dir, d.keep)
	}
	const parts, size = 6, 180_000
	for block := range 24 { // 24 MiB: the journal is full five or six times
		for part := range parts {
			batch := db.NewBatch()
			require.NoError(t, batch.Set(fmt.Appendf(nil, "data/%d/%d", block, part), make([]byte, size)))
			require.NoError(t, batch.Write())
		}
		record := db.NewBatch()
		require.NoError(t, record.Set(fmt.Appendf(nil, "record/%d", block), []byte("complete")))
		require.NoError(t, record.WriteSync())

		left, err := leveldb.OpenFile(d.afterPowerLoss(t), nil)
		require.NoError(t, err)
		cuts++
		_, err = left.Get(fmt.Appendf(nil, "record/%d", block), nil)
		require.NoError(t, err, "a synced write must survive")
		for part := range parts {
			if _, err := left.Get(fmt.Appendf(nil, "data/%d/%d", block, part), nil); err != nil {
				broken++
				break
			}
		}
		require.NoError(t, left.Close())
	}
	return cuts, broken
}

// wrap puts an open database into the type of cosmos-db, which can only open files itself.
func wrap(level *leveldb.DB) *dbm.GoLevelDB {
	db := &dbm.GoLevelDB{}
	*(**leveldb.DB)(unsafe.Pointer(db)) = level
	return db
}

func TestARecordNeverOutlivesTheWritesBeforeIt(t *testing.T) {
	cuts, broken := lostWrites(t, true)
	require.Zero(t, broken, "of %d", cuts)
}

// When this fails after an update of goleveldb, the protection may no longer be needed.
func TestTheDefectIsStillInGoleveldb(t *testing.T) {
	cuts, broken := lostWrites(t, false)
	t.Logf("without protection %d of %d losses of power break a block", broken, cuts)
	require.NotZero(t, broken)
}

func TestSmallBatchesAreNotSplit(t *testing.T) {
	batch := storage.Atomic(dbm.NewMemDB(), 1000).NewBatchWithSize(10)
	require.NoError(t, batch.Set([]byte("a"), make([]byte, 900)))
	size, err := batch.GetByteSize()
	require.NoError(t, err)
	require.Zero(t, size)
	require.NoError(t, batch.Set([]byte("b"), make([]byte, 900)))
	size, err = batch.GetByteSize()
	require.NoError(t, err)
	require.Greater(t, size, 1000, "the memory is bounded")
}

func TestOpen(t *testing.T) {
	dir := t.TempDir()
	db, err := storage.Open("x", dbm.GoLevelDBBackend, dir)
	require.NoError(t, err)
	require.NoError(t, db.Set([]byte("a"), []byte("1")))
	require.NoError(t, db.SetSync([]byte("b"), []byte("2")))
	require.NoError(t, db.DeleteSync([]byte("a")))
	require.NoError(t, db.Close())
	db, err = storage.Open("x", dbm.GoLevelDBBackend, dir)
	require.NoError(t, err)
	got, err := db.Get([]byte("b"))
	require.NoError(t, err)
	require.Equal(t, "2", string(got))
	require.NoError(t, db.Close())
}
