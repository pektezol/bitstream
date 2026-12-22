# bitstream

`bitstream` is a small Go library for reading and writing packed binary data.
It provides independent bit order and byte order controls:

- `BitOrder` describes the order of bits within each byte.
- `ByteOrder` describes the order of bytes in fixed-width scalar values; it is
  an alias for `encoding/binary.ByteOrder`.

The default bit order is `MSBFirst`; the default byte order for fixed-width
scalars is `BigEndian`.

## Example

```go
var output bytes.Buffer

w := bitstream.NewWriter(&output,
    bitstream.WithBitOrder(bitstream.MSBFirst),
    bitstream.WithByteOrder(bitstream.LittleEndian),
)
if err := w.WriteBits(0x5, 3); err != nil { /* handle error */ }
if err := w.WriteUint16(0x1234); err != nil { /* handle error */ }
if err := w.Close(); err != nil { /* handle error */ }

r := bitstream.NewReaderFromBytes(output.Bytes(),
    bitstream.WithBitOrder(bitstream.MSBFirst),
    bitstream.WithByteOrder(bitstream.LittleEndian),
)
flags, err := r.ReadBits(3)                         // 0x5
length, err := r.ReadUint16()                        // 0x1234
```

`Close` pads an unfinished byte with zero bits and writes it. It does not close
the underlying `io.Writer`.

## Bit order

With `MSBFirst`, a byte is traversed from bit 7 to bit 0, and the first bit of
a field becomes that field's most-significant bit. With `LSBFirst`, a byte is
traversed from bit 0 to bit 7, and the first bit becomes the field's
least-significant bit.

Use `WithByteOrder` to establish a format-wide default for multi-byte scalar
helpers. A method such as `ReadUint32()` uses that default; an exceptional
field can use `ReadUint32WithOrder(LittleEndian)`. Writer methods follow the
same pattern. Byte order remains independent of the configured bit order.

## Behavior

- `ReadBits` and `WriteBits` handle fields from 1 to 64 bits. `WriteBits`
  rejects values that do not fit in the requested width.
- Byte, scalar, string, and slice operations also work at unaligned positions;
  the next eight stream bits form each logical byte.
- If input ends before an operation consumes anything, fixed-size reads and
  skips return `io.EOF`. If it ends partway through, they return
  `io.ErrUnexpectedEOF` and the reader stays advanced past the consumed bits.
  `ReadStringToNull` returns the partial string and the read error instead.
- After a failed underlying write, the `Writer` returns the same error from
  every later write.
- Most operations have a `Must` counterpart that panics with the original error.
- Strings are raw bytes; UTF-8 is not validated.
- `Reader` and `Writer` are not safe for concurrent use.

### Untrusted lengths

`ReadBitsToSlice`, `ReadBytesToSlice`, and `ReadStringToLength` allocate the
requested length before reading, and `ReadStringToNull` has no maximum length.
Validate lengths taken from the input, and bound the input itself, before
calling them.

## Sources

Reading, skipping, and aligning work with any `io.Reader`. Some methods need
more from the source:

| Source | `Fork`, `ForkAndSkip`, `PeekBits` | `BitsRemaining` |
| --- | --- | --- |
| `[]byte` (via `NewReaderFromBytes`) | Yes | Yes |
| `bytes.Reader`, `strings.Reader`, `io.SectionReader` | Yes | Yes |
| Regular `os.File` | Yes | Yes |
| Custom `io.ReaderAt` with `Size() int64` | Yes | Yes |
| Other `io.Seeker` | No | Yes |
| `bytes.Buffer`, `bufio.Reader`, pipes, sockets, decompressors | No | No |

Without support, the first group returns `ErrRandomAccessUnavailable`; use
`CanFork` or `CanPeek` to check first. `BitsRemaining` returns
`ErrRemainingBitsUnavailable`, or the seek error if the source has a `Seek`
method that fails, as OS pipes do.

For sources that support `Fork`:

- Reading starts at the source's current offset and does not move it.
- The size is captured once, and the data must not change while in use.
- `ForkAndSkip(n)` returns a child limited to the next `n` bits and moves the
  parent past them.
- Small reads go through a 32 KiB read-ahead window, except for sources that
  are already in memory.

Forward-only sources are not buffered. Wrap them in `bufio.Reader` to avoid
small underlying reads. Wrapping a file this way also hides its random access.

## Documentation

See [pkg.go.dev](https://pkg.go.dev/github.com/pektezol/bitstream) for the full
API.
