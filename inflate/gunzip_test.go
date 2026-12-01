package inflate

import (
	"encoding/binary"
	"hash/crc32"
)

// gunzip is what Gzip was before it was removed (no library called it):
// a whole gzip stream decompressed at once. It stays as the tests' model
// of GzipReader, whose output and errors must be its own, and is checked
// against compress/gzip (FuzzGzip).
//
// gunzip appends the decompressed form of the gzip stream src (RFC 1952)
// to dst and returns the result. As compress/gzip does, it reads one
// member after another until src ends, each a deflate stream of its own,
// and checks each one's CRC-32 and size; bytes after a member that do not
// begin another give ErrHeader, and so does a name or comment in a
// header longer than compress/gzip reads (511 bytes). limit and the other
// errors are as for Zlib, the limit counting the output of every member.
func gunzip(dst, src []byte, limit int64) ([]byte, error) {
	base := len(dst)
	end := outputEnd(base, limit)
	pos := 0
	for {
		start, err := gzipHeader(src, pos)
		if err != nil {
			return dst, err
		}
		from := len(dst)
		var after int
		dst, after, err = deflate(dst, src, start, end)
		if err != nil {
			return dst, err
		}
		if after+8 > len(src) {
			return dst, ErrShort
		}
		if binary.LittleEndian.Uint32(src[after:]) != crc32.ChecksumIEEE(dst[from:]) ||
			binary.LittleEndian.Uint32(src[after+4:]) != uint32(len(dst)-from) {
			return dst, ErrChecksum
		}
		pos = after + 8
		if pos == len(src) {
			return dst, nil
		}
	}
}
