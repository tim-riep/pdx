// Package incr changes finished PDF files by incremental update
// (ISO 32000-1 7.5.6): The original bytes stay unchanged, new
// and changed objects follow with their own xref and a trailer with Prev.
// This keeps an existing signature valid and preserves PDF/A conformance
// if the change itself is conforming. Signing builds on this.
package incr

import (
	"bytes"
	"crypto/md5"
	"encoding/binary"
	"fmt"
	"sort"
	"strconv"

	"github.com/tim-riep/pdx/msg"
	"github.com/tim-riep/pdx/pdf"
	"github.com/tim-riep/pdx/pdf/reader"
)

// Update collects the changes to a file.
type Update struct {
	base []byte
	f    *reader.File
	objs map[int]pdf.Object
	next int
}

// Open reads a file for an update.
func Open(base []byte) (*Update, error) {
	f, err := reader.Open(base)
	if err != nil {
		return nil, err
	}
	if f.Size() <= 0 {
		return nil, msg.Errorf("PDX-PDF-151", "trailer without a valid Size")
	}
	if _, ok := f.Trailer["Root"].(reader.Ref); !ok {
		return nil, msg.Errorf("PDX-PDF-152", "trailer without Root")
	}
	return &Update{base: base, f: f, objs: map[int]pdf.Object{}, next: f.Size()}, nil
}

// File returns the source file that was read.
func (u *Update) File() *reader.File { return u.f }

// Root returns the reference to the catalog.
func (u *Update) Root() pdf.Ref {
	r := u.f.Trailer["Root"].(reader.Ref)
	return pdf.Ref{Num: r.Num}
}

// Add creates a new object.
func (u *Update) Add(o pdf.Object) pdf.Ref {
	r := u.Reserve()
	u.objs[r.Num] = o
	return r
}

// Reserve assigns a new object number whose content follows with Set.
func (u *Update) Reserve() pdf.Ref {
	r := pdf.Ref{Num: u.next}
	u.next++
	u.objs[r.Num] = nil
	return r
}

// Set replaces an existing object or fills a reserved one.
func (u *Update) Set(r pdf.Ref, o pdf.Object) { u.objs[r.Num] = o }

// Object returns an existing object as a writer object, for example to
// change the catalog and replace it with Set.
func (u *Update) Object(r pdf.Ref) (pdf.Object, error) {
	o, err := u.f.Get(reader.Ref{Num: r.Num})
	if err != nil {
		return nil, err
	}
	return Convert(o)
}

// Dict returns an existing dictionary as a writer object.
func (u *Update) Dict(r pdf.Ref) (*pdf.Dict, error) {
	o, err := u.Object(r)
	if err != nil {
		return nil, err
	}
	d, ok := o.(*pdf.Dict)
	if !ok {
		return nil, msg.Errorf("PDX-PDF-153", "object %d is not a dictionary", r.Num)
	}
	return d, nil
}

// Convert turns an object of the reader into a writer object. Streams
// keep their encoded bytes and filters. References with a generation above 0
// cannot be expressed and are an error.
func Convert(o reader.Object) (pdf.Object, error) {
	switch v := o.(type) {
	case nil:
		return pdf.Null{}, nil
	case bool:
		return pdf.Bool(v), nil
	case int64:
		return pdf.Int(v), nil
	case float64:
		return pdf.Real(v), nil
	case reader.Name:
		return pdf.Name(v), nil
	case reader.String:
		return pdf.String(append([]byte(nil), v...)), nil
	case reader.Ref:
		if v.Gen != 0 {
			return nil, msg.Errorf("PDX-PDF-154", "reference %d %d R with a generation above 0 is not supported", v.Num, v.Gen)
		}
		return pdf.Ref{Num: v.Num}, nil
	case reader.Array:
		out := make(pdf.Array, 0, len(v))
		for _, e := range v {
			c, err := Convert(e)
			if err != nil {
				return nil, err
			}
			out = append(out, c)
		}
		return out, nil
	case reader.Dict:
		return convertDict(v)
	case *reader.Stream:
		d, err := convertDict(v.Dict)
		if err != nil {
			return nil, err
		}
		return &pdf.Stream{Dict: d, Data: append([]byte(nil), v.Raw...)}, nil
	}
	return nil, msg.Errorf("PDX-PDF-155", "an object of type %T cannot be taken over", o)
}

func convertDict(v reader.Dict) (*pdf.Dict, error) {
	keys := make([]string, 0, len(v))
	for k := range v {
		keys = append(keys, string(k))
	}
	sort.Strings(keys)
	d := pdf.NewDict()
	for _, k := range keys {
		c, err := Convert(v[reader.Name(k)])
		if err != nil {
			return nil, err
		}
		d.Set(pdf.Name(k), c)
	}
	return d, nil
}

// Result is a written file with the offsets of the new objects.
type Result struct {
	Data    []byte
	Offsets map[int]int
}

// Bytes writes the source file with the appended update. The xref follows
// the kind of the source file (table or stream). The file ID keeps the
// first part and gets the MD5 of the appended bytes as the second. After
// %%EOF only a line break follows (ISO 19005-2 6.1.3).
func (u *Update) Bytes() (*Result, error) {
	nums := make([]int, 0, len(u.objs))
	for n, o := range u.objs {
		if o == nil {
			return nil, msg.Errorf("PDX-PDF-156", "object %d is reserved but not filled", n)
		}
		nums = append(nums, n)
	}
	if len(nums) == 0 {
		return nil, msg.Errorf("PDX-PDF-157", "the update contains no objects")
	}
	sort.Ints(nums)
	var b bytes.Buffer
	b.Write(u.base)
	if !bytes.HasSuffix(u.base, []byte("\n")) {
		b.WriteByte('\n')
	}
	start := b.Len()
	res := &Result{Offsets: map[int]int{}}
	for _, n := range nums {
		res.Offsets[n] = b.Len()
		b.WriteString(strconv.Itoa(n) + " 0 obj\n")
		b.WriteString(pdf.Serialize(u.objs[n]))
		b.WriteString("\nendobj\n")
	}
	sum := md5.Sum(b.Bytes()[start:])
	id0 := sum[:]
	if ids, ok := u.f.Trailer["ID"].(reader.Array); ok && len(ids) > 0 {
		if s, ok := u.f.Resolve(ids[0]).(reader.String); ok {
			id0 = s
		}
	}
	size := max(u.next, u.f.Size())
	trailer := pdf.D(
		"Root", u.Root(),
		"Prev", pdf.Int(u.f.StartXref()),
		"ID", pdf.Array{pdf.HexString(id0), pdf.HexString(sum[:])},
	)
	if info, ok := u.f.Trailer["Info"].(reader.Ref); ok {
		trailer.Set("Info", pdf.Ref{Num: info.Num})
	}
	xref := b.Len()
	if u.f.XRefStream() {
		// The xref stream gets the next number and is listed in itself.
		self := size
		size++
		res.Offsets[self] = xref
		all := append(append([]int(nil), nums...), self)
		var rows bytes.Buffer
		var index pdf.Array
		for i := 0; i < len(all); {
			j := i + 1
			for j < len(all) && all[j] == all[j-1]+1 {
				j++
			}
			index = append(index, pdf.Int(all[i]), pdf.Int(j-i))
			for _, n := range all[i:j] {
				rows.WriteByte(1)
				var off [4]byte
				binary.BigEndian.PutUint32(off[:], uint32(res.Offsets[n]))
				rows.Write(off[:])
				rows.Write([]byte{0, 0})
			}
			i = j
		}
		trailer.Set("Type", pdf.Name("XRef"))
		trailer.Set("Size", pdf.Int(size))
		trailer.Set("W", pdf.Array{pdf.Int(1), pdf.Int(4), pdf.Int(2)})
		trailer.Set("Index", index)
		b.WriteString(strconv.Itoa(self) + " 0 obj\n")
		b.WriteString(pdf.Serialize(&pdf.Stream{Dict: trailer, Data: rows.Bytes()}))
		b.WriteString("\nendobj\n")
	} else {
		b.WriteString("xref\n")
		for i := 0; i < len(nums); {
			j := i + 1
			for j < len(nums) && nums[j] == nums[j-1]+1 {
				j++
			}
			fmt.Fprintf(&b, "%d %d\n", nums[i], j-i)
			for _, n := range nums[i:j] {
				fmt.Fprintf(&b, "%010d 00000 n\r\n", res.Offsets[n])
			}
			i = j
		}
		trailer.Set("Size", pdf.Int(size))
		b.WriteString("trailer\n")
		b.WriteString(pdf.Serialize(trailer))
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "startxref\n%d\n%%%%EOF\n", xref)
	res.Data = b.Bytes()
	return res, nil
}
