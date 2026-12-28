package slicer

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"

	"github.com/thushan/smash/internal/algorithms"
	"golang.org/x/sync/errgroup"
)

func TestSliceHashCoverage(t *testing.T) {
	sl := New(algorithms.Xxhash)
	for _, tc := range []struct {
		name string
		fill byte
		opts Options
		full bool
	}{
		{"text", 'a', Options{}, true},
		{"binary", 0, Options{}, false},
		{"skip text detection", 'a', Options{DisableAutoText: true}, false},
		{"skip detection on binary", 0, Options{DisableAutoText: true}, false},
		{"force full read", 0, Options{DisableAutoText: true, DisableSlicing: true}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := bytes.Repeat([]byte{tc.fill}, 1<<20)
			hash := func() []byte {
				var stats SlicerStats
				sr := io.NewSectionReader(bytes.NewReader(data), 0, int64(len(data)))
				if err := sl.Slice(sr, &tc.opts, &stats); err != nil {
					t.Fatal(err)
				}
				if stats.HashedFullFile != tc.full {
					t.Fatalf("full hash = %t, want %t", stats.HashedFullFile, tc.full)
				}
				return stats.Hash
			}
			before := hash()
			data[65536]++ // outside the default sample ranges
			if bytes.Equal(before, hash()) == tc.full {
				t.Fatal("only a full hash should detect a change between samples")
			}
		})
	}
}

func TestSliceRejectsTruncatedFile(t *testing.T) {
	sl := New(algorithms.Xxhash)
	for _, size := range []int64{100, DefaultThreshold} {
		sr := io.NewSectionReader(bytes.NewReader(make([]byte, size-1)), 0, size)
		var stats SlicerStats
		err := sl.Slice(sr, &Options{}, &stats)
		if !errors.Is(err, io.ErrUnexpectedEOF) || len(stats.Hash) != 0 {
			t.Fatalf("size %d: expected a failed read with no hash, got %v, %x", size, err, stats.Hash)
		}
	}
}

type countingReader struct {
	io.ReaderAt
	bytesRead int
}

func (r *countingReader) ReadAt(p []byte, off int64) (int, error) {
	n, err := r.ReaderAt.ReadAt(p, off)
	r.bytesRead += n
	return n, err
}

func TestSliceReadVolume(t *testing.T) {
	sl := New(algorithms.Xxhash)
	const sample = (DefaultSlices + 2) * DefaultSliceSize
	for _, tc := range []struct {
		size int
		opts Options
		want int
	}{
		{1024, Options{}, 1024},
		{1 << 20, Options{}, sample + MaxReadBytes},
		{1 << 20, Options{DisableAutoText: true}, sample},
		{1 << 20, Options{DisableSlicing: true}, 1 << 20},
	} {
		reader := &countingReader{ReaderAt: bytes.NewReader(make([]byte, tc.size))}
		sr := io.NewSectionReader(reader, 0, int64(tc.size))
		if err := sl.Slice(sr, &tc.opts, &SlicerStats{}); err != nil {
			t.Fatal(err)
		}
		if reader.bytesRead != tc.want {
			t.Errorf("size %d, options %+v: read %d bytes, want %d", tc.size, tc.opts, reader.bytesRead, tc.want)
		}
	}
}

func TestSlicerBasicFunctionality(t *testing.T) {
	tests := []struct {
		name      string
		data      []byte
		expectErr bool
	}{
		{
			name:      "empty file",
			data:      []byte{},
			expectErr: false,
		},
		{
			name:      "small text file",
			data:      []byte("Hello, World!"),
			expectErr: false,
		},
		{
			name:      "binary data",
			data:      []byte{0xFF, 0x00, 0xFF, 0x00},
			expectErr: false,
		},
		{
			name:      "1KB file",
			data:      make([]byte, 1024),
			expectErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			slicer := New(algorithms.Algorithm(algorithms.Xxhash))
			reader := bytes.NewReader(tt.data)
			sr := io.NewSectionReader(reader, 0, int64(len(tt.data)))

			stats := SlicerStats{}
			err := slicer.Slice(sr, &Options{}, &stats)

			if tt.expectErr && err == nil {
				t.Error("expected error but got nil")
			} else if !tt.expectErr && err != nil {
				t.Errorf("unexpected error: %v", err)
			}

			if !tt.expectErr && len(stats.Hash) == 0 && len(tt.data) > 0 {
				t.Error("expected non-empty hash for non-empty file")
			}
		})
	}
}

func TestSlicerConcurrentUsage(t *testing.T) {
	// Test that multiple goroutines can use the slicer concurrently
	slicer := New(algorithms.Algorithm(algorithms.Xxhash))
	data := []byte("test data for concurrent access")

	g, _ := errgroup.WithContext(context.Background())

	for i := 0; i < 10; i++ {
		g.Go(func() error {
			reader := bytes.NewReader(data)
			sr := io.NewSectionReader(reader, 0, int64(len(data)))
			stats := SlicerStats{}

			if err := slicer.Slice(sr, &Options{}, &stats); err != nil {
				return err
			}
			return nil
		})
	}

	if err := g.Wait(); err != nil {
		t.Errorf("concurrent slice failed: %v", err)
	}
}

func TestBufferPoolDoesNotPanic(t *testing.T) {
	// Test various buffer sizes don't panic
	sizes := []uint64{0, 1, 1024, DefaultSliceSize, 1024 * 1024}

	for _, size := range sizes {
		buf := getSliceBuffer(size)
		if size <= 1<<30 && buf == nil {
			t.Errorf("getSliceBuffer(%d) returned nil unexpectedly", size)
		}
		if buf != nil {
			putSliceBuffer(buf)
		}
	}
}
