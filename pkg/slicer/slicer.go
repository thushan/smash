package slicer

import (
	"encoding/gob"
	"errors"
	"hash"
	"io"
	"io/fs"
	"sync"

	"github.com/thushan/smash/internal/algorithms"
)

type Slicer struct {
	defaultBytes []byte
	slices       int
	sliceSize    uint64
	threshold    uint64
	algorithm    algorithms.Algorithm
}

type SlicerStats struct {
	SliceOffsets   map[int]int64
	Filename       string
	Hash           []byte
	ReaderSize     int64
	SliceOffset    int64
	MidSize        uint64
	SliceSize      uint64
	FileSize       uint64
	Slices         int
	EmptyFile      bool
	IgnoredFile    bool
	HashedFullFile bool
}

type MetaSlice struct {
	Size uint64
}
type Options struct {
	MinSize         uint64
	MaxSize         uint64
	DisableSlicing  bool
	DisableMeta     bool
	DisableAutoText bool
}

const MaxSlices = 128
const DefaultSlices = 4
const DefaultSliceSize = 8 * 1024
const DefaultThreshold = 100 * 1024
const DefaultMinimumSize = (DefaultSlices + 2) * DefaultSliceSize
const DefaultMinSize = 0
const DefaultMaxSize = 0

var sliceBufferPool = sync.Pool{
	New: func() interface{} {
		return make([]byte, DefaultSliceSize)
	},
}

func getSliceBuffer(size uint64) []byte {
	if size == DefaultSliceSize {
		bufInterface := sliceBufferPool.Get()
		if buf, ok := bufInterface.([]byte); ok {
			return buf
		}
	}
	// Prevent panic from unreasonable sizes
	const maxReasonableSize = 1 << 30 // 1GB
	if size > maxReasonableSize {
		return nil
	}
	return make([]byte, size)
}

func putSliceBuffer(buf []byte) {
	if cap(buf) == DefaultSliceSize {
		sliceBufferPool.Put(buf)
	}
}

func New(algorithm algorithms.Algorithm) Slicer {
	return NewConfigured(algorithm, DefaultSlices, DefaultSliceSize, DefaultThreshold)
}
func NewConfigured(algorithm algorithms.Algorithm, slices int, size, threshold uint64) Slicer {
	return Slicer{
		slices:       slices,
		sliceSize:    size,
		threshold:    threshold,
		algorithm:    algorithm,
		defaultBytes: []byte{},
	}
}
func (slicer *Slicer) SliceFS(fileSystem fs.FS, name string, options *Options) (SlicerStats, error) {

	stats := SlicerStats{Hash: slicer.defaultBytes, Filename: name}
	fio, ferr := fs.Stat(fileSystem, name)

	if ferr != nil {
		return stats, ferr
	}

	fileSize := fio.Size()
	if fileSize < 0 {
		return stats, errors.New("file size cannot be negative")
	}
	size := uint64(fileSize)
	isEmptyFile := size == 0

	if !fio.Mode().IsRegular() || !shouldAnalyseBasedOnSize(size, options.MinSize, options.MaxSize) || isEmptyFile {
		stats.IgnoredFile = true
		stats.EmptyFile = fio.Mode().IsRegular() && isEmptyFile && options.MinSize == 0
		stats.Hash = nil
		return stats, nil
	}

	f, err := fileSystem.Open(name)
	if err != nil {
		return stats, err
	}
	defer func(fs io.Closer) {
		if fs != nil {
			_ = fs.Close()
		}
	}(f)

	stats.FileSize = size
	stats.Slices = slicer.slices
	stats.SliceSize = slicer.sliceSize

	if fr, ok := f.(io.ReaderAt); ok {
		sr := io.NewSectionReader(fr, 0, fileSize)
		err := slicer.Slice(sr, options, &stats)
		return stats, err
	} else {
		return stats, errors.New("the File System does not support readers")
	}
}
func (slicer *Slicer) Slice(sr *io.SectionReader, options *Options, stats *SlicerStats) error {

	srSize := sr.Size()
	if srSize < 0 {
		return errors.New("section reader size cannot be negative")
	}
	size := uint64(srSize)
	isEmptyFile := size == 0

	if !shouldAnalyseBasedOnSize(size, options.MinSize, options.MaxSize) ||
		isEmptyFile {
		stats.IgnoredFile = true
		stats.EmptyFile = isEmptyFile && options.MinSize == 0
		stats.Hash = nil
		return nil
	}

	stats.ReaderSize = srSize
	slicesPlus2 := slicer.slices + 2
	if slicesPlus2 < 0 || slicer.slices > MaxSlices {
		return errors.New("slices overflow")
	}
	// Only probe for text when this file would otherwise be sliced.
	fullHash := options.DisableSlicing ||
		size < slicer.threshold ||
		slicer.slices <= 0 || slicer.sliceSize == 0 ||
		slicer.sliceSize > size/uint64(slicesPlus2) ||
		(!options.DisableAutoText && !slicingSupported(sr, size))

	stats.HashedFullFile = fullHash
	algo := slicer.algorithm.New()

	if fullHash {
		if _, err := sr.Seek(0, io.SeekStart); err != nil {
			return err
		}
		n, err := io.Copy(algo, sr)
		if err != nil {
			return err
		}
		if n != srSize {
			return io.ErrUnexpectedEOF
		}
	} else {
		if err := slicer.hashSlices(sr, algo, stats); err != nil {
			return err
		}
		if !options.DisableMeta {
			if err := gob.NewEncoder(algo).Encode(MetaSlice{Size: size}); err != nil {
				return err
			}
		}
	}
	stats.Hash = algo.Sum(nil)
	return nil
}

// hashSlices reads the head, N middle blocks and the tail. Slice has already
// checked that all N+2 blocks fit, so the stride is at least one block.
func (slicer *Slicer) hashSlices(sr *io.SectionReader, algo hash.Hash, stats *SlicerStats) error {
	buf := getSliceBuffer(slicer.sliceSize)
	if buf == nil {
		return errors.New("slice size too large to allocate buffer")
	}
	defer putSliceBuffer(buf)

	width := int64(len(buf))
	middle := sr.Size() - 2*width
	if middle < 0 {
		return errors.New("file too small for head and tail")
	}
	stride := middle / int64(slicer.slices)
	stats.MidSize = uint64(middle)
	stats.SliceOffset = stride - width
	stats.SliceOffsets = make(map[int]int64, slicer.slices+2)

	for i := 0; i < slicer.slices+2; i++ {
		offset := sr.Size() - width
		if i <= slicer.slices {
			offset = int64(i) * stride
		}
		stats.SliceOffsets[i] = offset
		if _, err := sr.Seek(offset, io.SeekStart); err != nil {
			return err
		}
		if _, err := io.ReadFull(sr, buf); err != nil {
			return err
		}
		algo.Write(buf)
	}
	return nil
}

func shouldAnalyseBasedOnSize(fileSize, minSize, maxSize uint64) bool {
	if minSize == DefaultMinSize && maxSize == DefaultMaxSize {
		return true
	}
	if minSize != DefaultMinSize && fileSize < minSize {
		return false
	}
	if maxSize != DefaultMaxSize && fileSize > maxSize {
		return false
	}
	return true
}
