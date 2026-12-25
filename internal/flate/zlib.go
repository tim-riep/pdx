// Package flate is a fixed copy of the compressor of compress/flate from Go
// 1.26.10 (BSD-3-Clause, see LICENSE). The output of the standard library may
// change between Go versions, this copy keeps the bytes of the PDF files
// independent of the Go version pdx is built with. It only compresses,
// reading uses the standard library.
package flate

import (
	"bytes"
	"encoding/binary"
	"hash/adler32"
)

// Zlib compresses data in zlib format (RFC 1950) with the best compression.
func Zlib(raw []byte) []byte {
	var b bytes.Buffer
	b.Write([]byte{0x78, 0xda})
	w, _ := NewWriter(&b, BestCompression)
	w.Write(raw)
	w.Close()
	return binary.BigEndian.AppendUint32(b.Bytes(), adler32.Checksum(raw))
}
