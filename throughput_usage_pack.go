package main

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"hash"
	"os"
	"path/filepath"
	"time"

	bolt "go.etcd.io/bbolt"
)

const usagePageSize = 4096

func openUsageDB(path string) (*bolt.DB, error) {
	return bolt.Open(path, 0600, &bolt.Options{PageSize: usagePageSize, Timeout: 200 * time.Millisecond})
}

// The runtime history owner is held throughout. No replay writer receives this
// handle until the physical transition finishes. The original is the recovery
// point; a partial sibling is never read as a ledger and can be redone.
func packUsagePages(ctx context.Context, src *bolt.DB, capacity func(string, uint64) error) (*bolt.DB, error) {
	path := src.Path()
	fail := func(err error) (*bolt.DB, error) { _ = src.Close(); return nil, err }
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	if src.Info().PageSize == usagePageSize {
		return src, nil
	}
	if src.Info().PageSize < usagePageSize {
		return fail(errors.New("unsupported usage page expansion; original preserved"))
	}
	before, err := os.Stat(path)
	if err != nil {
		return fail(err)
	}
	if before.Size() < 0 || uint64(before.Size()) > (^uint64(0)-64*1024*1024)/8 {
		return fail(errors.New("usage packing peak size overflow; original preserved"))
	}
	// A >1KiB inline bucket can become a whole 4KiB page. Allow fourfold
	// padding, twice that for COW, and the growth tail; this is a peak admission
	// budget, not a predicted final size. Compact has no capacity/cancel callback.
	if err = capacity(path, 8*uint64(before.Size())+64*1024*1024); err != nil {
		return fail(err)
	}
	shadow := path + ".pages-4096"
	if info, e := os.Lstat(shadow); e == nil {
		if !info.Mode().IsRegular() {
			return fail(errors.New("usage packing shadow is not a regular file; preserved"))
		}
		if err = os.Remove(shadow); err != nil {
			return fail(err)
		}
	} else if !errors.Is(e, os.ErrNotExist) {
		return fail(e)
	}
	dst, err := openUsageDB(shadow)
	if err != nil {
		return fail(err)
	}
	defer dst.Close()
	if err = usageTreeCheck(ctx, src); err == nil {
		err = bolt.Compact(dst, src, 256*1024)
	}
	if err == nil {
		err = ctx.Err()
	}
	if err == nil {
		err = verifyUsageTrees(ctx, src, dst)
	}
	if err == nil {
		err = capacity(path, 0)
	}
	if err == nil {
		err = dst.Sync()
	}
	if err != nil {
		return fail(err)
	}
	if err = dst.Close(); err != nil {
		return fail(err)
	}
	after, err := os.Stat(path)
	if err != nil {
		return fail(err)
	}
	if !os.SameFile(before, after) || before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) {
		return fail(errors.New("usage packing input changed; original preserved"))
	}
	if err = ctx.Err(); err != nil {
		return fail(err)
	}
	if err = src.Close(); err != nil {
		return nil, err
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	// Once replacement begins, finish its durability boundary despite cancel.
	if err = os.Rename(shadow, path); err != nil {
		return nil, err
	}
	if err = syncDir(filepath.Dir(path)); err != nil {
		return nil, err
	}
	return openUsageDB(path)
}

func usageTreeCheck(ctx context.Context, db *bolt.DB) error {
	return db.View(func(tx *bolt.Tx) error {
		var first error
		// Check produces on a goroutine; drain it even after the first failure.
		for err := range tx.Check() {
			if first == nil {
				first = err
			}
		}
		if first != nil {
			return first
		}
		return ctx.Err()
	})
}

func usageTreeDigest(ctx context.Context, db *bolt.DB) ([sha256.Size]byte, error) {
	h := sha256.New()
	field := func(value []byte) { usageDigestUint(h, uint64(len(value))); _, _ = h.Write(value) }
	var walk func([]byte, *bolt.Bucket) error
	walk = func(name []byte, b *bolt.Bucket) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		_, _ = h.Write([]byte{'b'})
		field(name)
		usageDigestUint(h, b.Sequence())
		err := b.ForEach(func(key, value []byte) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if value == nil {
				return walk(key, b.Bucket(key))
			}
			_, _ = h.Write([]byte{'v'})
			field(key)
			field(value)
			return nil
		})
		_, _ = h.Write([]byte{'e'})
		return err
	}
	err := db.View(func(tx *bolt.Tx) error { return tx.ForEach(walk) })
	var sum [sha256.Size]byte
	copy(sum[:], h.Sum(nil))
	return sum, err
}

func usageDigestUint(h hash.Hash, n uint64) {
	var bytes [8]byte
	binary.BigEndian.PutUint64(bytes[:], n)
	_, _ = h.Write(bytes[:])
}

func verifyUsageTrees(ctx context.Context, src, dst *bolt.DB) error {
	if err := usageTreeCheck(ctx, dst); err != nil {
		return err
	}
	a, err := usageTreeDigest(ctx, src)
	if err != nil {
		return err
	}
	b, err := usageTreeDigest(ctx, dst)
	if err == nil && a != b {
		err = fmt.Errorf("usage packing changed native ledger facts; original preserved")
	}
	return err
}
