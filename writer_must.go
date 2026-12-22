package bitstream

func mustSucceed(err error) {
	if err != nil {
		panic(err)
	}
}

// MustWriteBool writes one bit and panics if it cannot be written.
func (writer *Writer) MustWriteBool(value bool) {
	mustSucceed(writer.WriteBool(value))
}

// MustWriteBits writes bitCount bits and panics if they cannot be written.
func (writer *Writer) MustWriteBits(value uint64, bitCount uint8) {
	mustSucceed(writer.WriteBits(value, bitCount))
}

// MustWriteByte writes one byte and panics if it cannot be written.
func (writer *Writer) MustWriteByte(value byte) {
	mustSucceed(writer.WriteByte(value))
}

// MustWrite writes data and panics if Write returns an error. It returns the
// number of logical bytes written.
func (writer *Writer) MustWrite(data []byte) int {
	return must(writer.Write(data))
}

// MustWriteString writes the raw bytes of value and panics if they cannot be
// written. It returns the number of logical bytes written.
func (writer *Writer) MustWriteString(value string) int {
	return must(writer.WriteString(value))
}

// MustPadToByte writes value until Writer reaches a byte boundary and panics if
// the padding cannot be written. It returns the number of padding bits written.
func (writer *Writer) MustPadToByte(value bool) uint8 {
	return must(writer.PadToByte(value))
}

// MustAlign pads Writer to a byte boundary with zero bits and panics if the
// padding cannot be written. It returns the number of padding bits written.
func (writer *Writer) MustAlign() uint8 {
	return must(writer.Align())
}

// MustClose finalizes Writer and panics if it cannot be closed.
func (writer *Writer) MustClose() {
	mustSucceed(writer.Close())
}

// MustWriteUint8 writes one unsigned byte and panics if it cannot be written.
func (writer *Writer) MustWriteUint8(value uint8) {
	mustSucceed(writer.WriteUint8(value))
}

// MustWriteInt8 writes one signed byte and panics if it cannot be written.
func (writer *Writer) MustWriteInt8(value int8) {
	mustSucceed(writer.WriteInt8(value))
}

// MustWriteUint16 writes an unsigned 16-bit scalar in Writer's default byte
// order and panics if it cannot be written.
func (writer *Writer) MustWriteUint16(value uint16) {
	mustSucceed(writer.WriteUint16(value))
}

// MustWriteUint16WithOrder writes an unsigned 16-bit scalar using order rather
// than Writer's default byte order and panics if it cannot be written.
func (writer *Writer) MustWriteUint16WithOrder(order ByteOrder, value uint16) {
	mustSucceed(writer.WriteUint16WithOrder(order, value))
}

// MustWriteInt16 writes a signed 16-bit scalar in Writer's default byte order
// and panics if it cannot be written.
func (writer *Writer) MustWriteInt16(value int16) {
	mustSucceed(writer.WriteInt16(value))
}

// MustWriteInt16WithOrder writes a signed 16-bit scalar using order rather
// than Writer's default byte order and panics if it cannot be written.
func (writer *Writer) MustWriteInt16WithOrder(order ByteOrder, value int16) {
	mustSucceed(writer.WriteInt16WithOrder(order, value))
}

// MustWriteUint32 writes an unsigned 32-bit scalar in Writer's default byte
// order and panics if it cannot be written.
func (writer *Writer) MustWriteUint32(value uint32) {
	mustSucceed(writer.WriteUint32(value))
}

// MustWriteUint32WithOrder writes an unsigned 32-bit scalar using order rather
// than Writer's default byte order and panics if it cannot be written.
func (writer *Writer) MustWriteUint32WithOrder(order ByteOrder, value uint32) {
	mustSucceed(writer.WriteUint32WithOrder(order, value))
}

// MustWriteInt32 writes a signed 32-bit scalar in Writer's default byte order
// and panics if it cannot be written.
func (writer *Writer) MustWriteInt32(value int32) {
	mustSucceed(writer.WriteInt32(value))
}

// MustWriteInt32WithOrder writes a signed 32-bit scalar using order rather
// than Writer's default byte order and panics if it cannot be written.
func (writer *Writer) MustWriteInt32WithOrder(order ByteOrder, value int32) {
	mustSucceed(writer.WriteInt32WithOrder(order, value))
}

// MustWriteUint64 writes an unsigned 64-bit scalar in Writer's default byte
// order and panics if it cannot be written.
func (writer *Writer) MustWriteUint64(value uint64) {
	mustSucceed(writer.WriteUint64(value))
}

// MustWriteUint64WithOrder writes an unsigned 64-bit scalar using order rather
// than Writer's default byte order and panics if it cannot be written.
func (writer *Writer) MustWriteUint64WithOrder(order ByteOrder, value uint64) {
	mustSucceed(writer.WriteUint64WithOrder(order, value))
}

// MustWriteInt64 writes a signed 64-bit scalar in Writer's default byte order
// and panics if it cannot be written.
func (writer *Writer) MustWriteInt64(value int64) {
	mustSucceed(writer.WriteInt64(value))
}

// MustWriteInt64WithOrder writes a signed 64-bit scalar using order rather
// than Writer's default byte order and panics if it cannot be written.
func (writer *Writer) MustWriteInt64WithOrder(order ByteOrder, value int64) {
	mustSucceed(writer.WriteInt64WithOrder(order, value))
}

// MustWriteFloat32 writes a 32-bit IEEE 754 floating-point value in Writer's
// default byte order and panics if it cannot be written.
func (writer *Writer) MustWriteFloat32(value float32) {
	mustSucceed(writer.WriteFloat32(value))
}

// MustWriteFloat32WithOrder writes a 32-bit IEEE 754 floating-point value using
// order rather than Writer's default byte order and panics if it cannot be
// written.
func (writer *Writer) MustWriteFloat32WithOrder(order ByteOrder, value float32) {
	mustSucceed(writer.WriteFloat32WithOrder(order, value))
}

// MustWriteFloat64 writes a 64-bit IEEE 754 floating-point value in Writer's
// default byte order and panics if it cannot be written.
func (writer *Writer) MustWriteFloat64(value float64) {
	mustSucceed(writer.WriteFloat64(value))
}

// MustWriteFloat64WithOrder writes a 64-bit IEEE 754 floating-point value using
// order rather than Writer's default byte order and panics if it cannot be
// written.
func (writer *Writer) MustWriteFloat64WithOrder(order ByteOrder, value float64) {
	mustSucceed(writer.WriteFloat64WithOrder(order, value))
}
