package engine

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
)

type fileStamp struct {
	size, modified int64
	present        bool
}

func stampOf(home, name string) fileStamp {
	st, err := os.Stat(filepath.Join(home, name))
	if err != nil {
		return fileStamp{}
	}
	return fileStamp{st.Size(), st.ModTime().UnixNano(), true}
}

// Session titles and billing overrides change independently. Reading them
// under the writer lock lets all log refreshes reuse immutable maps until
// the relevant file changes. A SQLite write can touch only the WAL.
type metadata struct {
	index, db, wal fileStamp
	titles         map[string]string
	changes        map[string][]tierChange
}

func (m *metadata) read(home string, old metadata, force bool) {
	if m.index.present {
		m.titles = old.titles
		if force || m.index != old.index || m.titles == nil {
			m.titles = readTitles(home)
		}
	}
	if m.db.present {
		m.changes = old.changes
		if force || m.db != old.db || m.wal != old.wal || m.changes == nil {
			m.changes = tiers(home)
		}
	}
}

// Only single-file sessions can be reused by file identity. Parent and fork
// evidence must always be resolved against the current set of files.
type cachedSession struct {
	merged *logFile
	record entry
	tiers  []tierChange
	title  string
}

func (a *Engine) addLocal(pub *publication, meta metadata, files []*logFile, keep map[*logFile]cachedSession) error {
	changes, titles := meta.changes, meta.titles
	unique := make(map[string]*logFile, len(files))
	for _, file := range files {
		if _, dup := unique[file.ID]; dup {
			unique[file.ID] = nil
		} else {
			unique[file.ID] = file
		}
	}
	pending := make([]*logFile, 0, len(files))
	byID := make(map[string]*logFile, len(unique))
	for _, file := range files {
		old, ok := a.localCache[file]
		if ok && unique[file.ID] != nil && slices.Equal(old.tiers, changes[file.ID]) {
			byID[file.ID] = old.merged
		} else {
			pending = append(pending, file)
		}
	}
	if len(pending) > 0 {
		maps.Copy(byID, merge(pending, changes))
	}
	for _, id := range slices.Sorted(maps.Keys(byID)) {
		raw, f := unique[id], byID[id]
		old := a.localCache[raw]
		title := titles[id]
		if old.merged == f && old.title == title && !f.Agent && f.Fork == "" {
			pub.local = append(pub.local, old.record.d)
			pub.records = append(pub.records, old.record)
			keep[raw] = old
			continue
		}
		d, err := a.price.normalize(f, byID)
		if err != nil {
			return err
		}
		if title != "" {
			d.Title = title
		}
		pub.local = append(pub.local, d)
		pub.include(d, true)
		if raw != nil {
			keep[raw] = cachedSession{merged: f, record: pub.records[len(pub.records)-1], tiers: changes[id], title: title}
		}
	}
	return nil
}
