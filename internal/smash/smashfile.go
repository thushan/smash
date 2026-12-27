package smash

import (
	"encoding/hex"
	"sync"

	"github.com/thushan/smash/pkg/analysis"
	"github.com/thushan/smash/pkg/indexer"

	"github.com/puzpuzpuz/xsync/v4"

	"github.com/dustin/go-humanize"
	"github.com/thushan/smash/pkg/slicer"
)

type File struct {
	Filename    string
	Location    string
	Path        string
	Base        string
	Hash        string
	FileSizeF   string
	FileSize    uint64
	ElapsedTime int64
	FullHash    bool
	EmptyFile   bool
}
type DuplicateFiles struct {
	Files []File
	sync.RWMutex
}
type EmptyFiles struct {
	Files []File
	sync.RWMutex
}

func SummariseSmashedFile(stats slicer.SlicerStats, ffs *indexer.FileFS, ms int64, duplicates *xsync.Map[analysis.Item, *DuplicateFiles], empty *EmptyFiles) {
	file := File{
		Hash:        hex.EncodeToString(stats.Hash),
		Filename:    ffs.Name,
		Location:    ffs.Location,
		Path:        ffs.Path,
		FileSize:    stats.FileSize,
		FullHash:    stats.HashedFullFile,
		EmptyFile:   stats.EmptyFile,
		FileSizeF:   humanize.Bytes(stats.FileSize),
		ElapsedTime: ms,
	}
	if file.EmptyFile {
		empty.Lock()
		empty.Files = append(empty.Files, file)
		empty.Unlock()
	} else {
		// Size is part of the group identity even when --disable-meta
		// excludes it from the sampled hash.
		key := analysis.Item{Key: file.Hash, Size: file.FileSize}
		dupes, _ := duplicates.LoadOrStore(key, &DuplicateFiles{})
		dupes.Lock()
		dupes.Files = append(dupes.Files, file)
		dupes.Unlock()
	}

}
