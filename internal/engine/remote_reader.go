package engine

import (
	"encoding/json"
	"errors"
	"io"
	"os"

	. "github.com/luyh7/codex-usage-dashboard/internal/model"
)

// The on-disk v1 format repeats every summary inside details_by_uid. For
// indexing we can read only detail-specific fields there. This both avoids
// decoding long strings twice and bounds decoder buffering to one record.
// The lossless importer still preserves the original JSON for both sections.
type remoteIndex struct {
	device   Device
	imported string
	usage    Usage
	rows     []*Detail
	extra    map[string]*SessionData
}

func fields(dec *json.Decoder, read func(string) error) error {
	if err := delimiter(dec, '{'); err != nil {
		return err
	}
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return err
		}
		name, ok := t.(string)
		if !ok {
			return errors.New("missing object key")
		}
		if err := read(name); err != nil {
			return err
		}
	}
	return delimiter(dec, '}')
}
func delimiter(dec *json.Decoder, want json.Delim) error {
	token, err := dec.Token()
	if err != nil {
		return err
	}
	if token != want {
		return errors.New("invalid snapshot structure")
	}
	return nil
}

func (s *remoteIndex) readData(dec *json.Decoder) error {
	return fields(dec, func(key string) error {
		switch key {
		case "summary":
			var summary struct{ Usage Usage }
			if err := dec.Decode(&summary); err != nil {
				return err
			}
			s.usage = summary.Usage
			return nil
		case "sessions":
			if err := delimiter(dec, '['); err != nil {
				return err
			}
			s.rows = []*Detail{}
			ids := map[string]bool{}
			for dec.More() {
				row := new(Detail)
				if err := dec.Decode(&row.Session); err != nil {
					return err
				}
				if row.UID == "" || ids[row.UID] || !row.Usage.Valid() {
					return errors.New("invalid session identity or counter")
				}
				ids[row.UID] = true
				s.rows = append(s.rows, row)
			}
			return delimiter(dec, ']')
		case "details_by_uid":
			s.extra = make(map[string]*SessionData, len(s.rows))
			return fields(dec, func(uid string) error {
				var payload *SessionData
				if err := dec.Decode(&payload); err != nil {
					return err
				}
				s.extra[uid] = payload
				return nil
			})
		default:
			return dec.Decode(new(json.RawMessage))
		}
	})
}
func (s *remoteIndex) load(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	var kind string
	var version int
	d := json.NewDecoder(f)
	err = fields(d, func(key string) error {
		switch key {
		case "schema":
			return d.Decode(&kind)
		case "version":
			return d.Decode(&version)
		case "device":
			return d.Decode(&s.device)
		case "imported_at":
			return d.Decode(&s.imported)
		case "snapshot":
			return s.readData(d)
		default:
			return d.Decode(new(json.RawMessage))
		}
	})
	if err != nil {
		return err
	}
	if kind != schema || version != 1 || !codePattern.MatchString(s.device.Code) || s.rows == nil || s.extra == nil {
		return errors.New("invalid v1 snapshot")
	}
	if _, err = d.Token(); err != io.EOF {
		return errors.New("trailing snapshot data")
	}
	return nil
}
