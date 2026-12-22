package bitstream

func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

// MustReadBool reads one bit and panics if it cannot be read.
func (reader *Reader) MustReadBool() bool {
	return must(reader.ReadBool())
}

// MustReadBits reads bitCount bits and panics if they cannot be read.
func (reader *Reader) MustReadBits(bitCount uint8) uint64 {
	return must(reader.ReadBits(bitCount))
}

// MustPeekBits reads bitCount bits without changing Reader and panics if the
// bits cannot be read.
func (reader *Reader) MustPeekBits(bitCount uint8) uint64 {
	return must(reader.PeekBits(bitCount))
}

// MustReadByte reads one byte and panics if it cannot be read.
func (reader *Reader) MustReadByte() byte {
	return must(reader.ReadByte())
}

// MustReadBitsToSlice reads bitCount bits into a packed byte slice and panics
// if they cannot be read.
func (reader *Reader) MustReadBitsToSlice(bitCount uint64) []byte {
	return must(reader.ReadBitsToSlice(bitCount))
}

// MustReadBytesToSlice reads byteCount logical bytes into a newly allocated slice
// and panics if they cannot be read.
func (reader *Reader) MustReadBytesToSlice(byteCount uint64) []byte {
	return must(reader.ReadBytesToSlice(byteCount))
}

// MustReadStringToNull reads logical bytes through a null byte and panics if it
// cannot be read. The returned string excludes the null byte.
func (reader *Reader) MustReadStringToNull() string {
	return must(reader.ReadStringToNull())
}

// MustReadStringToLength reads length logical bytes and panics if they cannot
// be read.
func (reader *Reader) MustReadStringToLength(length uint64) string {
	return must(reader.ReadStringToLength(length))
}

// MustReadUint8 reads one unsigned byte and panics if it cannot be read.
func (reader *Reader) MustReadUint8() uint8 {
	return must(reader.ReadUint8())
}

// MustReadInt8 reads one signed byte and panics if it cannot be read.
func (reader *Reader) MustReadInt8() int8 {
	return must(reader.ReadInt8())
}

// MustReadUint16 reads an unsigned 16-bit scalar in Reader's default byte order
// and panics if it cannot be read.
func (reader *Reader) MustReadUint16() uint16 {
	return must(reader.ReadUint16())
}

// MustReadUint16WithOrder reads an unsigned 16-bit scalar using order rather
// than Reader's default byte order and panics if it cannot be read.
func (reader *Reader) MustReadUint16WithOrder(order ByteOrder) uint16 {
	return must(reader.ReadUint16WithOrder(order))
}

// MustReadInt16 reads a signed 16-bit scalar in Reader's default byte order and
// panics if it cannot be read.
func (reader *Reader) MustReadInt16() int16 {
	return must(reader.ReadInt16())
}

// MustReadInt16WithOrder reads a signed 16-bit scalar using order rather than
// Reader's default byte order and panics if it cannot be read.
func (reader *Reader) MustReadInt16WithOrder(order ByteOrder) int16 {
	return must(reader.ReadInt16WithOrder(order))
}

// MustReadUint32 reads an unsigned 32-bit scalar in Reader's default byte order
// and panics if it cannot be read.
func (reader *Reader) MustReadUint32() uint32 {
	return must(reader.ReadUint32())
}

// MustReadUint32WithOrder reads an unsigned 32-bit scalar using order rather
// than Reader's default byte order and panics if it cannot be read.
func (reader *Reader) MustReadUint32WithOrder(order ByteOrder) uint32 {
	return must(reader.ReadUint32WithOrder(order))
}

// MustReadInt32 reads a signed 32-bit scalar in Reader's default byte order and
// panics if it cannot be read.
func (reader *Reader) MustReadInt32() int32 {
	return must(reader.ReadInt32())
}

// MustReadInt32WithOrder reads a signed 32-bit scalar using order rather than
// Reader's default byte order and panics if it cannot be read.
func (reader *Reader) MustReadInt32WithOrder(order ByteOrder) int32 {
	return must(reader.ReadInt32WithOrder(order))
}

// MustReadUint64 reads an unsigned 64-bit scalar in Reader's default byte order
// and panics if it cannot be read.
func (reader *Reader) MustReadUint64() uint64 {
	return must(reader.ReadUint64())
}

// MustReadUint64WithOrder reads an unsigned 64-bit scalar using order rather
// than Reader's default byte order and panics if it cannot be read.
func (reader *Reader) MustReadUint64WithOrder(order ByteOrder) uint64 {
	return must(reader.ReadUint64WithOrder(order))
}

// MustReadInt64 reads a signed 64-bit scalar in Reader's default byte order and
// panics if it cannot be read.
func (reader *Reader) MustReadInt64() int64 {
	return must(reader.ReadInt64())
}

// MustReadInt64WithOrder reads a signed 64-bit scalar using order rather than
// Reader's default byte order and panics if it cannot be read.
func (reader *Reader) MustReadInt64WithOrder(order ByteOrder) int64 {
	return must(reader.ReadInt64WithOrder(order))
}

// MustReadFloat32 reads a 32-bit IEEE 754 floating-point value in Reader's
// default byte order and panics if it cannot be read.
func (reader *Reader) MustReadFloat32() float32 {
	return must(reader.ReadFloat32())
}

// MustReadFloat32WithOrder reads a 32-bit IEEE 754 floating-point value using
// order rather than Reader's default byte order and panics if it cannot be read.
func (reader *Reader) MustReadFloat32WithOrder(order ByteOrder) float32 {
	return must(reader.ReadFloat32WithOrder(order))
}

// MustReadFloat64 reads a 64-bit IEEE 754 floating-point value in Reader's
// default byte order and panics if it cannot be read.
func (reader *Reader) MustReadFloat64() float64 {
	return must(reader.ReadFloat64())
}

// MustReadFloat64WithOrder reads a 64-bit IEEE 754 floating-point value using
// order rather than Reader's default byte order and panics if it cannot be read.
func (reader *Reader) MustReadFloat64WithOrder(order ByteOrder) float64 {
	return must(reader.ReadFloat64WithOrder(order))
}
