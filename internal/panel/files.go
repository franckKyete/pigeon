// SPDX-License-Identifier: GPL-3.0-only

package panel

import (
	"embed"
	"io/fs"
	"os"
	"path/filepath"
)

// files are the panel. They are part of pigeond, so both have the same version.
//
//go:embed qml
var files embed.FS

// folderName starts the name of every folder that write makes.
const folderName = "panel-"

// write puts the panel's files into a new private folder in runtime, and removes
// those that an earlier pigeond left there.
func write(runtime string) (string, error) {
	old, err := filepath.Glob(filepath.Join(runtime, folderName+"*"))
	if err != nil {
		return "", err
	}
	for _, dir := range old {
		if err := os.RemoveAll(dir); err != nil {
			return "", err
		}
	}
	dir, err := os.MkdirTemp(runtime, folderName+"*")
	if err != nil {
		return "", err
	}
	panel, err := fs.Sub(files, "qml")
	if err != nil {
		return "", err
	}
	return dir, os.CopyFS(dir, panel)
}
