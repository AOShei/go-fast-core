// Package cfb reads compound files, the container of the legacy Office
// formats, and writes them.
//
// It is the one compound-file reader of the go-fast libraries, moved here
// from go-fast-msbin (internal/cfb), whose copy was the most complete of
// three: go-fast-ooxml's (the first), go-fast-email's copy of it (a name
// index built once, Damaged in place of an error for a broken short-stream
// table, List), and go-fast-msbin's copy of that (the class identifier of
// a storage, Write and Export, Stream.Whole, OpenDirectory, and reading on
// past a wrong byte-order mark and a directory whose chain breaks).
//
// A compound file is a small file system: storages (directories) and
// streams (files), kept in sectors of fixed size that are chained
// together by a file allocation table. Short streams share sectors of
// their own, smaller kind.
//
// The reader trusts nothing in the file. Every chain is followed for at
// most as many steps as the file has sectors, every count is held against
// the size of the file, and what is kept in memory is a small fraction
// of that size.
package cfb

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"
)

// Errors. Each is wrapped with what was wrong.
var (
	// ErrNotCompound: the input does not begin as a compound file does.
	ErrNotCompound = errors.New("cfb: not a compound file")
	// ErrDamaged: the file's structure contradicts itself or its size.
	ErrDamaged = errors.New("cfb: damaged compound file")
	// ErrLimit: the file has more than this reader reads.
	ErrLimit = errors.New("cfb: compound file over the limit")
	// ErrNotFound: no stream or storage of that name.
	ErrNotFound = errors.New("cfb: not found")
)

var signature = []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}

// Special values in the allocation tables.
const (
	freeSector = 0xFFFFFFFF
	endOfChain = 0xFFFFFFFE
	maxRegular = 0xFFFFFFFA // the largest sector number
	noStream   = 0xFFFFFFFF // no sibling, no child
)

// Kinds of directory entry.
const (
	kindStorage = 1
	kindStream  = 2
	kindRoot    = 5
)

// MaxEntries bounds the directory entries read: 262,144, well above an
// Outlook message with 10,000 attachments and 10,000 recipients (some ten
// entries each). A file that has more is refused with ErrLimit.
const MaxEntries = 1 << 18

// entry is one directory entry.
type entry struct {
	name               string
	kind               byte
	left, right, child uint32
	start              uint32
	size               int64
	clsid              [16]byte
}

// File is an open compound file.
type File struct {
	r          io.ReaderAt
	size       int64
	shift      uint // of a sector: 9 or 12
	miniShift  uint // of a short-stream sector: 6
	sectors    uint32
	fat        []uint32
	lazy       *lazyFAT // of a file opened for its directory alone
	miniFAT    []uint32
	entries    []entry
	miniCutoff int64
	mini       *Stream // the stream that holds the short streams
	indexOnce  sync.Once
	index      map[int]map[string]int // the children of each storage, by lowercase name
	// Damaged is set, to what was wrong, when the file was read in spite
	// of damage: the short streams could not be read, and the file is
	// read without them; the directory's chain of sectors breaks, and
	// the entries before the break are read; the byte order mark is
	// wrong.
	Damaged string
}

// lazyFAT is the allocation table of a file opened for its directory
// alone: a sector of the table is read when a chain first goes through
// it.
type lazyFAT struct {
	where  []uint32 // the sectors of the table
	have   []bool   // which of them have been read
	buf    []byte
	failed error // the first sector of the table that could not be read
}

// Open reads the structure of the compound file of the given size in r:
// its allocation tables and its directory. The content of streams is read
// when it is asked for.
func Open(r io.ReaderAt, size int64) (*File, error) { return open(r, size, false) }

// OpenDirectory reads the directory of the compound file and no more of
// it than finding the directory takes: of the allocation table, the
// sectors the directory's chain goes through. The file says what streams
// and storages it has (Has, Names, List); none of them can be opened. It
// is for telling what a file is where reading it is dear, as it is from a
// compressed object, of which only what is read is expanded. A file
// damaged outside its directory opens this way where Open refuses it.
func OpenDirectory(r io.ReaderAt, size int64) (*File, error) { return open(r, size, true) }

func open(r io.ReaderAt, size int64, directory bool) (*File, error) {
	var head [512]byte
	if size < int64(len(head)) {
		return nil, fmt.Errorf("%w: %d bytes", ErrNotCompound, size)
	}
	if _, err := r.ReadAt(head[:], 0); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrDamaged, err)
	}
	if string(head[:8]) != string(signature) {
		return nil, ErrNotCompound
	}
	le := binary.LittleEndian
	f := &File{r: r, size: size}
	major := le.Uint16(head[26:])
	f.shift, f.miniShift = uint(le.Uint16(head[30:])), uint(le.Uint16(head[32:]))
	switch {
	case !(major == 3 && f.shift == 9 || major == 4 && f.shift == 12):
		return nil, fmt.Errorf("%w: version %d with sectors of 2^%d bytes", ErrDamaged, major, f.shift)
	case f.miniShift != 6:
		return nil, fmt.Errorf("%w: short sectors of 2^%d bytes", ErrDamaged, f.miniShift)
	}
	// The byte order mark has one value a file can have; every other field
	// is read the same whatever it says, so a wrong one is noted and the
	// file read.
	if mark := le.Uint16(head[28:]); mark != 0xFFFE {
		f.note(fmt.Sprintf("byte order mark %#x", mark))
	}
	sectorSize := int64(1) << f.shift
	// The first sector follows the header, which fills a sector's space.
	// A last sector that is cut short still counts: some programs do not
	// pad the file.
	whole := (size - sectorSize + sectorSize - 1) >> f.shift
	if whole <= 0 {
		return nil, fmt.Errorf("%w: no sectors", ErrDamaged)
	}
	f.sectors = uint32(min(whole, maxRegular))
	fatSectors := le.Uint32(head[44:])
	firstDir := le.Uint32(head[48:])
	f.miniCutoff = int64(le.Uint32(head[56:]))
	firstMiniFAT, miniFATSectors := le.Uint32(head[60:]), le.Uint32(head[64:])
	firstDIFAT, difatSectors := le.Uint32(head[68:]), le.Uint32(head[72:])
	perSector := uint32(sectorSize / 4)

	// The table has one entry for each sector. Programs set aside more
	// sectors for it than a file needs; only as many are read as have
	// entries for sectors the file has, so that what is kept is a small
	// part of the file's size whatever the header claims.
	if fatSectors == 0 || fatSectors > f.sectors {
		return nil, fmt.Errorf("%w: %d sectors of allocation table in a file of %d sectors", ErrDamaged, fatSectors, f.sectors)
	}
	fatSectors = min(fatSectors, (f.sectors+perSector-1)/perSector)
	// Where the table's own sectors are: the first 109 in the header, the
	// rest in a chain of sectors of their own.
	where := make([]uint32, 0, fatSectors)
	for i := 0; i < 109 && uint32(len(where)) < fatSectors; i++ {
		where = append(where, le.Uint32(head[76+4*i:]))
	}
	buf := make([]byte, sectorSize)
	next := firstDIFAT
	for step := uint32(0); uint32(len(where)) < fatSectors; step++ {
		if next > maxRegular || step >= difatSectors || step > f.sectors {
			return nil, fmt.Errorf("%w: the list of allocation-table sectors ends early", ErrDamaged)
		}
		if err := f.sector(next, buf); err != nil {
			return nil, err
		}
		for i := uint32(0); i < perSector-1 && uint32(len(where)) < fatSectors; i++ {
			where = append(where, le.Uint32(buf[4*i:]))
		}
		next = le.Uint32(buf[sectorSize-4:])
	}
	if directory {
		f.fat = make([]uint32, int(fatSectors)*int(perSector))
		f.lazy = &lazyFAT{where: where, have: make([]bool, len(where)), buf: make([]byte, sectorSize)}
	} else {
		f.fat = make([]uint32, 0, int(fatSectors)*int(perSector))
		for _, n := range where {
			if err := f.sector(n, buf); err != nil {
				return nil, err
			}
			for i := uint32(0); i < perSector; i++ {
				f.fat = append(f.fat, le.Uint32(buf[4*i:]))
			}
		}
	}

	// The directory.
	// A chain that leads off the file or back into itself is read as far
	// as it is sound: the entries in the sectors before the break are the
	// file's, and those after it are lost.
	dir, err := f.chain(firstDir, -1)
	if err != nil && f.lazy != nil && f.lazy.failed != nil {
		return nil, f.lazy.failed // a sector of the table cannot be read, which Open refuses too
	}
	if err != nil {
		dir = f.sound(firstDir)
		if len(dir) == 0 {
			return nil, fmt.Errorf("%w (directory)", err)
		}
		f.note(fmt.Sprintf("%v (directory, read as far as its first %d sectors)", err, len(dir)))
	}
	for _, n := range dir {
		if err := f.sector(n, buf); err != nil {
			return nil, err
		}
		for at := int64(0); at+128 <= sectorSize; at += 128 {
			if len(f.entries) >= MaxEntries {
				return nil, fmt.Errorf("%w: more than %d directory entries", ErrLimit, MaxEntries)
			}
			raw := buf[at : at+128]
			e := entry{kind: raw[66], left: le.Uint32(raw[68:]), right: le.Uint32(raw[72:]), child: le.Uint32(raw[76:]),
				start: le.Uint32(raw[116:]), size: int64(le.Uint64(raw[120:]))}
			if major == 3 {
				e.size &= 0xFFFFFFFF // the upper half is not kept by this version
			}
			copy(e.clsid[:], raw[80:96])
			// The name is in UTF-16, with its length in bytes, the
			// terminator included.
			if n := int(le.Uint16(raw[64:])); n >= 2 && n <= 64 && n%2 == 0 {
				units := make([]uint16, n/2-1)
				for i := range units {
					units[i] = le.Uint16(raw[2*i:])
				}
				e.name = string(utf16.Decode(units))
			}
			f.entries = append(f.entries, e)
		}
	}
	if len(f.entries) == 0 || f.entries[0].kind != kindRoot {
		return nil, fmt.Errorf("%w: no root entry", ErrDamaged)
	}

	// Short streams: their sectors are cut from one stream, which the
	// root entry names, and chained by a table of their own.
	root := &f.entries[0]
	if directory {
		return f, nil
	}
	// A damaged container or table loses the short streams only: the file
	// is read without them, and Damaged says so (partial results beat
	// errors).
	if root.size > 0 && root.start <= maxRegular {
		f.mini, err = f.stream(root.start, root.size, false)
		if err != nil {
			f.mini = nil
			f.note(fmt.Sprintf("%v (short-stream container)", err))
			return f, nil
		}
		table, err := f.chain(firstMiniFAT, int64(miniFATSectors)*sectorSize)
		if err != nil {
			f.mini = nil
			f.note(fmt.Sprintf("%v (short-stream table)", err))
			return f, nil
		}
		f.miniFAT = make([]uint32, 0, len(table)*int(perSector))
		for _, n := range table {
			if err := f.sector(n, buf); err != nil {
				return nil, err
			}
			for i := uint32(0); i < perSector; i++ {
				f.miniFAT = append(f.miniFAT, le.Uint32(buf[4*i:]))
			}
		}
	}
	return f, nil
}

// note adds to what Damaged says.
func (f *File) note(what string) {
	if f.Damaged != "" {
		f.Damaged += "; "
	}
	f.Damaged += what
}

// sound returns the sectors of the chain that starts at first up to
// where it leads off the file or to a sector it has been through.
func (f *File) sound(first uint32) []uint32 {
	var out []uint32
	seen := map[uint32]bool{}
	for n := first; n != endOfChain; n = f.fat[n] {
		if n >= f.sectors || int64(n) >= int64(len(f.fat)) || seen[n] || !f.link(n) {
			break
		}
		seen[n] = true
		out = append(out, n)
	}
	return out
}

// link sees to it that the table's entry for sector n, which the table
// has, is read. It is false where the file was opened for its directory
// alone and the entry's sector of the table cannot be read.
func (f *File) link(n uint32) bool {
	l := f.lazy
	if l == nil {
		return true
	}
	per := uint32(len(l.buf) / 4)
	k := n / per
	if !l.have[k] {
		if l.failed != nil {
			return false
		}
		if err := f.sector(l.where[k], l.buf); err != nil {
			l.failed = err
			return false
		}
		for i := uint32(0); i < per; i++ {
			f.fat[k*per+i] = binary.LittleEndian.Uint32(l.buf[4*i:])
		}
		l.have[k] = true
	}
	return true
}

// sector reads the sector with the given number into buf.
func (f *File) sector(n uint32, buf []byte) error {
	if n >= f.sectors {
		return fmt.Errorf("%w: sector %d of %d", ErrDamaged, n, f.sectors)
	}
	got, err := f.r.ReadAt(buf, (int64(n)+1)<<f.shift)
	if err != nil && !(err == io.EOF && got > 0) {
		return fmt.Errorf("%w: sector %d: %v", ErrDamaged, n, err)
	}
	clear(buf[got:]) // what a short last sector lacks
	return nil
}

// chain returns the sectors of the chain that starts at first. size is
// the number of bytes the chain is to hold, or negative to follow it to
// its end; a chain that ends before it holds that many is returned as
// far as it goes. A chain cannot be longer than the file, so one that
// goes on has looped.
func (f *File) chain(first uint32, size int64) ([]uint32, error) {
	var out []uint32
	want := int64(-1)
	if size >= 0 {
		want = (size + int64(1)<<f.shift - 1) >> f.shift
		if want > int64(f.sectors) {
			return nil, fmt.Errorf("%w: a stream of %d bytes in a file of %d sectors", ErrDamaged, size, f.sectors)
		}
		out = make([]uint32, 0, want)
	}
	for n := first; n != endOfChain && (want < 0 || int64(len(out)) < want); {
		if n >= f.sectors || int64(n) >= int64(len(f.fat)) {
			return nil, fmt.Errorf("%w: a chain leads to sector %d", ErrDamaged, n)
		}
		if uint32(len(out)) >= f.sectors {
			return nil, fmt.Errorf("%w: a chain of sectors loops", ErrDamaged)
		}
		if !f.link(n) {
			return nil, f.lazy.failed
		}
		out = append(out, n)
		n = f.fat[n]
	}
	return out, nil
}

// Stream is the content of one stream. It is safe for concurrent use.
type Stream struct {
	f       *File
	size    int64
	shift   uint
	sectors []uint32
	short   bool // its sectors are short ones, cut from the container stream
}

// stream builds the stream that starts at the given sector.
func (f *File) stream(start uint32, size int64, short bool) (*Stream, error) {
	s := &Stream{f: f, size: size, shift: f.shift, short: short}
	if !short {
		var err error
		s.sectors, err = f.chain(start, size)
		// Some programs state a stream longer than the sectors they give
		// it. The stream is then what its sectors hold.
		s.size = min(s.size, int64(len(s.sectors))<<s.shift)
		return s, err
	}
	s.shift = f.miniShift
	if f.mini == nil {
		return nil, fmt.Errorf("%w: a short stream, and no container for short streams", ErrDamaged)
	}
	want := (size + int64(1)<<s.shift - 1) >> s.shift
	if want<<s.shift > f.mini.size+int64(1)<<s.shift {
		return nil, fmt.Errorf("%w: a short stream of %d bytes in a container of %d", ErrDamaged, size, f.mini.size)
	}
	s.sectors = make([]uint32, 0, want)
	for n := start; int64(len(s.sectors)) < want && n != endOfChain; n = f.miniFAT[n] {
		if int64(n) >= int64(len(f.miniFAT)) || int64(n+1)<<s.shift > f.mini.size {
			return nil, fmt.Errorf("%w: a short chain leads to sector %d", ErrDamaged, n)
		}
		s.sectors = append(s.sectors, n)
	}
	s.size = min(s.size, int64(len(s.sectors))<<s.shift)
	return s, nil
}

// Size returns the length of the stream in bytes.
func (s *Stream) Size() int64 { return s.size }

// Whole reports whether every byte of the stream can be read: each of
// its sectors lies within the file. It reads nothing. A short stream,
// which is cut from another, is not looked into and reports false.
func (s *Stream) Whole() bool {
	if s.short {
		return false
	}
	for i, sector := range s.sectors {
		start := (int64(sector) + 1) << s.shift
		need := min(int64(1)<<s.shift, s.size-int64(i)<<s.shift)
		if need > 0 && start+need > s.f.size {
			return false
		}
	}
	return true
}

// ReadAt reads from the stream at the given offset, as io.ReaderAt.
func (s *Stream) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 {
		return 0, fmt.Errorf("cfb: negative offset")
	}
	n := 0
	for n < len(p) && off < s.size {
		index, within := off>>s.shift, off&(int64(1)<<s.shift-1)
		chunk := min(int64(len(p)-n), int64(1)<<s.shift-within, s.size-off)
		var got int
		var err error
		if s.short {
			got, err = s.f.mini.ReadAt(p[n:n+int(chunk)], int64(s.sectors[index])<<s.shift+within)
		} else {
			got, err = s.f.r.ReadAt(p[n:n+int(chunk)], (int64(s.sectors[index])+1)<<s.shift+within)
		}
		if int64(got) < chunk {
			if err == nil || err == io.EOF {
				err = errors.New("a sector lies beyond the end of the file")
			}
			return n + got, fmt.Errorf("%w: %v", ErrDamaged, err)
		}
		n += int(chunk)
		off += chunk
	}
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}

// find returns the entry with the given name among the children of the
// entry with the given index. Names are compared without regard to case,
// as the format has it. The children are a tree; a tree that loops is
// walked for no more steps than there are entries.
//
// The children of every storage are indexed by name once, on the first
// lookup, so that a file with many storages is not walked whole for each
// lookup (10,000 recipients took seconds). Each entry is indexed under
// the first storage it is reached from, in the order a walk from the root
// reaches it; a well-formed file has one storage for each entry.
func (f *File) find(parent int, name string) (int, bool) {
	f.indexOnce.Do(f.buildIndex)
	// The name lowered on the stack, and looked up without making a
	// string of it (the compiler does not, for a map index).
	var buf [128]byte
	i, ok := f.index[parent][string(appendLower(buf[:0], name))]
	return i, ok
}

// appendLower appends s lowered as strings.ToLower lowers it (a byte that
// is not UTF-8 becomes U+FFFD there too), without the copy ToLower makes
// of each name with a capital in it.
func appendLower(dst []byte, s string) []byte {
	for i := 0; i < len(s); {
		c := s[i]
		if c < utf8.RuneSelf {
			if 'A' <= c && c <= 'Z' {
				c += 'a' - 'A'
			}
			dst = append(dst, c)
			i++
			continue
		}
		r, n := utf8.DecodeRuneInString(s[i:])
		dst = utf8.AppendRune(dst, unicode.ToLower(r))
		i += n
	}
	return dst
}

// buildIndex indexes the children of every storage reached from the
// root, visiting each entry at most once, without recursion.
func (f *File) buildIndex() {
	f.index = map[int]map[string]int{}
	// Every name lowered into one string, the keys slices of it: one
	// allocation for the file, not one for each name with a capital.
	size := 0
	for i := range f.entries {
		size += len(f.entries[i].name)
	}
	lowered := make([]byte, 0, size+size/8) // lowering may lengthen a name a little
	at := make([]int32, len(f.entries)+1)
	for i := range f.entries {
		at[i] = int32(len(lowered))
		if e := &f.entries[i]; e.kind == kindStorage || e.kind == kindStream {
			lowered = appendLower(lowered, e.name)
		}
	}
	at[len(f.entries)] = int32(len(lowered))
	all := unsafe.String(unsafe.SliceData(lowered), len(lowered)) // never written again
	seen := make([]bool, len(f.entries))
	seen[0] = true
	storages := []int{0}
	for len(storages) > 0 {
		parent := storages[len(storages)-1]
		storages = storages[:len(storages)-1]
		names := map[string]int{}
		f.index[parent] = names
		// Pre-order over the tree of the storage's children: an entry,
		// then its left, then its right.
		stack := []uint32{f.entries[parent].child}
		for len(stack) > 0 {
			i := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if i == noStream || int64(i) >= int64(len(f.entries)) || seen[i] {
				continue
			}
			seen[i] = true
			e := &f.entries[i]
			if e.kind == kindStorage || e.kind == kindStream {
				key := all[at[i]:at[i+1]]
				if _, dup := names[key]; !dup {
					names[key] = int(i)
				}
				if e.kind == kindStorage {
					storages = append(storages, int(i))
				}
			}
			stack = append(stack, e.right, e.left)
		}
	}
}

// Has reports whether the file has a stream or storage at the given path
// from the root.
func (f *File) Has(path ...string) bool {
	_, ok := f.lookup(path)
	return ok
}

func (f *File) lookup(path []string) (int, bool) {
	at := 0
	for _, name := range path {
		next, ok := f.find(at, name)
		if !ok {
			return 0, false
		}
		at = next
	}
	return at, len(path) > 0
}

// Open returns the stream at the given path from the root: the names of
// the storages it is in, and its own.
func (f *File) Open(path ...string) (*Stream, error) {
	i, ok := f.lookup(path)
	if !ok || f.entries[i].kind != kindStream {
		return nil, fmt.Errorf("%w: %s", ErrNotFound, strings.Join(path, "/"))
	}
	if f.lazy != nil {
		return nil, fmt.Errorf("%w: %s: the file was opened for its directory alone", ErrNotFound, strings.Join(path, "/"))
	}
	e := &f.entries[i]
	if e.size < 0 || e.size > f.size {
		return nil, fmt.Errorf("%w: a stream of %d bytes in a file of %d", ErrDamaged, e.size, f.size)
	}
	if e.size == 0 {
		return &Stream{f: f, shift: f.shift}, nil
	}
	return f.stream(e.start, e.size, e.size < f.miniCutoff)
}

// Names returns the names of the streams and storages directly in the
// root, in no particular order.
func (f *File) Names() []string {
	return f.List()
}

// List returns the names of the streams and storages directly in the
// storage at the given path (the root if the path is empty), in no
// particular order. A path that names no storage has none.
func (f *File) List(path ...string) []string {
	at := 0
	if len(path) > 0 {
		i, ok := f.lookup(path)
		if !ok || f.entries[i].kind != kindStorage {
			return nil
		}
		at = i
	}
	var out []string
	steps := 0
	var walk func(i uint32)
	walk = func(i uint32) {
		if i == noStream || int64(i) >= int64(len(f.entries)) {
			return
		}
		if steps++; steps > len(f.entries) {
			return
		}
		e := &f.entries[i]
		if e.kind == kindStorage || e.kind == kindStream {
			out = append(out, e.name)
		}
		walk(e.left)
		walk(e.right)
	}
	walk(f.entries[at].child)
	return out
}
