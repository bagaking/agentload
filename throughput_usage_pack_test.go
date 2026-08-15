package main

import (
	"agentload/internal/historyfile"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	bolt "go.etcd.io/bbolt"
)

func usagePackFixture(t *testing.T) (*bolt.DB, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "usage.bbolt")
	db, err := bolt.Open(path, 0600, &bolt.Options{PageSize: 16384})
	if err != nil {
		t.Fatal(err)
	}
	err = db.Update(func(tx *bolt.Tx) error {
		root, err := tx.CreateBucket(replaySources)
		if err != nil {
			return err
		}
		if err = root.SetSequence(123); err != nil {
			return err
		}
		for i := 0; i < 300; i++ {
			b, err := root.CreateBucket([]byte(fmt.Sprintf("source-%04d", i)))
			if err != nil {
				return err
			}
			if err = b.SetSequence(uint64(i)); err != nil {
				return err
			}
			for _, name := range [][]byte{replayMinutes, replayMessages} {
				child, err := b.CreateBucket(name)
				if err != nil {
					return err
				}
				for j := 0; j < 30; j++ {
					if err = child.Put([]byte(fmt.Sprintf("entry-%04d\x00", j)), []byte(fmt.Sprintf("{%d:%d}", i, j))); err != nil {
						return err
					}
				}
			}
			if err = b.Put(replayMeta, bytes.Repeat([]byte("native checkpoint"), 40)); err != nil {
				return err
			}
		}
		opaque, err := tx.CreateBucket([]byte("opaque-future-state"))
		if err != nil {
			return err
		}
		if err = opaque.SetSequence(^uint64(0)); err != nil {
			return err
		}
		return opaque.Put([]byte{0, 255, 1}, []byte{})
	})
	if err != nil {
		db.Close()
		t.Fatal(err)
	}
	return db, path
}

func TestThroughputUsagePackPreservesCompleteTreeAndReopens(t *testing.T) {
	src, path := usagePackFixture(t)
	before, err := usageTreeDigest(context.Background(), src)
	if err != nil {
		t.Fatal(err)
	}
	var peaks []uint64
	dst, err := packUsagePages(context.Background(), src, func(_ string, additional uint64) error {
		peaks = append(peaks, additional)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if dst.Info().PageSize != usagePageSize || len(peaks) != 2 || peaks[0] == 0 || peaks[1] != 0 {
		t.Fatal("page transition/budget", dst.Info(), peaks)
	}
	after, err := usageTreeDigest(context.Background(), dst)
	if err != nil || before != after {
		t.Fatal("changed full ledger", err)
	}
	dst.Close()
	reopened, err := openUsageDB(path)
	if err != nil {
		t.Fatal(err)
	}
	dst, err = packUsagePages(context.Background(), reopened, func(string, uint64) error { t.Fatal("repeated packing"); return nil })
	if err != nil {
		t.Fatal(err)
	}
	dst.Close()
	if _, err = os.Stat(path + ".pages-4096"); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("old physical shadow remains", err)
	}
}

func TestThroughputUsagePackFailureRetainsOriginalAndCanRedo(t *testing.T) {
	for _, failure := range []string{"cancel-before", "capacity-before", "cancel-after", "capacity-after", "rename"} {
		t.Run(failure, func(t *testing.T) {
			src, path := usagePackFixture(t)
			original, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if failure == "cancel-before" {
				cancel()
			}
			calls := 0
			_, err = packUsagePages(ctx, src, func(string, uint64) error {
				calls++
				if failure == "capacity-before" || failure == "capacity-after" && calls == 2 {
					return historyfile.ErrStorageBudget
				}
				if calls == 2 && failure == "cancel-after" {
					cancel()
				}
				if calls == 2 && failure == "rename" {
					return os.Rename(path+".pages-4096", path+".test-interrupted-shadow")
				}
				return nil
			})
			if err == nil {
				t.Fatal("published failed transition")
			}
			after, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(original, after) {
				t.Fatal("failure changed original ledger", err)
			}
			reopened, err := openUsageDB(path)
			if err != nil {
				t.Fatal(err)
			}
			packed, err := packUsagePages(context.Background(), reopened, func(string, uint64) error { return nil })
			if err != nil {
				t.Fatal("redo failed", err)
			}
			packed.Close()
		})
	}
}

func TestThroughputUsagePackRejectsChangedFactsAndSequences(t *testing.T) {
	for _, change := range []string{"value", "sequence"} {
		t.Run(change, func(t *testing.T) {
			src, _ := usagePackFixture(t)
			defer src.Close()
			dst, err := openUsageDB(filepath.Join(t.TempDir(), "packed.bbolt"))
			if err != nil {
				t.Fatal(err)
			}
			defer dst.Close()
			if err = bolt.Compact(dst, src, 256*1024); err != nil {
				t.Fatal(err)
			}
			err = dst.Update(func(tx *bolt.Tx) error {
				b := tx.Bucket(replaySources)
				if change == "sequence" {
					return b.SetSequence(124)
				}
				return b.Bucket([]byte("source-0000")).Put(replayMeta, []byte("changed"))
			})
			if err != nil {
				t.Fatal(err)
			}
			if err = verifyUsageTrees(context.Background(), src, dst); err == nil {
				t.Fatal("accepted different native state")
			}
		})
	}
}

func TestThroughputUsagePackDenseInlineBudget(t *testing.T) {
	path := filepath.Join(t.TempDir(), "usage.bbolt")
	src, err := bolt.Open(path, 0600, &bolt.Options{PageSize: 16384})
	if err != nil {
		t.Fatal(err)
	}
	src.AllocSize = 4096
	err = src.Update(func(tx *bolt.Tx) error {
		root, e := tx.CreateBucket(replaySources)
		if e != nil {
			return e
		}
		root.FillPercent = 1
		for i := 0; i < 40000; i++ {
			b, e := root.CreateBucket([]byte(fmt.Sprintf("%05d", i)))
			if e != nil {
				return e
			}
			if e = b.Put([]byte("v"), bytes.Repeat([]byte{1}, 1100)); e != nil {
				return e
			}
		}
		return nil
	})
	if err != nil {
		src.Close()
		t.Fatal(err)
	}
	before, err := os.Stat(path)
	if err != nil {
		src.Close()
		t.Fatal(err)
	}
	var budget uint64
	dst, err := packUsagePages(context.Background(), src, func(_ string, peak uint64) error {
		if peak > 0 {
			budget = peak
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	dst.Close()
	after, err := os.Stat(path)
	if err != nil || after.Size() <= 2*before.Size()+32*1024*1024 || uint64(after.Size()) > budget {
		t.Fatal("inline promotion counterexample/budget", before.Size(), after, budget, err)
	}
}

func TestThroughputUsagePackCancelledCurrentLayout(t *testing.T) {
	db, err := openUsageDB(filepath.Join(t.TempDir(), "usage.bbolt"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = packUsagePages(ctx, db, func(string, uint64) error { t.Fatal("cancelled budget"); return nil }); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled current layout returned success", err)
	}
}
