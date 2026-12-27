package engine

import (
	"cmp"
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

// Each parsed file is immutable. Use the first file as a lookup key, then
// compare every part of a resumed session before reusing its merged history.
type cachedSession struct {
	parts          []*logFile
	merged, parent *logFile
	record         entry
	tiers          []tierChange
	title          string
}

func (a *Engine) addLocal(pub *publication, meta metadata, files []*logFile, keep map[*logFile]cachedSession) error {
	groups := make(map[string][]*logFile, len(files))
	for _, file := range files {
		groups[file.ID] = append(groups[file.ID], file)
	}
	byID := make(map[string]*logFile, len(groups))
	for id, parts := range groups {
		slices.SortFunc(parts, func(a, b *logFile) int {
			return cmp.Or(cmp.Compare(a.Start, b.Start), cmp.Compare(a.Path, b.Path))
		})
		old := a.localCache[parts[0]]
		if slices.Equal(old.parts, parts) && slices.Equal(old.tiers, meta.changes[id]) {
			byID[id] = old.merged
		} else {
			byID[id] = merge(parts, meta.changes[id])
		}
	}
	for _, id := range slices.Sorted(maps.Keys(byID)) {
		parts, f := groups[id], byID[id]
		raw := parts[0]
		old := a.localCache[raw]
		title := meta.titles[id]
		// A child depends on the parent's events and tiers, even if its own
		// log did not change. This also catches a missing parent reappearing.
		parent := byID[cmp.Or(f.Fork, f.Parent)]
		if old.merged == f && old.title == title && old.parent == parent {
			pub.local = append(pub.local, old.record.d)
			pub.records = append(pub.records, old.record)
			keep[raw] = old
			continue
		}
		d, err := a.price.normalize(f, parent)
		if err != nil {
			return err
		}
		if title != "" {
			d.Title = title
		}
		pub.local = append(pub.local, d)
		pub.include(d, true)
		keep[raw] = cachedSession{
			parts: parts, merged: f, parent: parent,
			record: pub.records[len(pub.records)-1], tiers: meta.changes[id], title: title,
		}
	}
	return nil
}
