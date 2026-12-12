package main

import (
	"bufio"
	"bytes"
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

func forEachRecentJSONLTailLine(path string, fn func([]byte) bool) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	return forEachJSONLHeadTailLine(path, info.Size(), 128*1024, 512*1024, fn)
}

func forEachJSONLTailLine(path string, size, maxTailBytes int64, fn func([]byte) bool) error {
	if size <= 0 {
		return nil
	}
	if maxTailBytes <= 0 {
		maxTailBytes = 256 * 1024
	}
	offset := int64(0)
	if size > maxTailBytes {
		offset = size - maxTailBytes
	}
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
	buf, err := io.ReadAll(f)
	if err != nil {
		return err
	}
	if offset > 0 {
		if newline := bytes.IndexByte(buf, '\n'); newline >= 0 {
			buf = buf[newline+1:]
		} else {
			return nil
		}
	}
	for _, line := range bytes.Split(buf, []byte{'\n'}) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		if !fn(line) {
			return nil
		}
	}
	return nil
}

func forEachJSONLHeadTailLine(path string, size, maxHeadBytes, maxTailBytes int64, fn func([]byte) bool) error {
	if size <= 0 {
		return nil
	}
	if maxHeadBytes <= 0 {
		maxHeadBytes = 64 * 1024
	}
	if maxTailBytes <= 0 {
		maxTailBytes = 256 * 1024
	}
	if size <= maxHeadBytes+maxTailBytes {
		return forEachJSONLTailLine(path, size, size, fn)
	}
	tailOffset := size - maxTailBytes
	if err := forEachJSONLHeadSelectedLine(path, tailOffset, maxHeadBytes, fn); err != nil {
		return err
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	if _, err := f.Seek(tailOffset, io.SeekStart); err != nil {
		return err
	}
	tail, err := io.ReadAll(f)
	if err != nil {
		return err
	}
	if newline := bytes.IndexByte(tail, '\n'); newline >= 0 {
		tail = tail[newline+1:]
	} else {
		return nil
	}
	for _, line := range bytes.Split(tail, []byte{'\n'}) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		if !fn(line) {
			return nil
		}
	}
	return nil
}

func forEachJSONLHeadSelectedLine(path string, limit, fullBytes int64, fn func([]byte) bool) error {
	if limit <= 0 {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	reader := bufio.NewReaderSize(io.NewSectionReader(f, 0, limit), 64*1024)
	var offset int64
	for offset < limit {
		lineStart := offset
		line, consumed, err := readBoundedJSONLLine(reader, 1024*1024)
		offset += consumed
		line = bytes.TrimSpace(line)
		if len(line) > 0 && (lineStart < fullBytes || jsonlLineLooksLikeTraceMetadata(line)) {
			if !fn(line) {
				return nil
			}
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if consumed == 0 {
			return nil
		}
	}
	return nil
}

func readBoundedJSONLLine(reader *bufio.Reader, maxLineBytes int) ([]byte, int64, error) {
	var line []byte
	var consumed int64
	truncated := false
	for {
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

func forEachJSONLLine(path string, fn func([]byte) bool) error {
	return forEachJSONLLineFromOffset(path, 0, fn)
}

func forEachJSONLLineFromOffset(path string, offset int64, fn func([]byte) bool) error {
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
		line, readErr := reader.ReadBytes('\n')
		if len(line) > 0 {
			line = bytes.TrimSpace(line)
			if len(line) > 0 {
				if !fn(line) {
					return nil
				}
			}
		}
		if readErr == io.EOF {
			return nil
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
