package main

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"os"
	"time"
)

func fileMayContainEventsAfterCutoff(path string, info os.FileInfo, cutoff time.Time) bool {
	if cutoff.IsZero() {
		return true
	}
	if info == nil || info.Size() <= 0 {
		return false
	}
	if info.ModTime().Before(cutoff) {
		return false
	}
	lastEvent, ok := latestTimestampFromJSONLTail(path, info.Size())
	if !ok {
		return true
	}
	return !lastEvent.Before(cutoff)
}

func latestTimestampFromJSONLTail(path string, size int64) (time.Time, bool) {
	if size <= 0 {
		return time.Time{}, false
	}
	const maxTailBytes int64 = 256 * 1024
	offset := int64(0)
	if size > maxTailBytes {
		offset = size - maxTailBytes
	}
	f, err := os.Open(path)
	if err != nil {
		return time.Time{}, false
	}
	defer f.Close()
	if offset > 0 {
		if _, err := f.Seek(offset, io.SeekStart); err != nil {
			return time.Time{}, false
		}
	}
	buf, err := io.ReadAll(f)
	if err != nil {
		return time.Time{}, false
	}
	if offset > 0 {
		if newline := bytes.IndexByte(buf, '\n'); newline >= 0 {
			buf = buf[newline+1:]
		} else {
			return time.Time{}, false
		}
	}
	lines := bytes.Split(buf, []byte{'\n'})
	for i := len(lines) - 1; i >= 0; i-- {
		line := bytes.TrimSpace(lines[i])
		if len(line) == 0 {
			continue
		}
		if ts := parseTimestampString(jsonStringField(line, "timestamp")); !ts.IsZero() {
			return ts, true
		}
	}
	return time.Time{}, false
}

func forEachRecentJSONLTailLine(ctx context.Context, path string, fn func([]byte) bool) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}

	const headBytes, tailBytes = 128 * 1024, 512 * 1024
	size := info.Size()
	var tailOffset int64
	if size > headBytes+tailBytes {
		// Retain all head records and only identity metadata in the middle.
		// Bound both reads to the same file size even if a writer appends.
		tailOffset = size - tailBytes
		reader := bufio.NewReaderSize(io.NewSectionReader(f, 0, tailOffset), 64*1024)
		for offset := int64(0); offset < tailOffset; {
			line, consumed, err := readBoundedJSONLLine(ctx, reader, 1024*1024)
			if err == io.EOF {
				break
			}
			if err != nil {
				return err
			}
			line = bytes.TrimSpace(line)
			if len(line) > 0 && (offset < headBytes || jsonlLineLooksLikeTraceMetadata(line)) && !fn(line) {
				return ctx.Err()
			}
			offset += consumed
		}
		// Include the preceding byte so Cut retains a record starting exactly
		// at the tail boundary, but discards a fragment of an earlier record.
		tailOffset--
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	tail, err := io.ReadAll(io.NewSectionReader(f, tailOffset, size-tailOffset))
	if err != nil {
		return err
	}
	if tailOffset > 0 {
		_, tail, _ = bytes.Cut(tail, []byte{'\n'})
	}
	for _, line := range bytes.Split(tail, []byte{'\n'}) {
		if err := ctx.Err(); err != nil {
			return err
		}
		if line = bytes.TrimSpace(line); len(line) > 0 && !fn(line) {
			break
		}
	}
	return ctx.Err()
}

func readBoundedJSONLLine(ctx context.Context, reader *bufio.Reader, maxLineBytes int) ([]byte, int64, error) {
	var line []byte
	var consumed int64
	truncated := false
	for {
		if err := ctx.Err(); err != nil {
			return nil, consumed, err
		}
		chunk, err := reader.ReadSlice('\n')
		if len(chunk) > 0 {
			consumed += int64(len(chunk))
			if !truncated {
				if len(line)+len(chunk) <= maxLineBytes {
					line = append(line, chunk...)
				} else {
					truncated = true
					line = nil
				}
			}
		}
		if err == bufio.ErrBufferFull {
			continue
		}
		if err == io.EOF && consumed > 0 && (truncated || !bytes.HasSuffix(line, []byte{'\n'})) {
			return nil, consumed, err
		}
		return line, consumed, err
	}
}

func jsonlLineLooksLikeTraceMetadata(line []byte) bool {
	return bytes.Contains(line, []byte(`"session_meta"`)) ||
		jsonlLineContainsKey(line, "project") ||
		jsonlLineContainsKey(line, "cwd") ||
		jsonlLineContainsKey(line, "thread_source") ||
		jsonlLineContainsKey(line, "parent_thread_id") ||
		jsonlLineContainsKey(line, "thread_spawn") ||
		jsonlLineContainsKey(line, "agent_nickname") ||
		jsonlLineContainsKey(line, "agent_role") ||
		jsonlLineContainsKey(line, "session_id") ||
		jsonlLineContainsKey(line, "sessionId")
}

func jsonlLineContainsKey(line []byte, key string) bool {
	raw := `"` + key + `"`
	return bytes.Contains(line, []byte(raw+`:`)) ||
		bytes.Contains(line, []byte(raw+` :`))
}

func forEachJSONLLine(ctx context.Context, path string, fn func([]byte) bool) error {
	return forEachJSONLLineFromOffset(ctx, path, 0, fn)
}

func forEachJSONLLineFromOffset(ctx context.Context, path string, offset int64, fn func([]byte) bool) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if offset > 0 {
		if _, err := f.Seek(offset, io.SeekStart); err != nil {
			return err
		}
	}
	reader := bufio.NewReaderSize(f, 64*1024)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		line, readErr := reader.ReadBytes('\n')
		if len(line) > 0 {
			line = bytes.TrimSpace(line)
			if len(line) > 0 {
				if !fn(line) {
					return ctx.Err()
				}
			}
		}
		if readErr == io.EOF {
			return ctx.Err()
		}
		if readErr != nil {
			return readErr
		}
	}
}

func fileEndsWithNewline(path string, size int64) bool {
	if size <= 0 {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	if _, err := f.Seek(size-1, io.SeekStart); err != nil {
		return false
	}
	var last [1]byte
	if _, err := io.ReadFull(f, last[:]); err != nil {
		return false
	}
	return last[0] == '\n'
}
