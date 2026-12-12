//go:build !js

package frontend

import (
	"os"
	"path/filepath"
	"strings"
)

func (c *screen) settingPath(key string) string {
	kind := "projects"
	if strings.HasPrefix(key, "agents:") {
		kind = "agents"
	}
	return filepath.Join(c.nav.dir, "mygo-"+kind+".json")
}
func (c *screen) readSetting(key string) []byte {
	if c.nav.dir == "" {
		return nil
	}
	data, _ := os.ReadFile(c.settingPath(key))
	return data
}
func (c *screen) writeSetting(key string, data []byte) {
	if c.nav.dir == "" {
		return
	}
	if err := saveLocal(c.settingPath(key), data); err != nil {
		c.status.Set(err.Error())
	}
}
func saveLocal(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".mygo-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	return err
}
func saveLink(string, bool)      {}
func (c *screen) listenHistory() {}
