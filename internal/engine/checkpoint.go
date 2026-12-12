package engine

import (
	"bufio"
	"encoding/binary"
	"encoding/gob"
	"hash/crc32"
	"io"
	"maps"
	"os"
)

// The index is reconstructible. Keep one base file and one bounded set of
// changed files. This avoids rewriting months of history on every new turn.
// An interrupted replacement cannot pair an old patch with a new base.
type checkpoint struct {
	path    string
	base    string
	changed map[string]*logFile
}

// Older cached rows lack CLI versions, timing fields and malformed line counts.
// Invalidate both the base and the delta when parsing changes.
const parserVersion = 2

type cacheHeader struct {
	Parser     int
	Generation string
	Count      int
}

func readRecords(path string) (string, map[string]*logFile) {
	f, err := os.Open(path)
	if err != nil {
		return "", nil
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.Size() < 4 {
		return "", nil
	}
	h := crc32.NewIEEE()
	data := bufio.NewReaderSize(io.TeeReader(io.LimitReader(f, st.Size()-4), h), 64<<10)
	d := gob.NewDecoder(data)
	var header cacheHeader
	if d.Decode(&header) != nil || header.Parser != parserVersion || header.Generation == "" || header.Count < 0 {
		return "", nil
	}
	rows := map[string]*logFile{}
	for range header.Count {
		var record logFile
		if d.Decode(&record) != nil || record.Path == "" || record.Size < 0 {
			return "", nil
		}
		rows[record.Path] = &record
	}
	if len(rows) != header.Count {
		return "", nil
	}
	var sum [4]byte
	if _, err := data.ReadByte(); err != io.EOF {
		return "", nil
	}
	if _, err := io.ReadFull(f, sum[:]); err != nil || h.Sum32() != binary.BigEndian.Uint32(sum[:]) {
		return "", nil
	}
	return header.Generation, rows
}

func writeRecords(path, id string, rows map[string]*logFile) error {
	// A cache can always be reconstructed after a crash. Close and rename it
	// atomically without forcing a device flush for every added token event.
	// Snapshots and user preferences still go through durable atomicFile.
	return replaceFile(path, false, func(w io.Writer) error {
		h := crc32.NewIEEE()
		enc := gob.NewEncoder(io.MultiWriter(w, h))
		if err := enc.Encode(cacheHeader{Parser: parserVersion, Generation: id, Count: len(rows)}); err != nil {
			return err
		}
		// One record per gob message bounds the encoder's staging buffer.
		for _, row := range rows {
			if err := enc.Encode(row); err != nil {
				return err
			}
		}
		var sum [4]byte
		binary.BigEndian.PutUint32(sum[:], h.Sum32())
		_, err := w.Write(sum[:])
		return err
	})
}

func (c *checkpoint) restore(path string) map[string]*logFile {
	*c = checkpoint{path: path, changed: make(map[string]*logFile)}
	id, rows := readRecords(path)
	if rows == nil {
		return make(map[string]*logFile)
	}
	c.base = id
	if generation, patch := readRecords(path + ".delta"); generation == id {
		c.changed = patch
		maps.Copy(rows, patch)
	}
	return rows
}

func (c *checkpoint) save(previous, next map[string]*logFile, revision string, force bool) error {
	replace := force || c.base == ""
	for key := range previous {
		if next[key] == nil {
			replace = true
			break
		}
	}
	for key, file := range next {
		if previous[key] != file {
			c.changed[key] = file
		}
	}
	if replace || len(c.changed) > len(next)/4 {
		if err := writeRecords(c.path, revision, next); err != nil {
			c.base = ""
			return err
		}
		c.base = revision
		clear(c.changed)
		_ = os.Remove(c.path + ".delta")
		return nil
	}
	return writeRecords(c.path+".delta", c.base, c.changed)
}
