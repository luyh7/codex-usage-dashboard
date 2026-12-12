//go:build !js

package frontend

import (
	"encoding/json"
	"github.com/egoist/mygo"
	"io"
	"net/http"
	"os"
	"path/filepath"
)

const dialogHistory = "desktop-file-dialogs.json"

func (c *screen) directory(kind string, fallback ...string) string {
	home, _ := os.UserHomeDir()
	var history map[string]string
	b, _ := os.ReadFile(filepath.Join(c.nav.dir, dialogHistory))
	_ = json.Unmarshal(b, &history)
	for _, dir := range append(append([]string{history[kind]}, fallback...), home) {
		if filepath.IsAbs(dir) {
			if st, err := os.Stat(dir); err == nil && st.IsDir() {
				return dir
			}
		}
	}
	return ""
}

// All directory updates run on the UI thread. Preserve the other picker's last location.
func (c *screen) rememberDirectory(kind, dir string) {
	if err := updateLocal(c.nav.dir, dialogHistory, kind, dir); err != nil {
		c.status.Set(err.Error())
	}
}
func (c *screen) chooseSources(homes []string) ([]string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Directory: true, Multiple: true, ShowHiddenFiles: true, DefaultPath: c.directory("source", homes...)})
	if err == nil && len(paths) > 0 {
		c.rememberDirectory("source", paths[0])
	}
	return paths, err
}
func (c *screen) export(redact bool, name string) {
	docs, _ := mygo.App.Path(mygo.PathDocuments)
	dir := c.directory("export", docs)
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{DefaultPath: filepath.Join(dir, name), CreateDirectories: true})
	if err != nil {
		c.status.Set(err.Error())
		return
	}
	if path == "" {
		return
	}
	go func() {
		err := download(c.exportURL(redact), path)
		c.host.Post(func() {
			if err != nil {
				c.status.Set(err.Error())
			} else {
				c.status.Set(path)
				c.rememberDirectory("export", filepath.Dir(path))
			}
		})
	}()
}
func download(url, path string) error {
	r, err := http.Get(url)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return os.ErrInvalid
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, r.Body)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		os.Remove(path)
	}
	return err
}
func (c *screen) importFile() {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{})
	if err != nil {
		c.status.Set(err.Error())
		return
	}
	if len(paths) == 0 {
		return
	}
	go func() {
		b, err := os.ReadFile(paths[0])
		c.host.Post(func() {
			if err != nil {
				c.status.Set(err.Error())
				return
			}
			c.importData(b)
		})
	}()
}
