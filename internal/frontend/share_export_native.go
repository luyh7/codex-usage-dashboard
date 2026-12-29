//go:build !js

package frontend

import (
	"path/filepath"

	"github.com/egoist/mygo"
)

func (c *screen) saveSharePNG(data []byte, name string, done func(bool, error)) {
	pictures, _ := mygo.App.Path(mygo.PathPictures)
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		DefaultPath:       filepath.Join(c.directory("share", pictures), name),
		Filters:           []mygo.FileFilter{{Name: "PNG", Extensions: []string{"png"}}},
		CreateDirectories: true,
	})
	if err != nil || path == "" {
		done(false, err)
		return
	}
	go func() {
		err := saveLocal(path, data)
		c.host.Post(func() {
			if err == nil {
				c.rememberDirectory("share", filepath.Dir(path))
			}
			done(err == nil, err)
		})
	}()
}

func canCopySharePNG() bool { return true }

func (c *screen) copySharePNG(data []byte, done func(error)) {
	done(mygo.Clipboard.WriteImage(data))
}
