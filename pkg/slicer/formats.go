package slicer

import (
	"bytes"
	"io"
	"sync"
	"unicode/utf8"

	"golang.org/x/tools/godoc/util"
)

const MaxReadBytes = 1024

var detectBufferPool = sync.Pool{
	New: func() interface{} {
		return make([]byte, MaxReadBytes)
	},
}

func slicingSupported(sr *io.SectionReader, size uint64) bool {

	if size < utf8.UTFMax {
		// It's a tiny file, we should full hash this puppy
		return false
	}

	bufInterface := detectBufferPool.Get()
	buf, ok := bufInterface.([]byte)
	if !ok {
		return false
	}
	defer detectBufferPool.Put(buf)

	// ReadAt leaves the reader positioned for hashing. Only inspect the
	// bytes from this file, as the rest of the pooled buffer may be stale.
	prefix := buf[:min(size, MaxReadBytes)]
	n, err := sr.ReadAt(prefix, 0)
	if err != nil || n != len(prefix) {
		return false
	}
	// IsText can ignore the last three bytes to allow a partial UTF-8 rune.
	// A NUL anywhere in the prefix is a binary marker.
	if bytes.IndexByte(prefix, 0) >= 0 {
		return true
	}
	// Treat Windows line endings as text in the probe buffer only.
	if bytes.Contains(prefix, []byte("\r\n")) {
		prefix = bytes.ReplaceAll(prefix, []byte("\r\n"), []byte("\n"))
	}
	return !util.IsText(prefix)
}
