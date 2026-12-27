package slicer

import (
	"io"
	"sync"
	"unicode/utf8"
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
	for len(prefix) > 0 {
		r, width := utf8.DecodeRune(prefix)
		if r == utf8.RuneError && width == 1 {
			// The probe may end in the middle of a valid UTF-8 character.
			return size <= MaxReadBytes || utf8.FullRune(prefix)
		}
		if r < ' ' && r != '\n' && r != '\r' && r != '\t' && r != '\f' {
			return true
		}
		prefix = prefix[width:]
	}
	return false
}
