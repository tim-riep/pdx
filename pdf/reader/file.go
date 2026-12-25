package reader

import (
	"bytes"
	"compress/zlib"
	"errors"
	"io"
	"regexp"
	"strconv"

	"github.com/tim-riep/pdx/msg"
)

// File is an opened PDF file.
type File struct {
	data    []byte
	Trailer Dict
	// offs are the positions of the objects, inStm the objects in
	// object streams (stream number and index).
	offs  map[int]int
	inStm map[int][2]int
	cache map[int]Object
	// busy are the objects currently being read, to detect cyclic
	// references (for example a Length that points to itself).
	busy map[int]bool
	// startxref is the offset of the newest xref section, newestStm
	// reports that it is an xref stream.
	startxref int
	newestStm bool
	// seen are the xref sections already read.
	seen map[int]bool
}

// MaxDecoded limits the decoded size of a stream so that
// compression bombs exhaust neither memory nor time.
var MaxDecoded int64 = 256 << 20

var reStartXref = regexp.MustCompile(`startxref\s+(\d+)`)

// Open reads the xref data of a PDF file.
func Open(data []byte) (*File, error) {
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		return nil, msg.Errorf("PDX-PDF-301", "not a PDF file")
	}
	f := &File{data: data, offs: map[int]int{}, inStm: map[int][2]int{}, cache: map[int]Object{}, busy: map[int]bool{}, seen: map[int]bool{}}
	ms := reStartXref.FindAllSubmatch(data, -1)
	if ms == nil {
		return nil, msg.Errorf("PDX-PDF-302", "startxref is missing")
	}
	off, _ := strconv.Atoi(string(ms[len(ms)-1][1]))
	f.startxref = off
	f.newestStm = !bytes.HasPrefix(bytes.TrimLeft(data[min(off, len(data)):], " \r\n\t"), []byte("xref"))
	for off > 0 && !f.seen[off] {
		tr, err := f.xref(off)
		if err != nil {
			return nil, err
		}
		if f.Trailer == nil {
			f.Trailer = tr
		}
		next, ok := tr["Prev"].(int64)
		if !ok {
			break
		}
		off = int(next)
	}
	if _, ok := f.Trailer["Encrypt"]; ok {
		return nil, msg.Errorf("PDX-PDF-303", "encrypted PDF files are not supported")
	}
	return f, nil
}

// xref reads an xref section. Older entries do not overwrite newer
// ones.
func (f *File) xref(off int) (Dict, error) {
	if off < 0 || off >= len(f.data) {
		return nil, msg.Errorf("PDX-PDF-304", "xref beyond the end of the file")
	}
	f.seen[off] = true
	l := &lexer{b: f.data, pos: off}
	t, err := l.token()
	if err != nil {
		return nil, err
	}
	if t == Operator("xref") {
		return f.xrefTable(l)
	}
	// Xref stream: "n g obj << … >> stream".
	l.pos = off
	o, err := f.indirect(l)
	if err != nil {
		return nil, msg.Errorf("PDX-PDF-305", "xref stream: %w", err)
	}
	s, ok := o.(*Stream)
	if !ok || s.Dict["Type"] != Name("XRef") {
		return nil, msg.Errorf("PDX-PDF-306", "there is neither xref nor an xref stream at position %d", off)
	}
	return s.Dict, f.xrefStream(s)
}

func (f *File) xrefTable(l *lexer) (Dict, error) {
	for {
		t, err := l.token()
		if err != nil {
			return nil, err
		}
		if t == Operator("trailer") {
			o, err := l.object(true)
			if err != nil {
				return nil, err
			}
			d, ok := o.(Dict)
			if !ok {
				return nil, msg.Errorf("PDX-PDF-307", "the trailer is not a dictionary")
			}
			// Hybrid files additionally refer to an xref stream.
			if xs, ok := d["XRefStm"].(int64); ok && !f.seen[int(xs)] {
				if _, err := f.xref(int(xs)); err != nil {
					return nil, err
				}
			}
			return d, nil
		}
		start, ok1 := t.(int64)
		cnt, err := l.token()
		n, ok2 := cnt.(int64)
		if err != nil || !ok1 || !ok2 {
			return nil, msg.Errorf("PDX-PDF-308", "xref table damaged")
		}
		for i := 0; i < int(n); i++ {
			o, err1 := l.token()
			_, err2 := l.token()
			k, err3 := l.token()
			if err1 != nil || err2 != nil || err3 != nil {
				return nil, msg.Errorf("PDX-PDF-309", "xref table too short")
			}
			num := int(start) + i
			if k == Operator("n") {
				off, ok := o.(int64)
				if !ok || off < 0 {
					return nil, msg.Errorf("PDX-PDF-308", "xref table damaged")
				}
				if _, dup := f.offs[num]; !dup {
					if _, dup2 := f.inStm[num]; !dup2 {
						f.offs[num] = int(off)
					}
				}
			}
		}
	}
}

func (f *File) xrefStream(s *Stream) error {
	data, err := f.Decode(s)
	if err != nil {
		return err
	}
	w, _ := s.Dict["W"].(Array)
	if len(w) != 3 {
		return msg.Errorf("PDX-PDF-310", "xref stream without a valid /W")
	}
	// Each width 0 to 8 bytes, a row at least one byte, otherwise
	// the loop would run over Size without consuming data.
	var ws [3]int
	for i := range ws {
		v, _ := w[i].(int64)
		if v < 0 || v > 8 {
			return msg.Errorf("PDX-PDF-311", "xref stream with an invalid /W")
		}
		ws[i] = int(v)
	}
	if ws[0]+ws[1]+ws[2] == 0 {
		return msg.Errorf("PDX-PDF-311", "xref stream with an invalid /W")
	}
	size, _ := s.Dict["Size"].(int64)
	index := Array{int64(0), size}
	if idx, ok := s.Dict["Index"].(Array); ok {
		index = idx
	}
	row := ws[0] + ws[1] + ws[2]
	p := 0
	field := func(n int) int {
		v := 0
		for i := 0; i < n; i++ {
			v = v<<8 | int(data[p])
			p++
		}
		return v
	}
	for i := 0; i+1 < len(index); i += 2 {
		start, _ := index[i].(int64)
		n, _ := index[i+1].(int64)
		for j := 0; j < int(n); j++ {
			if p+row > len(data) {
				return msg.Errorf("PDX-PDF-312", "xref stream too short")
			}
			typ := 1
			if ws[0] > 0 {
				typ = field(ws[0])
			}
			a, b := field(ws[1]), field(ws[2])
			if a < 0 || b < 0 {
				return msg.Errorf("PDX-PDF-311", "xref stream with an invalid /W")
			}
			num := int(start) + j
			_, d1 := f.offs[num]
			_, d2 := f.inStm[num]
			if d1 || d2 {
				continue
			}
			switch typ {
			case 1:
				f.offs[num] = a
			case 2:
				f.inStm[num] = [2]int{a, b}
			}
		}
	}
	return nil
}

// indirect reads "n g obj … endobj" from the current position.
func (f *File) indirect(l *lexer) (Object, error) {
	for i := 0; i < 3; i++ {
		if _, err := l.token(); err != nil {
			return nil, err
		}
	}
	o, err := l.object(true)
	if err != nil {
		return nil, err
	}
	d, ok := o.(Dict)
	if !ok {
		return o, nil
	}
	save := l.pos
	t, err := l.token()
	if err != nil || t != Operator("stream") {
		l.pos = save
		return d, nil
	}
	// "stream" is followed by CRLF or LF.
	if l.pos < len(l.b) && l.b[l.pos] == '\r' {
		l.pos++
	}
	if l.pos < len(l.b) && l.b[l.pos] == '\n' {
		l.pos++
	}
	start := l.pos
	n := -1
	switch v := d["Length"].(type) {
	case int64:
		n = int(v)
	case Ref:
		if lo, err := f.Get(v); err == nil {
			if k, ok := lo.(int64); ok {
				n = int(k)
			}
		}
	}
	if n < 0 || n > len(l.b)-start {
		// Length unusable, search up to endstream.
		e := bytes.Index(l.b[start:], []byte("endstream"))
		if e < 0 {
			return nil, errEOF
		}
		n = e
	}
	return &Stream{Dict: d, Raw: l.b[start : start+n]}, nil
}

// Data returns the bytes of the file.
func (f *File) Data() []byte { return f.data }

// StartXref returns the offset of the newest xref section.
func (f *File) StartXref() int { return f.startxref }

// XRefStream reports that the newest xref section is an xref stream.
func (f *File) XRefStream() bool { return f.newestStm }

// Size returns the size from the trailer: highest object number plus one.
func (f *File) Size() int {
	n, _ := f.Trailer["Size"].(int64)
	return int(n)
}

// Get returns the object with the number of the reference.
func (f *File) Get(r Ref) (Object, error) {
	if o, ok := f.cache[r.Num]; ok {
		return o, nil
	}
	if f.busy[r.Num] {
		return nil, msg.Errorf("PDX-PDF-313", "object %d refers to itself in a cycle", r.Num)
	}
	f.busy[r.Num] = true
	defer delete(f.busy, r.Num)
	var o Object
	var err error
	if off, ok := f.offs[r.Num]; ok {
		o, err = f.indirect(&lexer{b: f.data, pos: off})
	} else if at, ok := f.inStm[r.Num]; ok {
		o, err = f.fromObjStm(at[0], at[1])
	} else {
		return nil, nil // missing objects count as null
	}
	if err != nil {
		return nil, msg.Errorf("PDX-PDF-314", "object %d: %w", r.Num, err)
	}
	f.cache[r.Num] = o
	return o, nil
}

func (f *File) fromObjStm(num, idx int) (Object, error) {
	o, err := f.Get(Ref{num, 0})
	if err != nil {
		return nil, err
	}
	s, ok := o.(*Stream)
	if !ok {
		return nil, msg.Errorf("PDX-PDF-315", "object stream %d is missing", num)
	}
	data, err := f.Decode(s)
	if err != nil {
		return nil, err
	}
	n, _ := s.Dict["N"].(int64)
	first, _ := s.Dict["First"].(int64)
	if idx >= int(n) {
		return nil, msg.Errorf("PDX-PDF-316", "index %d in object stream %d is missing", idx, num)
	}
	l := &lexer{b: data}
	var off int64
	for i := 0; i <= idx; i++ {
		l.token()
		t, err := l.token()
		if err != nil {
			return nil, err
		}
		off, _ = t.(int64)
	}
	l.pos = int(first + off)
	if l.pos < 0 {
		return nil, msg.Errorf("PDX-PDF-316", "index %d in object stream %d is missing", idx, num)
	}
	return l.object(true)
}

// Resolve resolves references, other objects stay unchanged.
func (f *File) Resolve(o Object) Object {
	for i := 0; i < 32; i++ {
		r, ok := o.(Ref)
		if !ok {
			return o
		}
		o, _ = f.Get(r)
	}
	return nil
}

// Dict returns a resolved dictionary or that of a stream.
func (f *File) Dict(o Object) Dict {
	switch v := f.Resolve(o).(type) {
	case Dict:
		return v
	case *Stream:
		return v.Dict
	}
	return nil
}

// Array returns a resolved array.
func (f *File) Array(o Object) Array {
	a, _ := f.Resolve(o).(Array)
	return a
}

// Int returns a resolved integer.
func (f *File) Int(o Object) (int, bool) {
	v, ok := f.Resolve(o).(int64)
	return int(v), ok
}

// Root returns the catalog.
func (f *File) Root() Dict { return f.Dict(f.Trailer["Root"]) }

// Pages returns the pages in document order with their references.
func (f *File) Pages() ([]Dict, []Ref) {
	var ds []Dict
	var rs []Ref
	seen := map[Ref]bool{}
	var walk func(o Object, depth int)
	walk = func(o Object, depth int) {
		if depth > 64 || again(seen, o) {
			return
		}
		d := f.Dict(o)
		if d == nil {
			return
		}
		if d["Type"] == Name("Pages") || d["Kids"] != nil {
			for _, k := range f.Array(d["Kids"]) {
				walk(k, depth+1)
			}
			return
		}
		ds = append(ds, d)
		r, _ := o.(Ref)
		rs = append(rs, r)
	}
	walk(f.Root()["Pages"], 0)
	return ds, rs
}

// again reports whether a node of a tree was already visited. Without the
// check, a tree that contains itself takes exponential time.
func again(seen map[Ref]bool, o Object) bool {
	r, ok := o.(Ref)
	if !ok {
		return false
	}
	was := seen[r]
	seen[r] = true
	return was
}

// Decode returns the decoded bytes of a stream. Supported are
// FlateDecode with PNG predictor and unfiltered streams.
func (f *File) Decode(s *Stream) ([]byte, error) {
	var filters Array
	switch v := f.Resolve(s.Dict["Filter"]).(type) {
	case Name:
		filters = Array{v}
	case Array:
		filters = v
	}
	parms := f.Resolve(s.Dict["DecodeParms"])
	data := s.Raw
	for i, flt := range filters {
		switch f.Resolve(flt) {
		case Name("FlateDecode"):
			zr, err := zlib.NewReader(bytes.NewReader(data))
			if err != nil {
				return nil, err
			}
			out, err := io.ReadAll(io.LimitReader(zr, MaxDecoded+1))
			if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
				return nil, err
			}
			if int64(len(out)) > MaxDecoded {
				return nil, msg.Errorf("PDX-PDF-317", "the decompressed stream is larger than %d bytes", MaxDecoded)
			}
			var p Dict
			switch v := parms.(type) {
			case Dict:
				p = v
			case Array:
				if i < len(v) {
					p = f.Dict(v[i])
				}
			}
			if out, err = unpredict(out, p); err != nil {
				return nil, err
			}
			data = out
		default:
			return nil, msg.Errorf("PDX-PDF-318", "filter %v is not supported", flt)
		}
	}
	return data, nil
}

// unpredict reverses the PNG predictor (ISO 32000-1 7.4.4.4).
func unpredict(b []byte, p Dict) ([]byte, error) {
	pred, _ := p["Predictor"].(int64)
	if pred < 10 {
		return b, nil
	}
	cols := int64(1)
	if c, ok := p["Columns"].(int64); ok {
		cols = c
	}
	if cols < 1 {
		return nil, msg.Errorf("PDX-PDF-325", "invalid number of columns %d for the predictor", cols)
	}
	if cols >= int64(len(b)) {
		return nil, nil // not even one row
	}
	row := int(cols)
	var out []byte
	prev := make([]byte, row)
	for i := 0; i+row+1 <= len(b); i += row + 1 {
		typ, cur := b[i], append([]byte(nil), b[i+1:i+1+row]...)
		for j := range cur {
			var left, up, ul byte
			if j > 0 {
				left, ul = cur[j-1], prev[j-1]
			}
			up = prev[j]
			switch typ {
			case 1:
				cur[j] += left
			case 2:
				cur[j] += up
			case 3:
				cur[j] += byte((int(left) + int(up)) / 2)
			case 4:
				cur[j] += paeth(left, up, ul)
			}
		}
		out = append(out, cur...)
		prev = cur
	}
	return out, nil
}

func paeth(a, b, c byte) byte {
	p := int(a) + int(b) - int(c)
	pa, pb, pc := abs(p-int(a)), abs(p-int(b)), abs(p-int(c))
	switch {
	case pa <= pb && pa <= pc:
		return a
	case pb <= pc:
		return b
	}
	return c
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
