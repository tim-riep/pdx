package reader

import (
	"encoding/binary"
	"strings"
	"unicode/utf16"
)

// font decodes the text of a font through its ToUnicode CMap.
type font struct {
	bytes int // bytes per code
	uni   map[uint32]string
}

func (f *File) loadFont(d Dict) *font {
	ft := &font{bytes: 1, uni: map[uint32]string{}}
	if d["Subtype"] == Name("Type0") {
		ft.bytes = 2
	}
	s, ok := f.Resolve(d["ToUnicode"]).(*Stream)
	if !ok {
		return ft
	}
	data, err := f.Decode(s)
	if err != nil {
		return ft
	}
	l := &lexer{b: data}
	var stack []Object
	for {
		t, err := l.object(false)
		if err != nil {
			break
		}
		op, isOp := t.(Operator)
		if !isOp {
			stack = append(stack, t)
			continue
		}
		switch op {
		case "endcodespacerange":
			if len(stack) >= 1 {
				if b, ok := stack[0].(String); ok && len(b) > 0 {
					ft.bytes = len(b)
				}
			}
		case "endbfchar":
			for i := 0; i+1 < len(stack); i += 2 {
				src, ok1 := stack[i].(String)
				dst, ok2 := stack[i+1].(String)
				if ok1 && ok2 {
					ft.uni[code(src)] = utf16be(dst)
				}
			}
		case "endbfrange":
			for i := 0; i+2 < len(stack); i += 3 {
				lo, ok1 := stack[i].(String)
				hi, ok2 := stack[i+1].(String)
				if !ok1 || !ok2 {
					continue
				}
				a, b := code(lo), code(hi)
				switch dst := stack[i+2].(type) {
				case String:
					base := append([]byte(nil), dst...)
					for c := a; c <= b && c-a < 65536; c++ {
						ft.uni[c] = utf16be(base)
						if len(base) > 0 {
							base[len(base)-1]++
						}
					}
				case Array:
					for k, o := range dst {
						if s, ok := o.(String); ok {
							ft.uni[a+uint32(k)] = utf16be(s)
						}
					}
				}
			}
		}
		stack = stack[:0]
	}
	return ft
}

func num(o Object) float64 {
	switch v := o.(type) {
	case int64:
		return float64(v)
	case float64:
		return v
	}
	return 0
}

func code(b []byte) uint32 {
	var v uint32
	for _, c := range b {
		v = v<<8 | uint32(c)
	}
	return v
}

func utf16be(b []byte) string {
	u := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		u = append(u, binary.BigEndian.Uint16(b[i:]))
	}
	return string(utf16.Decode(u))
}

func (ft *font) decode(s String) string {
	var b strings.Builder
	n := ft.bytes
	for i := 0; i+n <= len(s); i += n {
		c := code(s[i : i+n])
		if u, ok := ft.uni[c]; ok {
			b.WriteString(u)
		} else if n == 1 {
			b.WriteByte(byte(c))
		} else {
			b.WriteRune('�')
		}
	}
	return b.String()
}

// Marked is a marked-content sequence with MCID on a page.
type Marked struct {
	Tag  string
	MCID int
	Text string
}

// PageContent is the result of evaluating a content stream.
type PageContent struct {
	// Marked are the sequences with MCID in stream order.
	Marked []Marked
	// ArtifactText is the text in artifacts.
	ArtifactText []string
	// Unmarked counts painting operators outside any marking,
	// Nested counts artifacts in content and content in artifacts.
	Unmarked, Nested int
}

// painting are the operators that produce visible content.
var painting = map[Operator]bool{
	"Tj": true, "TJ": true, "'": true, "\"": true, "f": true, "F": true, "f*": true,
	"B": true, "B*": true, "b": true, "b*": true, "S": true, "s": true, "Do": true, "sh": true, "BI": true,
}

// Content evaluates the content of a page.
func (f *File) Content(page Dict) (*PageContent, error) {
	var data []byte
	switch v := f.Resolve(page["Contents"]).(type) {
	case *Stream:
		b, err := f.Decode(v)
		if err != nil {
			return nil, err
		}
		data = b
	case Array:
		for _, o := range v {
			if s, ok := f.Resolve(o).(*Stream); ok {
				b, err := f.Decode(s)
				if err != nil {
					return nil, err
				}
				data = append(append(data, b...), '\n')
			}
		}
	}
	res := f.Dict(page["Resources"])
	fonts := f.Dict(res["Font"])
	props := f.Dict(res["Properties"])
	loaded := map[Name]*font{}
	pc := &PageContent{}
	type frame struct {
		artifact bool
		marked   int // index in pc.Marked or -1
		// actual: the replacement text applies, the drawn text is dropped.
		actual bool
	}
	var stack []frame
	var cur *font
	l := &lexer{b: data}
	var ops []Object
	inArtifact := func() bool {
		for _, fr := range stack {
			if fr.artifact {
				return true
			}
		}
		return false
	}
	target := func() int {
		for i := len(stack) - 1; i >= 0; i-- {
			if stack[i].marked >= 0 {
				return stack[i].marked
			}
		}
		return -1
	}
	replaced := func() bool {
		for _, fr := range stack {
			if fr.actual {
				return true
			}
		}
		return false
	}
	text := func(s string) {
		switch {
		case replaced():
		case inArtifact():
			pc.ArtifactText = append(pc.ArtifactText, s)
		case target() >= 0:
			pc.Marked[target()].Text += s
		}
	}
	for {
		t, err := l.object(false)
		if err != nil {
			break
		}
		op, isOp := t.(Operator)
		if !isOp {
			ops = append(ops, t)
			continue
		}
		if painting[op] && len(stack) == 0 {
			pc.Unmarked++
		}
		switch op {
		case "BI":
			// Skip inline image up to EI.
			for {
				t, err := l.token()
				if err != nil || t == Operator("EI") {
					break
				}
			}
		case "BMC", "BDC":
			tag := ""
			if len(ops) > 0 {
				if n, ok := ops[0].(Name); ok {
					tag = string(n)
				}
			}
			fr := frame{artifact: tag == "Artifact", marked: -1}
			if len(stack) > 0 && fr.artifact != inArtifact() {
				pc.Nested++
			}
			if op == "BDC" && len(ops) > 1 {
				var d Dict
				switch v := ops[1].(type) {
				case Dict:
					d = v
				case Name:
					d = f.Dict(props[v])
				}
				if mcid, ok := f.Int(d["MCID"]); ok && !fr.artifact {
					pc.Marked = append(pc.Marked, Marked{Tag: tag, MCID: mcid})
					fr.marked = len(pc.Marked) - 1
				}
				if at, ok := f.Resolve(d["ActualText"]).(String); ok && !replaced() {
					// The replacement text belongs to its own sequence if it has an
					// MCID, otherwise to the enclosing one.
					if fr.marked >= 0 {
						pc.Marked[fr.marked].Text += textString(at)
					} else {
						text(textString(at))
					}
					fr.actual = true
				}
			}
			stack = append(stack, fr)
		case "EMC":
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		case "Tf":
			if len(ops) > 0 {
				if n, ok := ops[0].(Name); ok {
					if loaded[n] == nil {
						loaded[n] = f.loadFont(f.Dict(fonts[n]))
					}
					cur = loaded[n]
				}
			}
		case "Tj", "'", "\"":
			if cur != nil && len(ops) > 0 {
				if s, ok := ops[len(ops)-1].(String); ok {
					text(cur.decode(s))
				}
			}
		case "TJ":
			if cur != nil && len(ops) > 0 {
				if a, ok := ops[0].(Array); ok {
					var b strings.Builder
					for _, o := range a {
						switch v := o.(type) {
						case String:
							b.WriteString(cur.decode(v))
						case int64, float64:
							// A large gap counts as a word space unless
							// there already is a space.
							if num(v) < -250 && b.Len() > 0 && !strings.HasSuffix(b.String(), " ") {
								b.WriteByte(' ')
							}
						}
					}
					text(b.String())
				}
			}
		}
		ops = ops[:0]
	}
	return pc, nil
}
