# File slicing in Smash

Smash can read a few ranges of a large file to find **possible duplicates** with limited I/O. Two files can have identical samples and differ anywhere between them. Treat a sampled match as a reason to check the files more closely.

```sh
# Fast first pass
smash -r -o candidates.json /media/photos

# Read every eligible file in full
smash -r --disable-slicing --algorithm=sha256 -o full.json /media/photos
```

The hash algorithm and the amount of data read are independent. Selecting SHA-256 alone still permits slicing. A full-file hash covers all bytes read. Smash does not perform a byte-by-byte comparison.

## When Smash reads the whole file

The [slicer](../pkg/slicer/slicer.go) applies size filters first. Empty files are tracked separately when requested. For a non-empty regular file, any of these conditions causes a full read.

- `--disable-slicing` is set.
- The file is smaller than `--slice-threshold` or cannot fit all the configured slices without overlap.
- The [text probe](../pkg/slicer/formats.go) recognises the first 1,024 bytes as text. The probe is a heuristic. A binary file with a long text header can trigger a full read.

Use `--disable-autotext` to skip the probe. This permits sampling large text files as well. The size and threshold rules still apply.

## Sample layout

| CLI flag | Default | Behaviour |
|---|---:|---|
| `--slices` | 4 | Number of **middle** blocks, from 4 to 128. Smash adds a head and a tail. |
| `--slice-size` | 8,192 | Bytes per block, minimum 8,192. |
| `--slice-threshold` | 102,400 | Smallest eligible file in bytes, minimum 102,400. |
| `--disable-meta` | false | Omit the encoded file size from the sampled hash. Groups still require equal file sizes. |

For a file of size S, block size B and N middle blocks, the stride is `floor((S - 2B) / N)`. Smash reads blocks at offsets 0, each multiple of the stride from 1 through N, and S − B.

For example, a 1,024,000-byte binary with the defaults has [these offsets](../pkg/slicer/slicer_test.go).

```text
Head           0
Middle   251,904   503,808   755,712   1,007,616
Tail   1,015,808
```

That gives **6 × 8 KiB = 48 KiB** of file data in the hash. With automatic text detection there is also a 1 KiB probe overlapping the head. A default sliced read requests 49 KiB from the reader, regardless of whether the file is 1 MiB or 10 GiB. Filesystem caching and read-ahead affect physical I/O.

## Reading the report

Inspect `fullHash` on each member of a group, including the first file. To list groups containing at least one sampled file, run

```sh
jq '.analysis.dupes[] | select(any((., .duplicates[]); .fullHash == false))' candidates.json
```

Changing byte 65,536 in a 1 MiB binary leaves the default samples unchanged. That can produce a **false positive**, even with a strong hash algorithm. Files with large zero-filled regions or repeated headers deserve particular care. More slices can expose more differences, but only a full read covers every offset.

On a slow share, try fewer workers before increasing the slice count. For actively changing files, scan a stable snapshot if one is available. A short read can fail the scan of a file, but concurrent writes of the same length and growth beyond its initial size may go undetected.
