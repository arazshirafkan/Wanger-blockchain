// Package storage makes the database of the application survive a crash and a loss of power.
//
// The SDK writes a block in many steps and then a record that says "this block is complete". Two things can go wrong with the
// libraries below it. Both are described as U5 and U7 in docs/security/UPSTREAM_REPORTS.md.
//
//  1. iavl splits the changes of a store after 100,000 bytes. A crash between the parts leaves half a version behind.
//  2. goleveldb closes a full journal without asking the disk to keep it. After a loss of power the record can be there while
//     changes from before it are missing.
//
// Nothing in here changes what the application computes, only when it reaches the disk.
package storage

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	dbm "github.com/cosmos/cosmos-db"
)

// DefaultAtomicLimit is the size up to which the changes of one store in one block are one write. It only bounds the memory.
const DefaultAtomicLimit = 64 << 20

// Atomic keeps iavl from splitting a batch below the limit.
func Atomic(db dbm.DB, limit int) dbm.DB { return &atomicDB{DB: db, limit: limit} }

type atomicDB struct {
	dbm.DB
	limit int
}

func (d *atomicDB) NewBatch() dbm.Batch { return &atomicBatch{Batch: d.DB.NewBatch(), limit: d.limit} }

func (d *atomicDB) NewBatchWithSize(size int) dbm.Batch {
	return &atomicBatch{Batch: d.DB.NewBatchWithSize(size), limit: d.limit}
}

type atomicBatch struct {
	dbm.Batch
	limit int
}

// GetByteSize is what iavl asks before it splits.
func (b *atomicBatch) GetByteSize() (int, error) {
	size, err := b.Batch.GetByteSize()
	if err != nil || size > b.limit {
		return size, err
	}
	return 0, nil
}

// Open opens a database of the node. In a goleveldb a synced write then also covers all writes before it.
func Open(name string, backend dbm.BackendType, dir string) (dbm.DB, error) {
	db, err := dbm.NewDB(name, backend, dir)
	if err != nil || backend != dbm.GoLevelDBBackend {
		return db, err
	}
	return Durable(db, filepath.Join(dir, name+dbm.DBFileSuffix), syncFile), nil
}

// Durable is the part of Open that a test can watch.
func Durable(db dbm.DB, dir string, sync func(path string) error) dbm.DB {
	return &durableDB{DB: db, dir: dir, sync: sync}
}

type durableDB struct {
	dbm.DB
	dir  string
	sync func(string) error
}

// syncJournals makes the disk keep every journal. A journal that is gone was replaced by a table, which goleveldb syncs itself.
func (d *durableDB) syncJournals() error {
	journals, err := filepath.Glob(filepath.Join(d.dir, "*.log"))
	if err != nil {
		return err
	}
	for _, path := range journals {
		if err := d.sync(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("sync %s: %w", path, err)
		}
	}
	return nil
}

func syncFile(path string) error {
	file, err := os.OpenFile(path, os.O_RDWR, 0) //nolint:gosec // a file of the database directory
	if err != nil {
		return err
	}
	return errors.Join(file.Sync(), file.Close())
}

func (d *durableDB) SetSync(key, value []byte) error {
	if err := d.syncJournals(); err != nil {
		return err
	}
	return d.DB.SetSync(key, value)
}

func (d *durableDB) DeleteSync(key []byte) error {
	if err := d.syncJournals(); err != nil {
		return err
	}
	return d.DB.DeleteSync(key)
}

func (d *durableDB) NewBatch() dbm.Batch { return &durableBatch{Batch: d.DB.NewBatch(), db: d} }

func (d *durableDB) NewBatchWithSize(size int) dbm.Batch {
	return &durableBatch{Batch: d.DB.NewBatchWithSize(size), db: d}
}

type durableBatch struct {
	dbm.Batch
	db *durableDB
}

func (b *durableBatch) WriteSync() error {
	if err := b.db.syncJournals(); err != nil {
		return err
	}
	return b.Batch.WriteSync()
}
