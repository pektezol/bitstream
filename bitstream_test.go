package bitstream

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"testing"
)

var (
	_ io.Reader       = (*Reader)(nil)
	_ io.ByteReader   = (*Reader)(nil)
	_ io.Writer       = (*Writer)(nil)
	_ io.ByteWriter   = (*Writer)(nil)
	_ io.StringWriter = (*Writer)(nil)
	_ io.Closer       = (*Writer)(nil)
)

type bitField struct {
	value uint64
	count uint8
}

func TestBitFieldsUseConfiguredBitOrder(t *testing.T) {
	forEachSource(t, func(t *testing.T, open openFunc) {
		tests := []struct {
			name   string
			order  BitOrder
			fields []bitField
			wire   []byte
		}{
			{
				name:  "MSB first",
				order: MSBFirst,
				fields: []bitField{
					{value: 0x8, count: 4},
					{value: 0x7, count: 3},
					{value: 0x5, count: 3},
					{value: 0x15, count: 6},
				},
				wire: []byte{0x8f, 0x55},
			},
			{
				name:  "LSB first",
				order: LSBFirst,
				fields: []bitField{
					{value: 0x5, count: 3},
					{value: 0x3, count: 2},
					{value: 0x12, count: 5},
				},
				wire: []byte{0x5d, 0x02},
			},
		}

		for _, test := range tests {
			t.Run(test.name, func(t *testing.T) {
				var output bytes.Buffer
				writer := NewWriter(&output, WithBitOrder(test.order))
				for _, field := range test.fields {
					mustSucceed(writer.WriteBits(field.value, field.count))
				}
				mustSucceed(writer.Close())
				assertBytes(t, output.Bytes(), test.wire)

				reader := open(test.wire, WithBitOrder(test.order))
				for _, field := range test.fields {
					got := must(reader.ReadBits(field.count))
					assertEqual(t, got, field.value)
				}
			})
		}
	})
}

func TestBitOrderAndByteOrderAreIndependent(t *testing.T) {
	forEachSource(t, func(t *testing.T, open openFunc) {
		tests := []struct {
			name      string
			bitOrder  BitOrder
			byteOrder ByteOrder
			wire      []byte
		}{
			{
				name:      "MSB first with little endian scalar",
				bitOrder:  MSBFirst,
				byteOrder: LittleEndian,
				wire:      []byte{0xa6, 0x82, 0x40},
			},
			{
				name:      "LSB first with big endian scalar",
				bitOrder:  LSBFirst,
				byteOrder: BigEndian,
				wire:      []byte{0x95, 0xa0, 0x01},
			},
		}

		for _, test := range tests {
			t.Run(test.name, func(t *testing.T) {
				var output bytes.Buffer
				writer := NewWriter(&output, WithBitOrder(test.bitOrder), WithByteOrder(test.byteOrder))
				mustSucceed(writer.WriteBits(0x5, 3))
				mustSucceed(writer.WriteUint16(0x1234))
				mustSucceed(writer.Close())
				assertBytes(t, output.Bytes(), test.wire)

				reader := open(test.wire, WithBitOrder(test.bitOrder), WithByteOrder(test.byteOrder))
				prefix := must(reader.ReadBits(3))
				assertEqual(t, prefix, 0x5)
				value := must(reader.ReadUint16())
				assertEqual(t, value, 0x1234)
			})
		}
	})
}

func TestByteOrderAliases(t *testing.T) {
	assertEqual(t, BigEndian, ByteOrder(binary.BigEndian))
	assertEqual(t, LittleEndian, ByteOrder(binary.LittleEndian))
}

func TestByteIOWorksAtUnalignedPositions(t *testing.T) {
	forEachSource(t, func(t *testing.T, open openFunc) {
		tests := []struct {
			name  string
			order BitOrder
			wire  []byte
		}{
			{name: "MSB first", order: MSBFirst, wire: []byte{0xb5, 0x79, 0xa0}},
			{name: "LSB first", order: LSBFirst, wire: []byte{0x5d, 0x6d, 0x06}},
		}

		for _, test := range tests {
			t.Run(test.name, func(t *testing.T) {
				var output bytes.Buffer
				writer := NewWriter(&output, WithBitOrder(test.order))
				mustSucceed(writer.WriteBits(0x5, 3))
				assertEqual(t, must(writer.Write([]byte{0xab, 0xcd})), 2)
				mustSucceed(writer.Close())
				assertBytes(t, output.Bytes(), test.wire)

				reader := open(test.wire, WithBitOrder(test.order))
				prefix := must(reader.ReadBits(3))
				assertEqual(t, prefix, 0x5)
				data := make([]byte, 2)
				assertEqual(t, must(io.ReadFull(reader, data)), len(data))
				assertBytes(t, data, []byte{0xab, 0xcd})
			})
		}
	})
}

func TestBitsRemaining(t *testing.T) {
	for _, order := range []BitOrder{MSBFirst, LSBFirst} {
		t.Run(orderName(order), func(t *testing.T) {
			reader := NewReader(bytes.NewReader([]byte{0xb5, 0x79}), WithBitOrder(order))
			assertEqual(t, must(reader.BitsRemaining()), 16)
			assertEqual(t, reader.BitPosition(), 0)

			must(reader.ReadBits(3))
			assertEqual(t, must(reader.BitsRemaining()), 13)
			assertEqual(t, reader.BitPosition(), 3)

			mustSucceed(reader.SkipBits(13))
			assertEqual(t, must(reader.BitsRemaining()), 0)
		})
	}

	streamReader := NewReader(bytes.NewBuffer([]byte{0x80}))
	if _, err := streamReader.BitsRemaining(); !errors.Is(err, ErrRemainingBitsUnavailable) {
		t.Fatalf("stream BitsRemaining error = %v, want %v", err, ErrRemainingBitsUnavailable)
	}
	assertEqual(t, streamReader.BitPosition(), 0)
	assertEqual(t, must(streamReader.ReadByte()), 0x80)
}

func TestReaderFork(t *testing.T) {
	for _, order := range []BitOrder{MSBFirst, LSBFirst} {
		t.Run(orderName(order), func(t *testing.T) {
			reader := NewReader(
				bytes.NewReader([]byte{0x96, 0x3c, 0xa5, 0x5a}),
				WithBitOrder(order),
				WithByteOrder(LittleEndian),
			)
			must(reader.ReadBits(3))

			fork := must(reader.Fork())
			assertEqual(t, fork.BitPosition(), 3)
			if !fork.BitOrder().valid() || fork.BitOrder() != order {
				t.Fatalf("fork BitOrder = %v, want %v", fork.BitOrder(), order)
			}
			assertEqual(t, fork.ByteOrder(), LittleEndian)

			forkValue := must(fork.ReadBits(13))
			readerValue := must(reader.ReadBits(13))
			assertEqual(t, readerValue, forkValue)
			assertEqual(t, reader.BitPosition(), 16)
			assertEqual(t, fork.BitPosition(), 16)

			forkByte := must(fork.ReadByte())
			readerByte := must(reader.ReadByte())
			if readerByte != 0xa5 || forkByte != readerByte {
				t.Fatalf("independent ReadByte values = (%#x, %#x), want (0xa5, 0xa5)", readerByte, forkByte)
			}

			branch := must(fork.Fork())
			branchByte := must(branch.ReadByte())
			forkByte = must(fork.ReadByte())
			readerByte = must(reader.ReadByte())
			if branchByte != 0x5a || forkByte != branchByte || readerByte != branchByte {
				t.Fatalf("branched ReadByte values = (%#x, %#x, %#x), want (0x5a, 0x5a, 0x5a)", branchByte, forkByte, readerByte)
			}
		})
	}

	reader := NewReader(bytes.NewReader([]byte{0x12, 0x34}), WithByteOrder(LittleEndian))
	fork := must(reader.Fork())
	assertEqual(t, must(fork.ReadUint16()), 0x3412)
	assertEqual(t, must(reader.ReadUint16()), 0x3412)
}

func TestReaderForkPreservesBitsRemaining(t *testing.T) {
	reader := NewReader(bytes.NewReader([]byte{0x96, 0x3c, 0xa5}))
	must(reader.ReadBits(3))
	fork := must(reader.Fork())

	for _, current := range []*Reader{reader, fork} {
		assertEqual(t, must(current.BitsRemaining()), 21)
	}

	mustSucceed(reader.SkipBytes(1))
	assertEqual(t, must(reader.BitsRemaining()), 13)
	assertEqual(t, must(fork.BitsRemaining()), 21)
}

func TestReaderForkAndSkip(t *testing.T) {
	for _, order := range []BitOrder{MSBFirst, LSBFirst} {
		t.Run(orderName(order), func(t *testing.T) {
			data := []byte{0x96, 0x3c, 0xa5}
			reader := NewReader(bytes.NewReader(data), WithBitOrder(order))
			must(reader.ReadBits(3))

			fork := must(reader.ForkAndSkip(5))
			assertEqual(t, fork.BitPosition(), 3)
			assertEqual(t, must(fork.BitsRemaining()), 5)
			assertEqual(t, reader.BitPosition(), 8)

			wantFork := NewReader(bytes.NewReader(data), WithBitOrder(order))
			must(wantFork.ReadBits(3))
			wantForkValue := must(wantFork.ReadBits(5))
			forkValue, err := fork.ReadBits(5)
			if err != nil || forkValue != wantForkValue {
				t.Fatalf("fork ReadBits = (%#x, %v), want (%#x, nil)", forkValue, err, wantForkValue)
			}
			if _, err := fork.ReadBool(); !errors.Is(err, io.EOF) {
				t.Fatalf("fork read past bound error = %v, want io.EOF", err)
			}

			wantReader := NewReader(bytes.NewReader(data), WithBitOrder(order))
			must(wantReader.ReadBits(3))
			mustSucceed(wantReader.SkipBits(5))
			wantReaderValue := must(wantReader.ReadBits(8))
			readerValue, err := reader.ReadBits(8)
			if err != nil || readerValue != wantReaderValue {
				t.Fatalf("reader ReadBits = (%#x, %v), want (%#x, nil)", readerValue, err, wantReaderValue)
			}
		})
	}

	t.Run("zero bits", func(t *testing.T) {
		reader := NewReader(bytes.NewReader([]byte{0xab}))
		fork := must(reader.ForkAndSkip(0))
		assertEqual(t, reader.BitPosition(), 0)
		assertEqual(t, fork.BitPosition(), 0)
		if _, err := fork.ReadByte(); !errors.Is(err, io.EOF) {
			t.Fatalf("zero-length fork ReadByte error = %v, want io.EOF", err)
		}
		assertEqual(t, must(reader.ReadByte()), 0xab)
	})
}

func TestReaderForkAndSkipFailure(t *testing.T) {
	t.Run("partial EOF", func(t *testing.T) {
		reader := NewReader(bytes.NewReader([]byte{0xab}))
		fork, err := reader.ForkAndSkip(9)
		if !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("ForkAndSkip error = %v, want io.ErrUnexpectedEOF", err)
		}
		assertEqual(t, fork, nil)
		assertEqual(t, reader.BitPosition(), 0)
		assertEqual(t, must(reader.ReadByte()), 0xab)
	})

	t.Run("maximum bit count", func(t *testing.T) {
		reader := NewReader(bytes.NewReader([]byte{0xab}))
		fork, err := reader.ForkAndSkip(^uint64(0))
		if !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("ForkAndSkip error = %v, want io.ErrUnexpectedEOF", err)
		}
		assertEqual(t, reader.BitPosition(), 0)
		assertEqual(t, fork, nil)
		assertEqual(t, must(reader.ReadByte()), 0xab)
	})
}

func TestReaderForkUnavailableForStreams(t *testing.T) {
	reader := NewReader(bytes.NewBuffer([]byte{0x80}))
	if fork, err := reader.Fork(); fork != nil || !errors.Is(err, ErrRandomAccessUnavailable) {
		t.Fatalf("stream Fork = (%v, %v), want (nil, %v)", fork, err, ErrRandomAccessUnavailable)
	}
	if fork, err := reader.ForkAndSkip(0); fork != nil || !errors.Is(err, ErrRandomAccessUnavailable) {
		t.Fatalf("stream ForkAndSkip = (%v, %v), want (nil, %v)", fork, err, ErrRandomAccessUnavailable)
	}
}

func TestNilReaderFork(t *testing.T) {
	var reader *Reader
	if fork, err := reader.Fork(); fork != nil || !errors.Is(err, ErrNilReader) {
		t.Fatalf("nil Reader Fork = (%v, %v), want (nil, %v)", fork, err, ErrNilReader)
	}
	fork, err := reader.ForkAndSkip(0)
	assertEqual(t, fork, nil)
	if !errors.Is(err, ErrNilReader) {
		t.Fatalf("nil Reader ForkAndSkip error = %v, want %v", err, ErrNilReader)
	}
}

func TestReadBitsToSlice(t *testing.T) {
	forEachSource(t, func(t *testing.T, open openFunc) {
		tests := []struct {
			name   string
			fields []bitField
			bits   uint64
			want   []byte
		}{
			{
				name: "partial byte",
				fields: []bitField{
					{value: 0x2a, count: 6},
				},
				bits: 6,
				want: []byte{0x2a},
			},
			{
				name: "exact bytes",
				fields: []bitField{
					{value: 0xab, count: 8},
					{value: 0xcd, count: 8},
				},
				bits: 16,
				want: []byte{0xab, 0xcd},
			},
			{
				name: "bytes plus remainder",
				fields: []bitField{
					{value: 0xab, count: 8},
					{value: 0xcd, count: 8},
					{value: 0x15, count: 6},
				},
				bits: 22,
				want: []byte{0xab, 0xcd, 0x15},
			},
		}

		for _, order := range []BitOrder{MSBFirst, LSBFirst} {
			t.Run(orderName(order), func(t *testing.T) {
				zeroReader := open([]byte{0xab}, WithBitOrder(order))
				zero := must(zeroReader.ReadBitsToSlice(0))
				if len(zero) != 0 {
					t.Fatalf("ReadBitsToSlice(0) = % x, want empty", zero)
				}
				assertEqual(t, zeroReader.BitPosition(), 0)
				assertEqual(t, must(zeroReader.ReadByte()), 0xab)

				for _, test := range tests {
					t.Run(test.name, func(t *testing.T) {
						var output bytes.Buffer
						writer := NewWriter(&output, WithBitOrder(order))
						for _, field := range test.fields {
							mustSucceed(writer.WriteBits(field.value, field.count))
						}
						mustSucceed(writer.Close())

						reader := open(output.Bytes(), WithBitOrder(order))
						got := must(reader.ReadBitsToSlice(test.bits))
						assertBytes(t, got, test.want)
					})
				}
			})
		}
	})
}

func TestSliceReadersAtAlignedAndUnalignedPositions(t *testing.T) {
	forEachSource(t, func(t *testing.T, open openFunc) {
		for _, order := range []BitOrder{MSBFirst, LSBFirst} {
			for _, unaligned := range []bool{false, true} {
				name := "aligned"
				if unaligned {
					name = "unaligned"
				}
				t.Run(orderName(order)+"/"+name, func(t *testing.T) {
					var output bytes.Buffer
					writer := NewWriter(&output, WithBitOrder(order))
					if unaligned {
						mustSucceed(writer.WriteBits(0x5, 3))
					}
					mustSucceed(writer.WriteByte(0xab))
					mustSucceed(writer.WriteByte(0xcd))
					mustSucceed(writer.WriteBits(0x15, 5))
					assertEqual(t, must(writer.Write([]byte{0xde, 0xad})), 2)
					mustSucceed(writer.Close())

					reader := open(output.Bytes(), WithBitOrder(order))
					if unaligned {
						assertEqual(t, must(reader.ReadBits(3)), 0x5)
					}
					bits := must(reader.ReadBitsToSlice(21))
					assertBytes(t, bits, []byte{0xab, 0xcd, 0x15})
					data := must(reader.ReadBytesToSlice(2))
					assertBytes(t, data, []byte{0xde, 0xad})
				})
			}
		}
	})
}

func TestSliceReaderShortReadAndOverflowBehavior(t *testing.T) {
	forEachSource(t, func(t *testing.T, open openFunc) {
		bitReader := open([]byte{0xab})
		if data, err := bitReader.ReadBitsToSlice(14); !bytes.Equal(data, []byte{0xab}) || !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("short ReadBitsToSlice = (% x, %v), want (ab, io.ErrUnexpectedEOF)", data, err)
		}
		assertEqual(t, bitReader.BitPosition(), 8)

		partialGroupReader := open([]byte{0xff})
		must(partialGroupReader.ReadBits(4))
		if data, err := partialGroupReader.ReadBitsToSlice(6); len(data) != 0 || !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("short final group = (% x, %v), want (empty, io.ErrUnexpectedEOF)", data, err)
		}
		assertEqual(t, partialGroupReader.BitPosition(), 8)

		byteReader := open([]byte{0xde, 0xad})
		if data, err := byteReader.ReadBytesToSlice(3); !bytes.Equal(data, []byte{0xde, 0xad}) || !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("short ReadBytesToSlice = (% x, %v), want (de ad, io.ErrUnexpectedEOF)", data, err)
		}
		assertEqual(t, byteReader.BitPosition(), 16)

		overflowReader := open([]byte{0x80})
		if _, err := overflowReader.ReadBytesToSlice(^uint64(0)); !errors.Is(err, ErrSliceLengthOverflow) {
			t.Fatalf("overflow ReadBytesToSlice error = %v, want %v", err, ErrSliceLengthOverflow)
		}
		assertEqual(t, overflowReader.BitPosition(), 0)

		maxSliceLength := uint64(^uint(0) >> 1)
		if maxSliceLength < ^uint64(0)/8 {
			bits := (maxSliceLength + 1) * 8
			if _, err := overflowReader.ReadBitsToSlice(bits); !errors.Is(err, ErrSliceLengthOverflow) {
				t.Fatalf("overflow ReadBitsToSlice error = %v, want %v", err, ErrSliceLengthOverflow)
			}
			assertEqual(t, overflowReader.BitPosition(), 0)
		}
	})
}

func TestMustSliceReaders(t *testing.T) {
	for _, order := range []BitOrder{MSBFirst, LSBFirst} {
		t.Run(orderName(order), func(t *testing.T) {
			var output bytes.Buffer
			writer := NewWriter(&output, WithBitOrder(order))
			mustSucceed(writer.WriteByte(0xab))
			mustSucceed(writer.WriteBits(0x15, 6))
			must(writer.Write([]byte{0xde, 0xad}))
			mustSucceed(writer.Close())

			reader := NewReader(bytes.NewReader(output.Bytes()), WithBitOrder(order))
			assertBytes(t, reader.MustReadBitsToSlice(14), []byte{0xab, 0x15})
			assertBytes(t, reader.MustReadBytesToSlice(2), []byte{0xde, 0xad})
		})
	}

	assertPanicsWithError(t, io.EOF, func() {
		NewReader(bytes.NewReader(nil)).MustReadBitsToSlice(1)
	})
	assertPanicsWithError(t, io.ErrUnexpectedEOF, func() {
		NewReader(bytes.NewReader([]byte{0})).MustReadBytesToSlice(2)
	})
	assertPanicsWithError(t, ErrSliceLengthOverflow, func() {
		NewReader(bytes.NewReader(nil)).MustReadBytesToSlice(^uint64(0))
	})
}

func TestAlignmentAndPadding(t *testing.T) {
	forEachSource(t, func(t *testing.T, open openFunc) {
		var output bytes.Buffer
		writer := NewWriter(&output)
		mustSucceed(writer.WriteBits(0x5, 3))
		assertEqual(t, must(writer.PadToByte(true)), 5)
		assertEqual(t, must(writer.Align()), 0)
		mustSucceed(writer.WriteBool(true))
		mustSucceed(writer.Close())
		assertBytes(t, output.Bytes(), []byte{0xbf, 0x80})
		assertEqual(t, writer.BitPosition(), 16)
		if !writer.ByteAligned() {
			t.Fatal("Writer is not byte-aligned after Close")
		}

		reader := open([]byte{0xb5, 0xaa})
		value := must(reader.ReadBits(3))
		assertEqual(t, value, 0x5)
		assertEqual(t, reader.Align(), 5)
		valueByte := must(reader.ReadByte())
		assertEqual(t, valueByte, 0xaa)
		assertEqual(t, reader.BitPosition(), 16)
	})
}

func TestStringHelpers(t *testing.T) {
	forEachSource(t, func(t *testing.T, open openFunc) {
		const fixed = "fixed"
		nullTerminated := string([]byte{'n', 'u', 'l', 'l', 0xff})

		var output bytes.Buffer
		writer := NewWriter(&output)
		assertEqual(t, must(writer.WriteString(fixed)), len(fixed))
		assertEqual(t, must(writer.WriteString(nullTerminated)), len(nullTerminated))
		mustSucceed(writer.WriteByte(0))
		mustSucceed(writer.Close())

		reader := open(output.Bytes())
		assertEqual(t, must(reader.ReadStringToLength(uint64(len(fixed)))), fixed)
		assertEqual(t, must(reader.ReadStringToNull()), nullTerminated)

		emptyReader := open([]byte{0})
		assertEqual(t, must(emptyReader.ReadStringToNull()), "")
		assertEqual(t, emptyReader.BitPosition(), 8)

		zeroLengthReader := open(nil)
		assertEqual(t, must(zeroLengthReader.ReadStringToLength(0)), "")

		partialNullReader := open([]byte("partial"))
		if value, err := partialNullReader.ReadStringToNull(); value != "partial" || !errors.Is(err, io.EOF) {
			t.Fatalf("unterminated ReadStringToNull = (%q, %v), want (\"partial\", io.EOF)", value, err)
		}

		partialLengthReader := open([]byte("part"))
		if value, err := partialLengthReader.ReadStringToLength(5); value != "part" || !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("short ReadStringToLength = (%q, %v), want (\"part\", io.ErrUnexpectedEOF)", value, err)
		}

		fixedNullReader := open([]byte{'d', 'e', 'm', 'o', 0, 'x', 'y', 'z', 0xa5})
		assertEqual(t, must(fixedNullReader.ReadStringToLength(8)), "demo")
		assertEqual(t, must(fixedNullReader.ReadByte()), 0xa5)

		partialFixedNullReader := open([]byte{'d', 'e', 'm', 'o', 0})
		if value, err := partialFixedNullReader.ReadStringToLength(8); value != "demo" || !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("short null-terminated ReadStringToLength = (%q, %v), want (\"demo\", io.ErrUnexpectedEOF)", value, err)
		}

		overflowReader := open([]byte{0x80})
		if _, err := overflowReader.ReadStringToLength(^uint64(0)); !errors.Is(err, ErrStringLengthOverflow) {
			t.Fatalf("overflow ReadStringToLength error = %v, want %v", err, ErrStringLengthOverflow)
		}
		assertEqual(t, overflowReader.BitPosition(), 0)
	})
}

func TestStringHelpersAtUnalignedPositions(t *testing.T) {
	forEachSource(t, func(t *testing.T, open openFunc) {
		for _, order := range []BitOrder{MSBFirst, LSBFirst} {
			t.Run(orderName(order), func(t *testing.T) {
				var output bytes.Buffer
				writer := NewWriter(&output, WithBitOrder(order))
				mustSucceed(writer.WriteBits(0x5, 3))
				assertEqual(t, must(writer.WriteString("abc")), 3)
				mustSucceed(writer.WriteByte(0))
				mustSucceed(writer.Close())

				reader := open(output.Bytes(), WithBitOrder(order))
				assertEqual(t, must(reader.ReadBits(3)), 0x5)
				assertEqual(t, must(reader.ReadStringToLength(3)), "abc")
				assertEqual(t, must(reader.ReadStringToNull()), "")
			})
		}
	})
}

func TestMustStringHelpers(t *testing.T) {
	var output bytes.Buffer
	writer := NewWriter(&output)
	assertEqual(t, writer.MustWriteString("hello"), 5)
	writer.MustWriteByte(0)
	assertEqual(t, writer.MustWriteString("world"), 5)
	writer.MustClose()

	reader := NewReader(bytes.NewReader(output.Bytes()))
	assertEqual(t, reader.MustReadStringToNull(), "hello")
	assertEqual(t, reader.MustReadStringToLength(5), "world")

	assertPanicsWithError(t, io.EOF, func() {
		NewReader(bytes.NewReader([]byte("unterminated"))).MustReadStringToNull()
	})
	assertPanicsWithError(t, ErrStringLengthOverflow, func() {
		NewReader(bytes.NewReader(nil)).MustReadStringToLength(^uint64(0))
	})
	assertPanicsWithError(t, io.ErrShortWrite, func() {
		NewWriter(zeroWriter{}).MustWriteString("x")
	})
}

func TestSkipBitsAtUnalignedPosition(t *testing.T) {
	forEachSource(t, func(t *testing.T, open openFunc) {
		reader := open([]byte{0xf0, 0x0f, 0xaa})
		assertEqual(t, must(reader.ReadBits(3)), 0x7)
		mustSucceed(reader.SkipBits(7))
		assertEqual(t, must(reader.ReadBits(6)), 0x0f)
		assertEqual(t, reader.BitPosition(), 16)
		if !reader.ByteAligned() {
			t.Fatal("Reader is not byte-aligned")
		}
		mustSucceed(reader.SkipBytes(1))
		assertEqual(t, reader.BitPosition(), 24)
	})
}

func TestValidationDoesNotChangeStreamState(t *testing.T) {
	var output bytes.Buffer
	writer := NewWriter(&output)
	for _, test := range []struct {
		value uint64
		count uint8
		err   error
	}{
		{value: 0x8, count: 3, err: ErrValueOverflow},
		{value: 0, count: 0, err: ErrInvalidBitCount},
		{value: 0, count: 65, err: ErrInvalidBitCount},
	} {
		assertError(t, writer.WriteBits(test.value, test.count), test.err)
	}
	assertEqual(t, writer.BitPosition(), 0)
	assertError(t, writer.WriteUint16WithOrder(nil, 0x1234), ErrNilByteOrder)
	mustSucceed(writer.Close())
	if got := output.Bytes(); len(got) != 0 {
		t.Fatalf("wire = % x, want empty", got)
	}

	reader := NewReader(bytes.NewReader([]byte{0x80}))
	for _, count := range []uint8{0, 65} {
		if _, err := reader.ReadBits(count); !errors.Is(err, ErrInvalidBitCount) {
			t.Fatalf("ReadBits(%d) error = %v, want %v", count, err, ErrInvalidBitCount)
		}
	}
	assertEqual(t, reader.BitPosition(), 0)
	assertEqual(t, must(reader.ReadBits(1)), 1)

	invalidReader := NewReader(bytes.NewReader([]byte{0xff}), WithBitOrder(BitOrder(99)))
	if _, err := invalidReader.ReadBool(); !errors.Is(err, ErrInvalidBitOrder) {
		t.Fatalf("invalid Reader error = %v, want %v", err, ErrInvalidBitOrder)
	}
	invalidWriter := NewWriter(io.Discard, WithBitOrder(BitOrder(99)))
	assertError(t, invalidWriter.WriteBool(true), ErrInvalidBitOrder)
	invalidByteOrderReader := NewReader(bytes.NewReader([]byte{0, 0}), WithByteOrder(nil))
	if _, err := invalidByteOrderReader.ReadUint16(); !errors.Is(err, ErrNilByteOrder) {
		t.Fatalf("invalid byte-order Reader error = %v, want %v", err, ErrNilByteOrder)
	}
	invalidByteOrderWriter := NewWriter(io.Discard, WithByteOrder(nil))
	assertError(t, invalidByteOrderWriter.WriteUint16(0), ErrNilByteOrder)
	assertError(t, reader.SkipBytes(^uint64(0)/8+1), ErrBitCountOverflow)
}

func TestReadBitsDistinguishesCleanAndPartialEOF(t *testing.T) {
	forEachSource(t, func(t *testing.T, open openFunc) {
		tests := []struct {
			name    string
			data    []byte
			prefix  uint8
			count   uint8
			wantErr error
			wantPos uint64
		}{
			{
				name:    "clean EOF at the start of a field",
				count:   1,
				wantErr: io.EOF,
				wantPos: 0,
			},
			{
				name:    "aligned truncated field",
				data:    []byte{0xa5},
				count:   9,
				wantErr: io.ErrUnexpectedEOF,
				wantPos: 8,
			},
			{
				name:    "unaligned truncated field",
				data:    []byte{0xa5},
				prefix:  3,
				count:   6,
				wantErr: io.ErrUnexpectedEOF,
				wantPos: 8,
			},
			{
				name:    "clean EOF after a complete prior field",
				data:    []byte{0xa5},
				prefix:  8,
				count:   1,
				wantErr: io.EOF,
				wantPos: 8,
			},
		}

		for _, order := range []BitOrder{MSBFirst, LSBFirst} {
			for _, test := range tests {
				t.Run(orderName(order)+"/"+test.name, func(t *testing.T) {
					reader := open(test.data, WithBitOrder(order))
					if test.prefix != 0 {
						must(reader.ReadBits(test.prefix))
					}

					value, err := reader.ReadBits(test.count)
					assertEqual(t, value, 0)
					if !errors.Is(err, test.wantErr) {
						t.Fatalf("ReadBits(%d) error = %v, want %v", test.count, err, test.wantErr)
					}
					assertEqual(t, reader.BitPosition(), test.wantPos)
				})
			}
		}
	})
}

func TestReadBitsPreservesNonEOFErrors(t *testing.T) {
	injected := errors.New("injected read failure")
	reader := NewReader(&errorAfterReader{data: []byte{0x80}, err: injected})
	if value, err := reader.ReadBits(9); value != 0 || !errors.Is(err, injected) {
		t.Fatalf("ReadBits = (%#x, %v), want (0, injected error)", value, err)
	}
	assertEqual(t, reader.BitPosition(), 8)
}

func TestEOFAndWriterFailureBehavior(t *testing.T) {
	reader := NewReader(bytes.NewReader([]byte{0x80}))
	if _, err := reader.ReadBits(9); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("ReadBits error = %v, want io.ErrUnexpectedEOF", err)
	}
	assertEqual(t, reader.BitPosition(), 8)

	writer := NewWriter(zeroWriter{})
	assertError(t, writer.WriteByte(0xaa), io.ErrShortWrite)
	assertEqual(t, writer.BitPosition(), 8)
	assertError(t, writer.WriteBool(true), io.ErrShortWrite)
	assertError(t, writer.Close(), io.ErrShortWrite)
}

func TestRandomFieldRoundTrips(t *testing.T) {
	forEachSource(t, func(t *testing.T, open openFunc) {
		for _, order := range []BitOrder{MSBFirst, LSBFirst} {
			t.Run(orderName(order), func(t *testing.T) {
				random := rand.New(rand.NewPCG(1234, 5678))
				fields := make([]bitField, 256)
				for index := range fields {
					count := uint8(random.IntN(64) + 1)
					value := random.Uint64()
					if count < 64 {
						value &= uint64(1)<<count - 1
					}
					fields[index] = bitField{value: value, count: count}
				}

				var output bytes.Buffer
				writer := NewWriter(&output, WithBitOrder(order))
				for _, field := range fields {
					mustSucceed(writer.WriteBits(field.value, field.count))
				}
				mustSucceed(writer.Close())

				reader := open(output.Bytes(), WithBitOrder(order))
				for _, field := range fields {
					value := must(reader.ReadBits(field.count))
					assertEqual(t, value, field.value)
				}
			})
		}
	})
}

func TestMustWrappers(t *testing.T) {
	var output bytes.Buffer
	writer := NewWriter(&output)
	writer.MustWriteBool(true)
	writer.MustWriteBits(0x3, 2)
	assertEqual(t, writer.MustPadToByte(false), 5)
	assertEqual(t, writer.MustAlign(), 0)
	writer.MustWriteByte(0x7e)
	assertEqual(t, writer.MustWrite([]byte{0xaa, 0xbb}), 2)
	writer.MustClose()
	assertBytes(t, output.Bytes(), []byte{0xe0, 0x7e, 0xaa, 0xbb})

	reader := NewReaderFromBytes(output.Bytes())
	assertEqual(t, reader.MustReadBool(), true)
	assertEqual(t, reader.MustReadBits(2), 0x3)
	reader.Align()
	assertEqual(t, reader.MustReadByte(), 0x7e)

	assertPanicsWithError(t, io.EOF, func() { NewReaderFromBytes(nil).MustReadByte() })
	assertPanicsWithError(t, ErrValueOverflow, func() { NewWriter(io.Discard).MustWriteBits(0x8, 3) })
	assertPanicsWithError(t, io.ErrShortWrite, func() { NewWriter(zeroWriter{}).MustWriteByte(0xaa) })
}

type scalarMethods[T comparable] struct {
	read          func(*Reader) (T, error)
	readOrder     func(*Reader, ByteOrder) (T, error)
	mustRead      func(*Reader) T
	mustReadOrder func(*Reader, ByteOrder) T

	write          func(*Writer, T) error
	writeOrder     func(*Writer, ByteOrder, T) error
	mustWrite      func(*Writer, T)
	mustWriteOrder func(*Writer, ByteOrder, T)
}

func testScalar[T comparable](t *testing.T, name string, value T, bigEndian []byte, methods scalarMethods[T]) {
	littleEndian := slices.Clone(bigEndian)
	slices.Reverse(littleEndian)

	t.Run(name, func(t *testing.T) {
		for _, test := range []struct {
			order, other ByteOrder
			wire         []byte
		}{
			{BigEndian, LittleEndian, bigEndian},
			{LittleEndian, BigEndian, littleEndian},
		} {
			wire := bytes.Repeat(test.wire, 4)

			// The WithOrder methods must override the writer's and reader's default.
			var output bytes.Buffer
			writer := NewWriter(&output, WithByteOrder(test.order))
			mustSucceed(methods.write(writer, value))
			methods.mustWrite(writer, value)
			writer = NewWriter(&output, WithByteOrder(test.other))
			mustSucceed(methods.writeOrder(writer, test.order, value))
			methods.mustWriteOrder(writer, test.order, value)
			assertBytes(t, output.Bytes(), wire)

			forEachSource(t, func(t *testing.T, open openFunc) {
				reader := open(wire, WithByteOrder(test.order))
				assertEqual(t, must(methods.read(reader)), value)
				assertEqual(t, methods.mustRead(reader), value)
				reader = open(wire, WithByteOrder(test.other))
				assertEqual(t, must(methods.readOrder(reader, test.order)), value)
				assertEqual(t, methods.mustReadOrder(reader, test.order), value)
			})
		}

		_, err := methods.readOrder(NewReaderFromBytes(bigEndian), nil)
		assertError(t, err, ErrNilByteOrder)
		assertError(t, methods.writeOrder(NewWriter(&bytes.Buffer{}), nil, value), ErrNilByteOrder)
		_, err = methods.read(nil)
		assertError(t, err, ErrNilReader)
		assertError(t, methods.write(nil, value), ErrNilWriter)
	})
}

func TestScalars(t *testing.T) {
	testScalar(t, "uint16", uint16(0x1234), []byte{0x12, 0x34}, scalarMethods[uint16]{
		(*Reader).ReadUint16, (*Reader).ReadUint16WithOrder, (*Reader).MustReadUint16, (*Reader).MustReadUint16WithOrder,
		(*Writer).WriteUint16, (*Writer).WriteUint16WithOrder, (*Writer).MustWriteUint16, (*Writer).MustWriteUint16WithOrder,
	})
	testScalar(t, "int16", int16(-12345), []byte{0xcf, 0xc7}, scalarMethods[int16]{
		(*Reader).ReadInt16, (*Reader).ReadInt16WithOrder, (*Reader).MustReadInt16, (*Reader).MustReadInt16WithOrder,
		(*Writer).WriteInt16, (*Writer).WriteInt16WithOrder, (*Writer).MustWriteInt16, (*Writer).MustWriteInt16WithOrder,
	})
	testScalar(t, "uint32", uint32(0x89abcdef), []byte{0x89, 0xab, 0xcd, 0xef}, scalarMethods[uint32]{
		(*Reader).ReadUint32, (*Reader).ReadUint32WithOrder, (*Reader).MustReadUint32, (*Reader).MustReadUint32WithOrder,
		(*Writer).WriteUint32, (*Writer).WriteUint32WithOrder, (*Writer).MustWriteUint32, (*Writer).MustWriteUint32WithOrder,
	})
	testScalar(t, "int32", int32(-1234567), []byte{0xff, 0xed, 0x29, 0x79}, scalarMethods[int32]{
		(*Reader).ReadInt32, (*Reader).ReadInt32WithOrder, (*Reader).MustReadInt32, (*Reader).MustReadInt32WithOrder,
		(*Writer).WriteInt32, (*Writer).WriteInt32WithOrder, (*Writer).MustWriteInt32, (*Writer).MustWriteInt32WithOrder,
	})
	testScalar(t, "uint64", uint64(0x0123456789abcdef), []byte{0x01, 0x23, 0x45, 0x67, 0x89, 0xab, 0xcd, 0xef}, scalarMethods[uint64]{
		(*Reader).ReadUint64, (*Reader).ReadUint64WithOrder, (*Reader).MustReadUint64, (*Reader).MustReadUint64WithOrder,
		(*Writer).WriteUint64, (*Writer).WriteUint64WithOrder, (*Writer).MustWriteUint64, (*Writer).MustWriteUint64WithOrder,
	})
	testScalar(t, "int64", int64(-123456789012345), []byte{0xff, 0xff, 0x8f, 0xb7, 0x79, 0xf2, 0x20, 0x87}, scalarMethods[int64]{
		(*Reader).ReadInt64, (*Reader).ReadInt64WithOrder, (*Reader).MustReadInt64, (*Reader).MustReadInt64WithOrder,
		(*Writer).WriteInt64, (*Writer).WriteInt64WithOrder, (*Writer).MustWriteInt64, (*Writer).MustWriteInt64WithOrder,
	})
	testScalar(t, "float32", math.Float32frombits(0x40490fdb), []byte{0x40, 0x49, 0x0f, 0xdb}, scalarMethods[float32]{
		(*Reader).ReadFloat32, (*Reader).ReadFloat32WithOrder, (*Reader).MustReadFloat32, (*Reader).MustReadFloat32WithOrder,
		(*Writer).WriteFloat32, (*Writer).WriteFloat32WithOrder, (*Writer).MustWriteFloat32, (*Writer).MustWriteFloat32WithOrder,
	})
	testScalar(t, "float64", math.Float64frombits(0x400921fb54442d18), []byte{0x40, 0x09, 0x21, 0xfb, 0x54, 0x44, 0x2d, 0x18}, scalarMethods[float64]{
		(*Reader).ReadFloat64, (*Reader).ReadFloat64WithOrder, (*Reader).MustReadFloat64, (*Reader).MustReadFloat64WithOrder,
		(*Writer).WriteFloat64, (*Writer).WriteFloat64WithOrder, (*Writer).MustWriteFloat64, (*Writer).MustWriteFloat64WithOrder,
	})
}

func TestByteScalars(t *testing.T) {
	var output bytes.Buffer
	writer := NewWriter(&output)
	mustSucceed(writer.WriteUint8(0xfe))
	mustSucceed(writer.WriteInt8(-2))
	writer.MustWriteUint8(0xfe)
	writer.MustWriteInt8(-2)
	assertBytes(t, output.Bytes(), []byte{0xfe, 0xfe, 0xfe, 0xfe})

	reader := NewReaderFromBytes(output.Bytes())
	assertEqual(t, must(reader.ReadUint8()), 0xfe)
	assertEqual(t, must(reader.ReadInt8()), -2)
	assertEqual(t, reader.MustReadUint8(), 0xfe)
	assertEqual(t, reader.MustReadInt8(), -2)
}

func assertEqual[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func assertBytes(t *testing.T, got, want []byte) {
	t.Helper()
	if !bytes.Equal(got, want) {
		t.Fatalf("got % x, want % x", got, want)
	}
}

func assertError(t *testing.T, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("error = %v, want %v", err, want)
	}
}

type openFunc func(data []byte, options ...Option) *Reader

// forEachSource runs test against a random-access and a forward-only source,
// which take different paths through Reader.
func forEachSource(t *testing.T, test func(t *testing.T, open openFunc)) {
	t.Run("random access", func(t *testing.T) {
		test(t, NewReaderFromBytes)
	})
	t.Run("stream", func(t *testing.T) {
		test(t, func(data []byte, options ...Option) *Reader {
			return NewReader(bytes.NewBuffer(data), options...)
		})
	})
}

type zeroWriter struct{}

func (zeroWriter) Write([]byte) (int, error) {
	return 0, nil
}

func orderName(order BitOrder) string {
	if order == MSBFirst {
		return "MSB first"
	}
	return "LSB first"
}

func assertPanicsWithError(t *testing.T, want error, call func()) {
	t.Helper()
	defer func() {
		t.Helper()
		err, _ := recover().(error)
		assertError(t, err, want)
	}()
	call()
}

func TestReaderDetectsRandomAccessSources(t *testing.T) {
	data := []byte{0x91, 0x23, 0x45, 0x67}
	section := io.NewSectionReader(bytes.NewReader(data), 1, 2)
	hiddenPosition := bytes.NewReader(data)
	must(hiddenPosition.Seek(1, io.SeekStart))
	tests := []struct {
		name string
		in   io.Reader
		want []byte
	}{
		{name: "bytes reader", in: bytes.NewReader(data), want: data},
		{name: "string reader", in: strings.NewReader(string(data)), want: data},
		{name: "section reader", in: section, want: data[1:3]},
		{name: "custom size", in: &sizedAtSource{data: data, size: int64(len(data))}, want: data},
		{name: "custom size without seeker", in: &nonSeekingSizedAtSource{reader: hiddenPosition}, want: data},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			reader := NewReader(test.in)
			assertEqual(t, must(reader.BitsRemaining()), uint64(len(test.want))*8)
			fork := must(reader.Fork())
			got, err := fork.ReadBytesToSlice(uint64(len(test.want)))
			if err != nil || !bytes.Equal(got, test.want) {
				t.Fatalf("fork ReadBytesToSlice = (% x, %v), want (% x, nil)", got, err, test.want)
			}
		})
	}
}

func TestReaderPrefersSizeOverStat(t *testing.T) {
	statFailure := errors.New("Stat must not be called")
	source := &sizedStatSource{
		sizedAtSource: &sizedAtSource{data: []byte{0x80}, size: 1},
		statErr:       statFailure,
	}
	reader := NewReader(source)
	must(reader.Fork())
	if source.statCalls != 0 {
		t.Fatalf("Stat calls = %d, want 0", source.statCalls)
	}
}

func TestReaderDetectsRegularFilesAndPreservesOffset(t *testing.T) {
	path := t.TempDir() + "/input.bin"
	data := []byte{0xde, 0xad, 0xbe, 0xef}
	mustSucceed(os.WriteFile(path, data, 0o600))
	file := must(os.Open(path))
	defer file.Close()
	must(file.Seek(1, io.SeekStart))

	reader := NewReader(file)
	assertEqual(t, must(reader.BitsRemaining()), 24)
	if got, err := reader.ReadBytesToSlice(2); err != nil || !bytes.Equal(got, []byte{0xad, 0xbe}) {
		t.Fatalf("ReadBytesToSlice = (% x, %v), want (ad be, nil)", got, err)
	}
	if position, err := file.Seek(0, io.SeekCurrent); err != nil || position != 1 {
		t.Fatalf("file offset after Reader reads = (%d, %v), want (1, nil)", position, err)
	}
}

func TestReaderKeepsForwardOnlyWrappersForwardOnly(t *testing.T) {
	reader := NewReader(bufio.NewReader(bytes.NewReader([]byte{0x80})))
	if _, err := reader.PeekBits(0); !errors.Is(err, ErrInvalidBitCount) {
		t.Fatalf("PeekBits(0) error = %v, want %v", err, ErrInvalidBitCount)
	}
	if _, err := reader.PeekBits(1); !errors.Is(err, ErrRandomAccessUnavailable) {
		t.Fatalf("PeekBits(1) error = %v, want %v", err, ErrRandomAccessUnavailable)
	}
	if fork, err := reader.Fork(); fork != nil || !errors.Is(err, ErrRandomAccessUnavailable) {
		t.Fatalf("Fork = (%v, %v), want (nil, %v)", fork, err, ErrRandomAccessUnavailable)
	}
	if _, err := reader.BitsRemaining(); !errors.Is(err, ErrRemainingBitsUnavailable) {
		t.Fatalf("BitsRemaining error = %v, want %v", err, ErrRemainingBitsUnavailable)
	}
	assertEqual(t, must(reader.ReadBits(1)), 1)
}

func TestRandomAccessBoundsAndNoIOSkips(t *testing.T) {
	source := &sizedAtSource{data: []byte{0x96, 0x3c, 0xa5}, size: 3}
	reader := NewReader(source)
	source.readCalls = 0
	source.readAtCalls = 0
	source.seekCalls = 0

	mustSucceed(reader.SkipBits(3))
	fork := must(reader.Fork())
	child := must(reader.ForkAndSkip(8))
	assertEqual(t, must(child.BitsRemaining()), 8)
	if source.readCalls != 0 || source.readAtCalls != 0 || source.seekCalls != 0 {
		t.Fatalf("cursor operations performed I/O: Read=%d ReadAt=%d Seek=%d", source.readCalls, source.readAtCalls, source.seekCalls)
	}
	assertEqual(t, reader.BitPosition(), 11)
	assertEqual(t, fork.BitPosition(), 3)

	want := referenceReadBits(source.data, 3, 8, MSBFirst)
	assertEqual(t, must(child.ReadBits(8)), want)
	if source.readCalls != 0 || source.readAtCalls == 0 {
		t.Fatalf("random child read used Read=%d and ReadAt=%d, want Read=0 and ReadAt>0", source.readCalls, source.readAtCalls)
	}
	if _, err := child.ReadBool(); !errors.Is(err, io.EOF) {
		t.Fatalf("child read at bound error = %v, want io.EOF", err)
	}
}

func TestForkAndSkipNestedBoundsAndAlignment(t *testing.T) {
	data := []byte{0x96, 0x3c, 0xa5, 0x5a}
	for _, order := range []BitOrder{MSBFirst, LSBFirst} {
		t.Run(orderName(order), func(t *testing.T) {
			parent := NewReader(bytes.NewReader(data), WithBitOrder(order))
			mustSucceed(parent.SkipBits(3))
			first := must(parent.ForkAndSkip(16))
			second := must(first.ForkAndSkip(8))
			assertEqual(t, second.BitPosition(), 3)
			assertEqual(t, must(second.BitsRemaining()), 8)
			assertEqual(t, must(second.ReadBits(8)), referenceReadBits(data, 3, 8, order))
			if _, err := second.ReadBool(); !errors.Is(err, io.EOF) {
				t.Fatalf("second read past bound error = %v, want io.EOF", err)
			}
			assertEqual(t, must(first.ReadBits(8)), referenceReadBits(data, 11, 8, order))
			assertEqual(t, parent.BitPosition(), 19)

			alignReader := NewReader(bytes.NewReader(data), WithBitOrder(order))
			mustSucceed(alignReader.SkipBits(3))
			limited := must(alignReader.ForkAndSkip(8))
			must(limited.ReadBits(6))
			assertEqual(t, limited.Align(), 2)
			assertEqual(t, limited.BitPosition(), 11)
			assertEqual(t, must(limited.BitsRemaining()), 0)
		})
	}
}

func TestRandomAccessSkipBoundaries(t *testing.T) {
	reader := NewReader(bytes.NewReader([]byte{0x80}))
	assertError(t, reader.SkipBits(12), io.ErrUnexpectedEOF)
	assertEqual(t, reader.BitPosition(), 8)
	assertError(t, reader.SkipBits(1), io.EOF)
}

func TestBoundedReadConsumesPartialLogicalByte(t *testing.T) {
	reader := NewReader(bytes.NewReader([]byte{0x96, 0x3c}))
	mustSucceed(reader.SkipBits(3))
	child := must(reader.ForkAndSkip(8))
	must(child.ReadBits(5))
	var data [1]byte
	if count, err := child.Read(data[:]); count != 0 || !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("bounded Read = (%d, %v), want (0, io.ErrUnexpectedEOF)", count, err)
	}
	assertEqual(t, child.BitPosition(), 11)
}

func TestPeekBitsPreservesState(t *testing.T) {
	data := []byte{0x96, 0x3c, 0xa5, 0x5a, 0x78, 0x9a, 0xbc, 0xde, 0xf0}
	for _, order := range []BitOrder{MSBFirst, LSBFirst} {
		t.Run(orderName(order), func(t *testing.T) {
			for width := uint8(1); width <= 64; width++ {
				reader := NewReader(bytes.NewReader(data), WithBitOrder(order))
				mustSucceed(reader.SkipBits(5))
				beforePosition := reader.BitPosition()
				beforeRemaining := must(reader.BitsRemaining())
				value, err := reader.PeekBits(width)
				want := referenceReadBits(data, 5, width, order)
				if err != nil || value != want {
					t.Fatalf("PeekBits(%d) = (%#x, %v), want (%#x, nil)", width, value, err, want)
				}
				assertEqual(t, reader.BitPosition(), beforePosition)
				assertEqual(t, must(reader.BitsRemaining()), beforeRemaining)
				assertEqual(t, must(reader.ReadBits(width)), want)
			}
		})
	}
}

func TestPeekBitsFailureAndMustWrapperPreserveState(t *testing.T) {
	stateReader := NewReader(bytes.NewReader([]byte{0x96, 0x3c}))
	must(stateReader.ReadBits(3))
	beforeState := readerCursorState(stateReader)
	assertEqual(t, must(stateReader.PeekBits(10)), referenceReadBits([]byte{0x96, 0x3c}, 3, 10, MSBFirst))
	if afterState := readerCursorState(stateReader); afterState != beforeState {
		t.Fatalf("successful PeekBits changed buffered state from %#v to %#v", beforeState, afterState)
	}
	if first, err := stateReader.PeekBits(7); err != nil {
		t.Fatalf("first repeated PeekBits: %v", err)
	} else if second, err := stateReader.PeekBits(7); err != nil || second != first {
		t.Fatalf("repeated PeekBits = (%#x, %v), want (%#x, nil)", second, err, first)
	}

	reader := NewReader(bytes.NewReader([]byte{0xa5}))
	mustSucceed(reader.SkipBits(4))
	beforeFailure := readerCursorState(reader)
	if value, err := reader.PeekBits(5); value != 0 || !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("partial PeekBits = (%#x, %v), want (0, io.ErrUnexpectedEOF)", value, err)
	}
	if afterFailure := readerCursorState(reader); afterFailure != beforeFailure {
		t.Fatalf("failed PeekBits changed state from %#v to %#v", beforeFailure, afterFailure)
	}
	assertEqual(t, reader.BitPosition(), 4)
	assertEqual(t, must(reader.ReadBits(4)), 0x5)

	sourceErr := errors.New("read-at failure")
	source := &sizedAtSource{data: []byte{0x80}, size: 1, readAtErr: sourceErr}
	errorReader := NewReader(source)
	if _, err := errorReader.PeekBits(1); !errors.Is(err, sourceErr) {
		t.Fatalf("source-error PeekBits error = %v, want %v", err, sourceErr)
	}
	assertEqual(t, errorReader.BitPosition(), 0)
	source.readAtErr = nil
	assertEqual(t, must(errorReader.ReadBits(1)), 1)
	if _, err := errorReader.PeekBits(65); !errors.Is(err, ErrInvalidBitCount) {
		t.Fatalf("PeekBits(65) error = %v, want %v", err, ErrInvalidBitCount)
	}

	assertPanicsWithError(t, ErrInvalidBitCount, func() {
		NewReader(bytes.NewReader([]byte{0})).MustPeekBits(0)
	})
	assertEqual(t, NewReader(bytes.NewReader([]byte{0x80})).MustPeekBits(1), 1)
	assertPanicsWithError(t, ErrRandomAccessUnavailable, func() {
		NewReader(bytes.NewBuffer([]byte{0})).MustPeekBits(1)
	})
}

func TestReaderRejectsInvalidRandomAccessExtents(t *testing.T) {
	statFailure := errors.New("stat failure")
	seekFailure := errors.New("seek failure")
	tests := []struct {
		name string
		in   io.Reader
		want error
	}{
		{
			name: "negative size",
			in:   &sizedAtSource{data: []byte{0}, size: -1},
			want: ErrInvalidSize,
		},
		{
			name: "origin beyond size",
			in:   &sizedAtSource{data: []byte{0}, size: 1, position: 2},
			want: ErrInvalidSize,
		},
		{
			name: "bit count overflow",
			in:   &sizedAtSource{size: math.MaxInt64},
			want: ErrBitCountOverflow,
		},
		{
			name: "origin error",
			in:   &sizedAtSource{data: []byte{0}, size: 1, seekErr: seekFailure},
			want: seekFailure,
		},
		{
			name: "stat error",
			in:   &statErrorAtSource{err: statFailure},
			want: statFailure,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			reader := NewReader(test.in)
			if _, err := reader.ReadBool(); !errors.Is(err, test.want) {
				t.Fatalf("ReadBool error = %v, want %v", err, test.want)
			}
			if _, err := reader.Fork(); !errors.Is(err, test.want) {
				t.Fatalf("Fork error = %v, want %v", err, test.want)
			}
		})
	}
}

func TestRandomAccessPrematurePhysicalEOF(t *testing.T) {
	reader := NewReader(&sizedAtSource{data: []byte{0x80}, size: 2})
	if _, err := reader.ReadBits(9); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("ReadBits error = %v, want io.ErrUnexpectedEOF", err)
	}
	assertEqual(t, reader.BitPosition(), 8)
}

func TestRandomAccessCapturesBoundsOnce(t *testing.T) {
	source := &sizedAtSource{data: []byte{0x80}, size: 1}
	reader := NewReader(source)
	source.data = append(source.data, 0x40)
	source.size = 2
	assertEqual(t, must(reader.BitsRemaining()), 8)
	must(reader.ReadByte())
	if _, err := reader.ReadByte(); !errors.Is(err, io.EOF) {
		t.Fatalf("ReadByte beyond captured bound error = %v, want io.EOF", err)
	}
}

type sizedAtSource struct {
	data        []byte
	size        int64
	position    int64
	readAtErr   error
	seekErr     error
	readCalls   int
	readAtCalls int
	seekCalls   int
}

type nonSeekingSizedAtSource struct {
	reader *bytes.Reader
}

func (source *nonSeekingSizedAtSource) Read(data []byte) (int, error) {
	return source.reader.Read(data)
}

func (source *nonSeekingSizedAtSource) ReadAt(data []byte, offset int64) (int, error) {
	return source.reader.ReadAt(data, offset)
}

func (source *nonSeekingSizedAtSource) Size() int64 {
	return source.reader.Size()
}

type readerState struct {
	current  [1]byte
	hasByte  bool
	position uint64
	limit    uint64
}

func readerCursorState(reader *Reader) readerState {
	return readerState{
		current:  reader.current,
		hasByte:  reader.hasByte,
		position: reader.position,
		limit:    reader.limit,
	}
}

func (source *sizedAtSource) Read(data []byte) (int, error) {
	source.readCalls++
	if source.position >= int64(len(source.data)) {
		return 0, io.EOF
	}
	count := copy(data, source.data[source.position:])
	source.position += int64(count)
	return count, nil
}

func (source *sizedAtSource) ReadAt(data []byte, offset int64) (int, error) {
	source.readAtCalls++
	if source.readAtErr != nil {
		return 0, source.readAtErr
	}
	if offset < 0 || offset >= int64(len(source.data)) {
		return 0, io.EOF
	}
	count := copy(data, source.data[offset:])
	if count < len(data) {
		return count, io.EOF
	}
	return count, nil
}

func (source *sizedAtSource) Seek(offset int64, whence int) (int64, error) {
	source.seekCalls++
	if source.seekErr != nil {
		return 0, source.seekErr
	}
	var next int64
	switch whence {
	case io.SeekStart:
		next = offset
	case io.SeekCurrent:
		next = source.position + offset
	case io.SeekEnd:
		next = source.size + offset
	default:
		return 0, errors.New("invalid seek whence")
	}
	if next < 0 {
		return 0, errors.New("negative seek")
	}
	source.position = next
	return next, nil
}

func (source *sizedAtSource) Size() int64 {
	return source.size
}

type statErrorAtSource struct {
	err error
}

func (source *statErrorAtSource) Read([]byte) (int, error) {
	return 0, io.EOF
}

func (source *statErrorAtSource) ReadAt([]byte, int64) (int, error) {
	return 0, io.EOF
}

func (source *statErrorAtSource) Stat() (fs.FileInfo, error) {
	return nil, source.err
}

type sizedStatSource struct {
	*sizedAtSource
	statErr   error
	statCalls int
}

func (source *sizedStatSource) Stat() (fs.FileInfo, error) {
	source.statCalls++
	return nil, source.statErr
}

func TestNewReaderFromBytes(t *testing.T) {
	data := []byte{0x00, 0x00, 0x00}
	reader := NewReaderFromBytes(data,
		WithBitOrder(LSBFirst),
		WithByteOrder(LittleEndian),
	)

	// bytes.Reader retains data, so mutations made after construction are read.
	data[0] = 0x05
	data[1] = 0x34
	data[2] = 0x12

	assertEqual(t, must(reader.BitsRemaining()), 24)
	if !reader.CanFork() || !reader.CanPeek() {
		t.Fatalf("byte-slice reader capabilities = (CanFork=%t, CanPeek=%t), want both true", reader.CanFork(), reader.CanPeek())
	}

	fork := must(reader.Fork())
	assertEqual(t, must(reader.PeekBits(3)), 0x5)
	assertEqual(t, must(fork.ReadBits(3)), 0x5)
	assertEqual(t, must(reader.ReadBits(3)), 0x5)
	assertEqual(t, reader.Align(), 5)
	assertEqual(t, must(reader.ReadUint16()), 0x1234)
}

func TestReaderCapabilities(t *testing.T) {
	data := []byte{0x80}
	section := io.NewSectionReader(bytes.NewReader(data), 0, int64(len(data)))
	invalidOrder := BitOrder(99)

	tests := []struct {
		name   string
		reader *Reader
		want   bool
	}{
		{name: "byte slice", reader: NewReaderFromBytes(data), want: true},
		{name: "bytes reader", reader: NewReader(bytes.NewReader(data)), want: true},
		{name: "string reader", reader: NewReader(strings.NewReader(string(data))), want: true},
		{name: "section reader", reader: NewReader(section), want: true},
		{name: "stream", reader: NewReader(bytes.NewBuffer(data)), want: false},
		{name: "nil reader", reader: nil, want: false},
		{name: "nil input", reader: NewReader(nil), want: false},
		{name: "invalid bit order", reader: NewReader(bytes.NewReader(data), WithBitOrder(invalidOrder)), want: false},
		{name: "nil byte order", reader: NewReader(bytes.NewReader(data), WithByteOrder(nil)), want: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assertEqual(t, test.reader.CanFork(), test.want)
			assertEqual(t, test.reader.CanPeek(), test.want)
		})
	}
}

func windowTestSource() *sizedAtSource {
	data := make([]byte, 3*readerWindowSize+17)
	for i := range data {
		data[i] = byte(i*37 + i/readerWindowSize)
	}
	return &sizedAtSource{data: data, size: int64(len(data))}
}

func TestReaderWindowSequential(t *testing.T) {
	source := windowTestSource()
	reader := NewReader(source)
	for i := 0; i < len(source.data); {
		if i%7 == 0 && i+4 <= len(source.data) {
			value, err := reader.ReadUint32()
			if err != nil || value != BigEndian.Uint32(source.data[i:i+4]) {
				t.Fatalf("scalar at %d = (%x, %v)", i, value, err)
			}
			i += 4
		} else {
			value, err := reader.ReadByte()
			if err != nil || value != source.data[i] {
				t.Fatalf("byte at %d = (%x, %v)", i, value, err)
			}
			i++
		}
	}
	if source.readAtCalls != 4 {
		t.Fatalf("ReadAt calls = %d, want 4", source.readAtCalls)
	}
}

func TestReaderWindowForkAndPeek(t *testing.T) {
	source := windowTestSource()
	reader := NewReader(source)
	for range 3 {
		must(reader.PeekBits(13))
	}
	if source.readAtCalls != 1 || reader.BitPosition() != 0 {
		t.Fatalf("peeks: calls=%d position=%d", source.readAtCalls, reader.BitPosition())
	}
	fork := must(reader.Fork())
	mustSucceed(reader.SkipBytes(readerWindowSize))
	assertEqual(t, must(reader.ReadByte()), source.data[readerWindowSize])
	assertEqual(t, must(fork.ReadUint32()), BigEndian.Uint32(source.data[:4]))
	if source.readAtCalls != 2 {
		t.Fatalf("ReadAt calls = %d, want 2", source.readAtCalls)
	}
	// Cross a window during a peek, then verify the parent cursor and data.
	mustSucceed(reader.SkipBits(uint64(readerWindowSize-2)*8 + 5))
	position := reader.BitPosition()
	for range 2 {
		value, err := reader.PeekBits(32)
		if err != nil || value != referenceReadBits(source.data, position, 32, MSBFirst) {
			t.Fatalf("boundary peek = (%x, %v)", value, err)
		}
	}
	if reader.BitPosition() != position {
		t.Fatal("peek changed cursor")
	}
	value, err := reader.ReadBits(32)
	if err != nil || value != referenceReadBits(source.data, position, 32, MSBFirst) {
		t.Fatalf("read after boundary peek = (%x, %v)", value, err)
	}
}

func TestReaderWindowChildLimit(t *testing.T) {
	source := windowTestSource()
	reader := NewReader(source)
	must(reader.PeekBits(1))
	child := must(reader.ForkAndSkip(11))
	if _, err := child.ReadBits(12); !errors.Is(err, io.ErrUnexpectedEOF) || child.BitPosition() != 11 {
		t.Fatalf("child overread: position=%d err=%v", child.BitPosition(), err)
	}
	if source.readAtCalls != 1 {
		t.Fatal("child did not use shared window")
	}
}

func TestReaderWindowLargeReadBypass(t *testing.T) {
	source := windowTestSource()
	reader := NewReader(source)
	data := make([]byte, 2*readerWindowSize)
	if n, err := reader.Read(data); n != len(data) || err != nil || !bytes.Equal(data, source.data[:len(data)]) {
		t.Fatalf("large read = (%d, %v)", n, err)
	}
	if reader.window != nil || source.readAtCalls != 1 {
		t.Fatal("large read allocated or filled a window")
	}
}

func TestReaderWindowConcurrentForks(t *testing.T) {
	data := windowTestSource().data
	reader := NewReader(io.NewSectionReader(bytes.NewReader(data), 0, int64(len(data))))
	must(reader.PeekBits(1))
	fork := must(reader.Fork())
	done := make(chan error, 2)
	for _, cursor := range []*Reader{reader, fork} {
		go func() {
			for _, want := range data {
				value, err := cursor.ReadByte()
				if err != nil {
					done <- err
					return
				}
				if value != want {
					done <- errors.New("fork data changed during refill")
					return
				}
			}
			done <- nil
		}()
	}
	for range 2 {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
}

type partialWindowSource struct {
	*sizedAtSource
	err error
}

func (source *partialWindowSource) ReadAt(data []byte, offset int64) (int, error) {
	if offset >= 3 {
		return 0, source.err
	}
	n := copy(data, source.data[offset:3])
	return n, source.err
}

func TestReaderWindowPartialError(t *testing.T) {
	failure := errors.New("read failure")
	for _, readErr := range []error{failure, io.EOF, nil} {
		source := &partialWindowSource{sizedAtSource: windowTestSource(), err: readErr}
		reader := NewReader(source)
		must(reader.ReadByte())
		data := make([]byte, 4)
		n, err := reader.Read(data)
		wantErr := readErr
		if wantErr == nil {
			wantErr = io.ErrUnexpectedEOF
		}
		if n != 2 || !errors.Is(err, wantErr) || !bytes.Equal(data[:n], source.data[1:3]) || reader.BitPosition() != 24 {
			t.Fatalf("partial read = (%d, %v), position=%d", n, err, reader.BitPosition())
		}
	}
}

// seekOnlySource hides every optional interface except io.Seeker.
type seekOnlySource struct {
	io.ReadSeeker
}

func TestSkipErrors(t *testing.T) {
	forEachSource(t, func(t *testing.T, open openFunc) {
		for _, test := range []struct {
			name         string
			size         int
			prefix, skip uint64
			want         error
		}{
			{"nothing left", 1, 8, 1, io.EOF},
			{"empty skip at end", 1, 8, 0, nil},
			{"past end from boundary", 1, 0, 12, io.ErrUnexpectedEOF},
			{"past end after partial byte", 1, 3, 13, io.ErrUnexpectedEOF},
			{"past end after several chunks", 8192, 0, 8192*8 + 8, io.ErrUnexpectedEOF},
			{"exactly to end", 8192, 3, 8192*8 - 3, nil},
		} {
			t.Run(test.name, func(t *testing.T) {
				reader := open(make([]byte, test.size))
				mustSucceed(reader.SkipBits(test.prefix))
				assertError(t, reader.SkipBits(test.skip), test.want)
				assertEqual(t, reader.BitPosition(), uint64(test.size)*8)
			})
		}
	})
}

func TestSkipPreservesNonEOFErrors(t *testing.T) {
	injected := errors.New("injected read failure")
	reader := NewReader(&errorAfterReader{data: []byte{1, 2}, err: injected})
	assertError(t, reader.SkipBytes(3), injected)
	assertEqual(t, reader.BitPosition(), 16)
}

func TestBitsRemainingFromSeeker(t *testing.T) {
	source := seekOnlySource{bytes.NewReader([]byte{0xb5, 0x79, 0x12})}
	must(source.Seek(1, io.SeekStart))
	reader := NewReader(source)
	assertEqual(t, reader.CanFork(), false)
	assertEqual(t, must(reader.BitsRemaining()), 16)
	assertEqual(t, must(reader.ReadBits(3)), 0x3)
	assertEqual(t, must(reader.BitsRemaining()), 13)
	assertEqual(t, must(reader.ReadBits(13)), 0x1912)
	assertEqual(t, must(reader.BitsRemaining()), 0)
}

func FuzzReadBitsTruncation(f *testing.F) {
	f.Add([]byte{}, uint8(0), uint8(0), uint8(0))
	f.Add([]byte{0xa5}, uint8(0), uint8(0), uint8(8))
	f.Add([]byte{0xa5}, uint8(1), uint8(3), uint8(5))
	f.Add([]byte{0xa5, 0x5a}, uint8(1), uint8(7), uint8(63))

	f.Fuzz(func(t *testing.T, data []byte, orderCode, prefix, countCode uint8) {
		data = limitFuzzData(data)
		order := fuzzBitOrder(orderCode)
		prefix %= 8
		count := countCode%64 + 1
		totalBits := uint64(len(data)) * 8
		if uint64(prefix) > totalBits {
			return
		}

		reader := NewReader(bytes.NewReader(data), WithBitOrder(order))
		if prefix != 0 {
			if _, err := reader.ReadBits(prefix); err != nil {
				t.Fatalf("ReadBits(%d) prefix: %v", prefix, err)
			}
		}

		value, err := reader.ReadBits(count)
		remaining := totalBits - uint64(prefix)
		if uint64(count) <= remaining {
			if err != nil {
				t.Fatalf("ReadBits(%d): %v", count, err)
			}
			want := referenceReadBits(data, uint64(prefix), count, order)
			if value != want {
				t.Fatalf("ReadBits(%d) = %#x, want %#x", count, value, want)
			}
			if got := reader.BitPosition(); got != uint64(prefix)+uint64(count) {
				t.Fatalf("BitPosition = %d, want %d", got, uint64(prefix)+uint64(count))
			}
			return
		}

		if value != 0 {
			t.Fatalf("truncated ReadBits(%d) = %#x, want 0", count, value)
		}
		wantErr := io.ErrUnexpectedEOF
		if remaining == 0 {
			wantErr = io.EOF
		}
		if !errors.Is(err, wantErr) {
			t.Fatalf("truncated ReadBits(%d) error = %v, want %v", count, err, wantErr)
		}
		if got := reader.BitPosition(); got != totalBits {
			t.Fatalf("BitPosition = %d, want %d", got, totalBits)
		}
	})
}

func FuzzReadBitsInjectedFailure(f *testing.F) {
	f.Add([]byte{}, uint8(0), uint8(0), uint8(0))
	f.Add([]byte{0x80}, uint8(0), uint8(0), uint8(8))
	f.Add([]byte{0xa5}, uint8(1), uint8(3), uint8(5))

	f.Fuzz(func(t *testing.T, data []byte, orderCode, prefix, countCode uint8) {
		data = limitFuzzData(data)
		order := fuzzBitOrder(orderCode)
		prefix %= 8
		count := countCode%64 + 1
		totalBits := uint64(len(data)) * 8
		if uint64(prefix) > totalBits {
			return
		}

		injected := errors.New("injected read failure")
		reader := NewReader(&errorAfterReader{data: append([]byte(nil), data...), err: injected}, WithBitOrder(order))
		if prefix != 0 {
			if _, err := reader.ReadBits(prefix); err != nil {
				t.Fatalf("ReadBits(%d) prefix: %v", prefix, err)
			}
		}

		value, err := reader.ReadBits(count)
		remaining := totalBits - uint64(prefix)
		if uint64(count) <= remaining {
			if err != nil {
				t.Fatalf("ReadBits(%d): %v", count, err)
			}
			want := referenceReadBits(data, uint64(prefix), count, order)
			if value != want {
				t.Fatalf("ReadBits(%d) = %#x, want %#x", count, value, want)
			}
			if got := reader.BitPosition(); got != uint64(prefix)+uint64(count) {
				t.Fatalf("BitPosition = %d, want %d", got, uint64(prefix)+uint64(count))
			}
			return
		}

		if value != 0 {
			t.Fatalf("failed ReadBits(%d) = %#x, want 0", count, value)
		}
		if !errors.Is(err, injected) {
			t.Fatalf("failed ReadBits(%d) error = %v, want injected error", count, err)
		}
		if got := reader.BitPosition(); got != totalBits {
			t.Fatalf("BitPosition = %d, want %d", got, totalBits)
		}
	})
}

func FuzzBoundedForkAndPeek(f *testing.F) {
	f.Add([]byte{}, uint8(0), uint8(0), uint8(0), uint8(0))
	f.Add([]byte{0xa5}, uint8(0), uint8(3), uint8(8), uint8(1))
	f.Add([]byte{0xa5, 0x5a, 0x3c}, uint8(1), uint8(5), uint8(13), uint8(2))

	f.Fuzz(func(t *testing.T, data []byte, orderCode, prefixCode, countCode, childBitsCode uint8) {
		data = limitFuzzData(data)
		order := fuzzBitOrder(orderCode)
		prefix := uint64(prefixCode % 8)
		totalBits := uint64(len(data)) * 8
		if prefix > totalBits {
			return
		}

		var source io.Reader = bytes.NewReader(data)
		if orderCode&2 != 0 {
			// SectionReader exercises the read-ahead path; bytes.Reader bypasses it.
			source = io.NewSectionReader(bytes.NewReader(data), 0, int64(len(data)))
		}
		reader := NewReader(source, WithBitOrder(order))
		if err := reader.SkipBits(prefix); err != nil {
			t.Fatalf("SkipBits(%d): %v", prefix, err)
		}

		count := countCode%64 + 1
		beforePosition := reader.BitPosition()
		value, err := reader.PeekBits(count)
		remaining := totalBits - prefix
		if uint64(count) <= remaining {
			want := referenceReadBits(data, prefix, count, order)
			if err != nil || value != want {
				t.Fatalf("PeekBits(%d) = (%#x, %v), want (%#x, nil)", count, value, err, want)
			}
		} else {
			wantErr := io.ErrUnexpectedEOF
			if remaining == 0 {
				wantErr = io.EOF
			}
			if value != 0 || !errors.Is(err, wantErr) {
				t.Fatalf("PeekBits(%d) = (%#x, %v), want (0, %v)", count, value, err, wantErr)
			}
		}
		if got := reader.BitPosition(); got != beforePosition {
			t.Fatalf("PeekBits changed position to %d, want %d", got, beforePosition)
		}

		childBits := uint64(childBitsCode % 65)
		child, err := reader.ForkAndSkip(childBits)
		if childBits > remaining {
			if child != nil || !errors.Is(err, io.ErrUnexpectedEOF) {
				t.Fatalf("ForkAndSkip(%d) = (%v, %v), want (nil, io.ErrUnexpectedEOF)", childBits, child, err)
			}
			if got := reader.BitPosition(); got != beforePosition {
				t.Fatalf("failed ForkAndSkip changed position to %d, want %d", got, beforePosition)
			}
			return
		}
		if err != nil {
			t.Fatalf("ForkAndSkip(%d): %v", childBits, err)
		}
		if got := reader.BitPosition(); got != prefix+childBits {
			t.Fatalf("parent BitPosition = %d, want %d", got, prefix+childBits)
		}
		if childBits == 0 {
			if _, err := child.ReadBool(); !errors.Is(err, io.EOF) {
				t.Fatalf("zero-length child read error = %v, want io.EOF", err)
			}
			return
		}
		if value, err := child.ReadBits(uint8(min(childBits, 64))); err != nil || value != referenceReadBits(data, prefix, uint8(min(childBits, 64)), order) {
			t.Fatalf("child ReadBits = (%#x, %v), want (%#x, nil)", value, err, referenceReadBits(data, prefix, uint8(min(childBits, 64)), order))
		}
	})
}

func FuzzWriteBitsInjectedFailure(f *testing.F) {
	f.Add(uint8(0), uint8(0), uint8(0), uint8(0))
	f.Add(uint8(1), uint8(3), uint8(5), uint8(0))
	f.Add(uint8(0), uint8(7), uint8(63), uint8(8))

	f.Fuzz(func(t *testing.T, orderCode, prefix, countCode, allowedWrites uint8) {
		order := fuzzBitOrder(orderCode)
		prefix %= 8
		count := countCode%64 + 1
		allowed := int(allowedWrites % 10)
		injected := errors.New("injected write failure")
		sink := &errorAfterWriter{allowed: allowed, err: injected}
		writer := NewWriter(sink, WithBitOrder(order))
		if prefix != 0 {
			if err := writer.WriteBits(0, prefix); err != nil {
				t.Fatalf("WriteBits(%d) prefix: %v", prefix, err)
			}
		}

		err := writer.WriteBits(fuzzFieldValue(count), count)
		flushes := int((uint16(prefix) + uint16(count)) / 8)
		if allowed >= flushes {
			if err != nil {
				t.Fatalf("WriteBits(%d): %v", count, err)
			}
			if got := writer.BitPosition(); got != uint64(prefix)+uint64(count) {
				t.Fatalf("BitPosition = %d, want %d", got, uint64(prefix)+uint64(count))
			}
			return
		}

		if !errors.Is(err, injected) {
			t.Fatalf("WriteBits(%d) error = %v, want injected error", count, err)
		}
		bitsBeforeFailure := uint64(8-prefix) + uint64(allowed)*8
		if got := writer.BitPosition(); got != uint64(prefix)+bitsBeforeFailure {
			t.Fatalf("BitPosition = %d, want %d", got, uint64(prefix)+bitsBeforeFailure)
		}
		if err := writer.WriteBool(true); !errors.Is(err, injected) {
			t.Fatalf("write after failure error = %v, want injected error", err)
		}
	})
}

func limitFuzzData(data []byte) []byte {
	const maxFuzzData = 64
	if len(data) > maxFuzzData {
		return data[:maxFuzzData]
	}
	return data
}

func fuzzBitOrder(code uint8) BitOrder {
	if code&1 == 0 {
		return MSBFirst
	}
	return LSBFirst
}

func fuzzFieldValue(count uint8) uint64 {
	const value = uint64(0x9e3779b97f4a7c15)
	if count == 64 {
		return value
	}
	return value & (uint64(1)<<count - 1)
}

func referenceReadBits(data []byte, start uint64, count uint8, order BitOrder) uint64 {
	var value uint64
	for index := range count {
		position := start + uint64(index)
		byteIndex := position / 8
		offset := uint8(position % 8)
		shift := offset
		if order == MSBFirst {
			shift = 7 - offset
		}
		bit := data[byteIndex]&(1<<shift) != 0
		if order == MSBFirst {
			value <<= 1
			if bit {
				value |= 1
			}
		} else if bit {
			value |= uint64(1) << index
		}
	}
	return value
}

type errorAfterReader struct {
	data []byte
	err  error
}

func (reader *errorAfterReader) Read(data []byte) (int, error) {
	if len(data) == 0 {
		return 0, nil
	}
	if len(reader.data) == 0 {
		return 0, reader.err
	}
	data[0] = reader.data[0]
	reader.data = reader.data[1:]
	return 1, nil
}

type errorAfterWriter struct {
	allowed int
	err     error
}

func (writer *errorAfterWriter) Write(data []byte) (int, error) {
	if writer.allowed == 0 {
		return 0, writer.err
	}
	writer.allowed--
	return len(data), nil
}

const (
	benchmarkPayloadSize        = 64 * 1024
	benchmarkFieldsPerOperation = 8
)

func BenchmarkReadBits(b *testing.B) {
	data := bytes.Repeat([]byte{0xa5, 0x5a, 0x3c, 0xc3}, benchmarkPayloadSize/4)

	for _, order := range []BitOrder{MSBFirst, LSBFirst} {
		for _, width := range []uint8{1, 3, 8, 13, 32, 64} {
			for _, unaligned := range []bool{false, true} {
				for _, buffered := range []bool{false, true} {
					name := fmt.Sprintf("order=%s/width=%d/start=%s/source=%s",
						benchmarkOrderName(order), width, benchmarkAlignmentName(unaligned), benchmarkBufferName(buffered))
					b.Run(name, func(b *testing.B) {
						newReader := func() *Reader {
							source := bytes.NewReader(data)
							var input io.Reader = source
							if buffered {
								input = bufio.NewReaderSize(source, 32*1024)
							}
							reader := NewReader(input, WithBitOrder(order))
							if unaligned {
								if _, err := reader.ReadBits(3); err != nil {
									b.Fatalf("unaligned prefix: %v", err)
								}
							}
							return reader
						}

						reader := newReader()
						remaining := uint64(len(data)) * 8
						if unaligned {
							remaining -= 3
						}
						b.ReportAllocs()
						// Each reported operation processes eight fields, so width is
						// the exact number of payload bytes used for throughput.
						b.SetBytes(int64(width))
						b.ResetTimer()
						for index := 0; index < b.N; index++ {
							for range benchmarkFieldsPerOperation {
								if remaining < uint64(width) {
									reader = newReader()
									remaining = uint64(len(data)) * 8
									if unaligned {
										remaining -= 3
									}
								}
								if _, err := reader.ReadBits(width); err != nil {
									b.Fatalf("ReadBits(%d): %v", width, err)
								}
								remaining -= uint64(width)
							}
						}
					})
				}
			}
		}
	}
}

func BenchmarkReadBitsFile(b *testing.B) {
	data := bytes.Repeat([]byte{0xa5, 0x5a, 0x3c, 0xc3}, benchmarkPayloadSize/4)
	path := b.TempDir() + "/payload.bin"
	if err := os.WriteFile(path, data, 0o600); err != nil {
		b.Fatalf("WriteFile: %v", err)
	}
	file, err := os.Open(path)
	if err != nil {
		b.Fatalf("Open: %v", err)
	}
	b.Cleanup(func() { _ = file.Close() })

	for _, order := range []BitOrder{MSBFirst, LSBFirst} {
		b.Run(benchmarkOrderName(order), func(b *testing.B) {
			newReader := func() *Reader {
				if _, err := file.Seek(0, io.SeekStart); err != nil {
					b.Fatalf("Seek: %v", err)
				}
				return NewReader(file, WithBitOrder(order))
			}

			reader := newReader()
			remaining := uint64(len(data)) * 8
			b.ReportAllocs()
			b.SetBytes(1)
			b.ResetTimer()
			for index := 0; index < b.N; index++ {
				if remaining < 8 {
					reader = newReader()
					remaining = uint64(len(data)) * 8
				}
				if _, err := reader.ReadBits(8); err != nil {
					b.Fatalf("ReadBits: %v", err)
				}
				remaining -= 8
			}
		})
	}
}

func BenchmarkWriteBits(b *testing.B) {
	for _, order := range []BitOrder{MSBFirst, LSBFirst} {
		for _, width := range []uint8{1, 3, 8, 13, 32, 64} {
			for _, unaligned := range []bool{false, true} {
				for _, buffered := range []bool{false, true} {
					name := fmt.Sprintf("order=%s/width=%d/start=%s/sink=%s",
						benchmarkOrderName(order), width, benchmarkAlignmentName(unaligned), benchmarkBufferName(buffered))
					b.Run(name, func(b *testing.B) {
						var output io.Writer = io.Discard
						var buffer *bufio.Writer
						if buffered {
							buffer = bufio.NewWriterSize(io.Discard, 32*1024)
							output = buffer
						}

						writer := NewWriter(output, WithBitOrder(order))
						if unaligned {
							if err := writer.WriteBits(0x5, 3); err != nil {
								b.Fatalf("unaligned prefix: %v", err)
							}
						}

						value := benchmarkValue(width)
						b.ReportAllocs()
						// Each reported operation processes eight fields, so width is
						// the exact number of payload bytes used for throughput.
						b.SetBytes(int64(width))
						b.ResetTimer()
						for index := 0; index < b.N; index++ {
							for range benchmarkFieldsPerOperation {
								if err := writer.WriteBits(value, width); err != nil {
									b.Fatal(err)
								}
							}
						}
						b.StopTimer()
						if err := writer.Close(); err != nil {
							b.Fatal(err)
						}
						if buffer != nil {
							if err := buffer.Flush(); err != nil {
								b.Fatal(err)
							}
						}
					})
				}
			}
		}
	}
}

func benchmarkValue(width uint8) uint64 {
	const value = uint64(0x9e3779b97f4a7c15)
	if width == 64 {
		return value
	}
	return value & (uint64(1)<<width - 1)
}

func benchmarkOrderName(order BitOrder) string {
	if order == MSBFirst {
		return "MSBFirst"
	}
	return "LSBFirst"
}

func benchmarkAlignmentName(unaligned bool) string {
	if unaligned {
		return "unaligned"
	}
	return "aligned"
}

func benchmarkBufferName(buffered bool) string {
	if buffered {
		return "buffered"
	}
	return "direct"
}
