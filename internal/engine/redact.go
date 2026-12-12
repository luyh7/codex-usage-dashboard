package engine

import (
	"cmp"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"sync"

	. "github.com/luyh7/codex-usage-dashboard/internal/model"
)

// Keep v1's private key and domain names so repeated exports use the same
// anonymous device and session identities. Never replace a damaged key.
type redactionKey [32]byte

var keyLock sync.Mutex

func loadRedactionKey(root string) (redactionKey, error) {
	keyLock.Lock()
	defer keyLock.Unlock()
	var key redactionKey
	path := filepath.Join(root, "export-redaction.key")
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if os.IsExist(err) {
		b, err := os.ReadFile(path)
		if err != nil {
			return key, err
		}
		if len(b) != len(key) {
			return key, errors.New("invalid export-redaction.key, restore the original key to preserve anonymous identities")
		}
		copy(key[:], b)
		return key, nil
	}
	if err != nil {
		return key, err
	}
	rand.Read(key[:])
	if _, err = f.Write(key[:]); err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	return key, err
}

func (k *redactionKey) id(domain, value string) string {
	if value == "" {
		return ""
	}
	m := hmac.New(sha256.New, k[:])
	m.Write([]byte(domain + "\x00" + value))
	return domain + "-" + hex.EncodeToString(m.Sum(nil)[:16])
}

func (k *redactionKey) share(d *Detail) Detail {
	s := &d.Session
	uid := k.id("uid", s.UID)
	project := k.id("project", cmp.Or(s.Key, s.Project))
	// Explicitly select fields. Future metadata and free-form log contents
	// must not appear in the sharing format by default.
	return Detail{
		Session: Session{
			UID: uid, ID: k.id("session", s.ID), Root: k.id("session", s.Root), Parent: k.id("session", s.Parent), Fork: k.id("session", s.Fork),
			Agent: s.Agent, Title: "Session " + uid, Source: s.Source, Env: "Device", EnvID: k.id("source", s.EnvID), Path: k.id("log", s.UID),
			Project: project, Key: project, Cwd: project,
			Created: s.Created, Start: s.Start, End: s.End, Updated: s.Updated, Activity: s.Activity,
			Model: s.Model, Models: s.Models, Tier: s.Tier, Effort: s.Effort,
			Usage: s.Usage, Last: s.Last, BranchUsage: s.BranchUsage, Inherited: s.Inherited, Skipped: s.Skipped, Resolved: s.Resolved,
			Speed: s.Speed, Cost: s.Cost, Known: s.Known, Hit: s.Hit, Count: s.Count, Turns: s.Turns, Completed: s.Completed, Duration: s.Duration,
		},
		SessionData: SessionData{Events: d.Events, ParseErrors: d.ParseErrors},
	}
}
