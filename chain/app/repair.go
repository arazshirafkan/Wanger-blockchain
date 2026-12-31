package app

import (
	"encoding/binary"
	"errors"
	"fmt"
	"slices"

	dbm "github.com/cosmos/cosmos-db"
	"github.com/cosmos/iavl"

	"cosmossdk.io/log/v2"

	"github.com/cosmos/cosmos-sdk/store/v2/rootmulti"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	"github.com/cosmos/cosmos-sdk/store/v2/wrapper"

	"github.com/arazshirafkan/Wanger-blockchain/chain/storage"
)

// atomicLimit is a variable only for the tests of the repair, which need stores that are written in several parts.
var atomicLimit = storage.DefaultAtomicLimit

// errInconsistent means that a crash cannot explain what is on the disk. Nothing was changed.
var errInconsistent = errors.New("the database is damaged, and the repair of an interrupted block does not apply. " +
	"Nothing was changed. Restore a backup or a snapshot: docs/operations/BACKUP_AND_RESTORE.md")

// repairInterruptedCommit removes what a node wrote of a block before it died inside the commit.
//
// A block counts from the moment its commit info is written, which is the last step. The stores are written before that, one after
// the other. iavl v1.2.9 takes a version for complete as soon as one node of it is on the disk, and then refuses to write it
// again: the node could never start again. CometBFT hands in the block once more. See U5 in docs/security/UPSTREAM_REPORTS.md.
//
// It removes one block at most, the one after the last complete block. A crash cannot leave more than that. Everything else is damage,
// and it refuses to touch it.
func repairInterruptedCommit(db dbm.DB, logger log.Logger, keys map[string]*storetypes.KVStoreKey, disableFastNode bool) error {
	height, err := committedHeight(db)
	if err != nil {
		return err
	}
	committed := map[string][]byte{}
	if height > 0 {
		info, err := rootmulti.NewStore(db, log.NewNopLogger()).GetCommitInfo(height)
		if err != nil {
			return fmt.Errorf("commit info of height %d: %w: %w", height, err, errInconsistent)
		}
		for _, store := range info.StoreInfos {
			committed[store.Name] = store.CommitId.Hash
		}
	}
	names := make([]string, 0, len(keys))
	for name := range keys {
		names = append(names, name)
	}
	slices.Sort(names)

	// Look at all stores before the first change.
	var later []string
	for _, name := range names {
		newest, err := newestVersion(storeData(db, name))
		if err != nil {
			return fmt.Errorf("store %s: %w", name, err)
		}
		hash, old := committed[name]
		switch {
		case height > 0 && newest > height+1:
			return fmt.Errorf("store %s has version %d, but the last complete block is %d: %w", name, newest, height, errInconsistent)
		case old && newest < height:
			return fmt.Errorf("store %s ends at version %d, but block %d is marked as complete: %w", name, newest, height, errInconsistent)
		case old:
			if err := checkRoot(storeData(db, name), height, hash); err != nil {
				return fmt.Errorf("store %s: %w: %w", name, err, errInconsistent)
			}
			if newest > height {
				later = append(later, name)
			}
		case newest > height || (newest == 0 && !isEmpty(storeData(db, name))):
			// New with an upgrade or on a new chain: it has no complete version at all.
			later = append(later, name)
		}
	}
	for _, name := range later {
		data := storeData(db, name)
		if _, old := committed[name]; old {
			tree := iavl.NewMutableTree(wrapper.NewDBWrapper(data), 10_000, disableFastNode, log.NewNopLogger())
			err = tree.LoadVersionForOverwriting(height)
		} else {
			err = dropAll(data)
		}
		if err != nil {
			return fmt.Errorf("store %s: %w", name, err)
		}
		logger.Warn("removed an unfinished block from a store", "store", name, "committed_height", height)
	}
	return nil
}

func storeData(db dbm.DB, name string) dbm.DB { return dbm.NewPrefixDB(db, []byte("s/k:"+name+"/")) }

// committedHeight is the last complete block. Without that record there must be no sign of a complete block either.
func committedHeight(db dbm.DB) (int64, error) {
	record, err := db.Get([]byte("s/latest"))
	if err != nil {
		return 0, err
	}
	if record != nil {
		// The SDK panics on a record that it cannot read, and takes any number that it can.
		height, err := readHeight(db)
		if err != nil || height <= 0 {
			return 0, fmt.Errorf("the record of the last block is not readable: %w", errInconsistent)
		}
		return height, nil
	}
	it, err := db.Iterator([]byte("s/0"), []byte("s/:")) // s/<height> is the commit info of a block
	if err != nil {
		return 0, err
	}
	defer func() { _ = it.Close() }()
	if it.Valid() {
		return 0, fmt.Errorf("the record of the last block is missing, but there are complete blocks: %w", errInconsistent)
	}
	return 0, it.Error()
}

func readHeight(db dbm.DB) (height int64, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%v", r)
		}
	}()
	return rootmulti.GetLatestVersion(db), nil
}

// newestVersion reads the version of the newest node: the keys of iavl are 's', the version and a number. 0: there is no node.
func newestVersion(data dbm.DB) (int64, error) {
	it, err := data.ReverseIterator([]byte{'s'}, []byte{'s' + 1})
	if err != nil {
		return 0, err
	}
	defer func() { _ = it.Close() }()
	if !it.Valid() {
		return 0, it.Error()
	}
	key := it.Key()
	if len(key) != 13 {
		return 0, fmt.Errorf("a key of %d bytes: %w", len(key), errInconsistent)
	}
	version := binary.BigEndian.Uint64(key[1:9])
	if version > 1<<62 {
		return 0, fmt.Errorf("version %d: %w", version, errInconsistent)
	}
	return int64(version), nil
}

func isEmpty(data dbm.DB) bool {
	it, err := data.Iterator(nil, nil)
	if err != nil {
		return false
	}
	defer func() { _ = it.Close() }()
	return !it.Valid()
}

// checkRoot compares the root of the last complete block with the hash that the block recorded.
func checkRoot(data dbm.DB, height int64, want []byte) error {
	tree := iavl.NewMutableTree(wrapper.NewDBWrapper(data), 0, true, log.NewNopLogger())
	if _, err := tree.LoadVersion(height); err != nil {
		return err
	}
	if got := tree.Hash(); !slices.Equal(got, want) {
		return fmt.Errorf("the state of block %d has the hash %X instead of %X", height, got, want)
	}
	return nil
}

func dropAll(data dbm.DB) error {
	for {
		var found [][]byte
		it, err := data.Iterator(nil, nil)
		if err != nil {
			return err
		}
		for ; it.Valid() && len(found) < 10_000; it.Next() {
			found = append(found, slices.Clone(it.Key()))
		}
		if err := errors.Join(it.Error(), it.Close()); err != nil {
			return err
		}
		if len(found) == 0 {
			return nil
		}
		for _, key := range found {
			if err := data.Delete(key); err != nil {
				return err
			}
		}
	}
}
