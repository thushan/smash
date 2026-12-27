package indexer

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"strings"
)

type FileFS struct {
	FileSystem *fs.FS
	Path       string
	Name       string
	Location   string
	FullName   string
}
type IndexerConfig struct {
	excludeSysFileFilter []string
	excludeSysDirFilter  []string

	ExcludeDirFilter  []string
	ExcludeFileFilter []string

	IgnoreHiddenItems bool
	IgnoreSystemItems bool
}
type WalkConfig struct {
	Recurse bool
}

func New() *IndexerConfig {
	return &IndexerConfig{
		IgnoreHiddenItems: true,
		IgnoreSystemItems: true,
		excludeSysDirFilter: []string{
			"System Volume Information", "$RECYCLE.BIN", "$MFT", /* Windows */
			".Trash", ".Trash-1000", /* Linux */
			".Trashes", /* macOS */
		},
		excludeSysFileFilter: []string{
			"thumbs.db", "desktop.ini", /* Windows */
			".ds_store", /* macOS */
		},
	}
}
func NewConfigured(excludeDirFilter []string, excludeFileFilter []string, ignoreHiddenItems bool, ignoreSystemItems bool) *IndexerConfig {
	indexer := New()
	indexer.ExcludeFileFilter = excludeFileFilter
	indexer.ExcludeDirFilter = excludeDirFilter
	indexer.IgnoreHiddenItems = ignoreHiddenItems
	indexer.IgnoreSystemItems = ignoreSystemItems
	return indexer
}

// Validate checks the glob syntax before any files are sent to workers.
func (config *IndexerConfig) Validate() error {
	for _, patterns := range [][]string{config.ExcludeDirFilter, config.ExcludeFileFilter} {
		for _, pattern := range patterns {
			if _, err := path.Match(pattern, ""); err != nil {
				return fmt.Errorf("invalid exclusion pattern %q: %w", pattern, err)
			}
		}
	}
	return nil
}

func excluded(patterns []string, name, relativePath string) bool {
	for _, pattern := range patterns {
		target := name
		if strings.Contains(pattern, "/") {
			target = relativePath
		}
		// Patterns are validated before the walk.
		if match, _ := path.Match(pattern, target); match {
			return true
		}
	}
	return false
}

func (config *IndexerConfig) WalkDirectory(f fs.FS, root string, options WalkConfig, files chan *FileFS) error {
	if err := config.Validate(); err != nil {
		return err
	}
	const RootDir = "."
	walkErr := fs.WalkDir(f, RootDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrPermission) {
				return fs.SkipDir
			}
			return err
		}
		if path == RootDir {
			return nil
		}
		name := d.Name()

		isHiddenObj := config.IgnoreHiddenItems && config.isHidden(name)

		if d.IsDir() {

			isIgnoreDir := config.IgnoreSystemItems && config.isIgnored(name, config.excludeSysDirFilter)
			if !options.Recurse || isHiddenObj || isIgnoreDir || excluded(config.ExcludeDirFilter, name, path) {
				return fs.SkipDir
			}

		} else {

			isIgnoreFile := config.IgnoreSystemItems && config.isIgnored(name, config.excludeSysFileFilter)
			if !d.Type().IsRegular() || isHiddenObj || isIgnoreFile || excluded(config.ExcludeFileFilter, name, path) {
				return nil
			}

			files <- &FileFS{
				FileSystem: &f,
				Path:       path,
				Name:       name,
				Location:   root,
				FullName:   filepath.Join(root, path),
			}
		}
		return nil
	})
	return walkErr
}

func (config *IndexerConfig) isIgnored(item string, collection []string) bool {
	for _, v := range collection {
		if strings.EqualFold(v, item) {
			return true
		}
	}
	return false
}
func (config *IndexerConfig) isHidden(name string) bool {
	return len(name) > 1 && name[0] == '.'
}
