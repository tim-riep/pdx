// Package reader reads PDF files as far as pdx needs it for checking:
// objects via xref tables and xref streams, object streams, Flate and
// content streams. Encrypted files are rejected.
package reader

import (
	"bytes"
	"math"
	"strconv"

	"github.com/tim-riep/pdx/msg"
)

// Name is a PDF name without slash.
type Name string

// String is a PDF string as bytes.
type String []byte

// Array is a PDF array.
type Array []Object

// Dict is a PDF dictionary.
type Dict map[Name]Object

// Ref is an indirect reference.
type Ref struct{ Num, Gen int }

// Stream is a stream with dictionary and raw bytes.
type Stream struct {
	Dict Dict
	Raw  []byte
}

// Operator is an operator in a content stream.
type Operator string

// Object is one of nil, bool, int64, float64, Name, String, Array, Dict,
// Ref, *Stream or Operator.
type Object any

type lexer struct {
	b     []byte
	pos   int
	depth int // nesting of arrays and dictionaries
}

// maxDepth limits the nesting so that malicious input does not blow
// the stack.
const maxDepth = 256

func isSpace(c byte) bool {
	return c == ' ' || c == '\n' || c == '\r' || c == '\t' || c == '\f' || c == 0
}

func isDelim(c byte) bool {
	switch c {
	case '(', ')', '<', '>', '[', ']', '{', '}', '/', '%':
		return true
	}
	return false
}

func (l *lexer) skip() {
	for l.pos < len(l.b) {
		c := l.b[l.pos]
		switch {
		case isSpace(c):
			l.pos++
		case c == '%':
			for l.pos < len(l.b) && l.b[l.pos] != '\n' && l.b[l.pos] != '\r' {
				l.pos++
			}
		default:
			return
		}
	}
}

// token returns the next basic element. Brackets of arrays and
// dictionaries come as operator "[", "]", "<<", ">>".
func (l *lexer) token() (Object, error) {
	l.skip()
	if l.pos >= len(l.b) {
		return nil, errEOF
	}
	c := l.b[l.pos]
	switch {
	case c == '/':
		l.pos++
		start := l.pos
		for l.pos < len(l.b) && !isSpace(l.b[l.pos]) && !isDelim(l.b[l.pos]) {
			l.pos++
		}
		return Name(unescapeName(l.b[start:l.pos])), nil
	case c == '(':
		return l.literal()
	case c == '<':
		if l.pos+1 < len(l.b) && l.b[l.pos+1] == '<' {
			l.pos += 2
			return Operator("<<"), nil
		}
		return l.hex()
	case c == '>':
		if l.pos+1 < len(l.b) && l.b[l.pos+1] == '>' {
			l.pos += 2
			return Operator(">>"), nil
		}
		return nil, msg.Errorf("PDX-PDF-320", "unexpected > at position %d", l.pos)
	case c == '[' || c == ']' || c == '{' || c == '}':
		l.pos++
		return Operator(string(c)), nil
	}
	start := l.pos
	for l.pos < len(l.b) && !isSpace(l.b[l.pos]) && !isDelim(l.b[l.pos]) {
		l.pos++
	}
	w := l.b[start:l.pos]
	if len(w) == 0 {
		l.pos++
		return nil, msg.Errorf("PDX-PDF-321", "unexpected character %q at position %d", c, start)
	}
	switch string(w) {
	case "true":
		return true, nil
	case "false":
		return false, nil
	case "null":
		return nil, nil
	}
	if (w[0] >= '0' && w[0] <= '9') || w[0] == '-' || w[0] == '+' || w[0] == '.' {
		if bytes.IndexByte(w, '.') < 0 {
			// Integers beyond 32 bits count as real numbers (ISO 32000-1
			// annex C), so an int64 always fits into an int.
			if n, err := strconv.ParseInt(string(w), 10, 64); err == nil && n >= math.MinInt32 && n <= math.MaxInt32 {
				return n, nil
			}
		}
		if f, err := strconv.ParseFloat(string(w), 64); err == nil {
			return f, nil
		}
	}
	return Operator(w), nil
}

var errEOF = msg.Errorf("PDX-PDF-322", "unexpected end of file")

func unescapeName(b []byte) string {
	if bytes.IndexByte(b, '#') < 0 {
		return string(b)
	}
	var out []byte
	for i := 0; i < len(b); i++ {
		if b[i] == '#' && i+2 < len(b) {
			if v, err := strconv.ParseUint(string(b[i+1:i+3]), 16, 8); err == nil {
				out = append(out, byte(v))
				i += 2
				continue
			}
		}
		out = append(out, b[i])
	}
	return string(out)
}

func (l *lexer) literal() (Object, error) {
	l.pos++ // (
	var out []byte
	depth := 1
	for l.pos < len(l.b) {
		c := l.b[l.pos]
		l.pos++
		switch c {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return String(out), nil
			}
		case '\\':
			if l.pos >= len(l.b) {
				return nil, errEOF
			}
			e := l.b[l.pos]
			l.pos++
			switch e {
			case 'n':
				c = '\n'
			case 'r':
				c = '\r'
			case 't':
				c = '\t'
			case 'b':
				c = '\b'
			case 'f':
				c = '\f'
			case '\r':
				if l.pos < len(l.b) && l.b[l.pos] == '\n' {
					l.pos++
				}
				continue
			case '\n':
				continue
			default:
				if e >= '0' && e <= '7' {
					v := int(e - '0')
					for k := 0; k < 2 && l.pos < len(l.b) && l.b[l.pos] >= '0' && l.b[l.pos] <= '7'; k++ {
						v = v*8 + int(l.b[l.pos]-'0')
						l.pos++
					}
					c = byte(v)
				} else {
					c = e
				}
			}
		}
		out = append(out, c)
	}
	return nil, errEOF
}

func (l *lexer) hex() (Object, error) {
	l.pos++ // <
	var out []byte
	var hi int = -1
	for l.pos < len(l.b) {
		c := l.b[l.pos]
		l.pos++
		if c == '>' {
			if hi >= 0 {
				out = append(out, byte(hi<<4))
			}
			return String(out), nil
		}
		v := hexVal(c)
		if v < 0 {
			continue
		}
		if hi < 0 {
			hi = v
		} else {
			out = append(out, byte(hi<<4|v))
			hi = -1
		}
	}
	return nil, errEOF
}

func hexVal(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return -1
}

// object reads a complete object. refs allows "n g R" (not in
// content streams).
func (l *lexer) object(refs bool) (Object, error) {
	t, err := l.token()
	if err != nil {
		return nil, err
	}
	return l.complete(t, refs)
}

func (l *lexer) complete(t Object, refs bool) (Object, error) {
	switch v := t.(type) {
	case Operator:
		if v == "[" || v == "<<" {
			if l.depth >= maxDepth {
				return nil, msg.Errorf("PDX-PDF-323", "nested deeper than %d at position %d", maxDepth, l.pos)
			}
			l.depth++
			defer func() { l.depth-- }()
		}
		switch v {
		case "[":
			var arr Array
			for {
				t, err := l.token()
				if err != nil {
					return nil, err
				}
				if t == Operator("]") {
					return arr, nil
				}
				o, err := l.complete(t, refs)
				if err != nil {
					return nil, err
				}
				arr = append(arr, o)
			}
		case "<<":
			d := Dict{}
			for {
				t, err := l.token()
				if err != nil {
					return nil, err
				}
				if t == Operator(">>") {
					return d, nil
				}
				k, ok := t.(Name)
				if !ok {
					return nil, msg.Errorf("PDX-PDF-324", "key in the dictionary is not a name: %v", t)
				}
				o, err := l.object(refs)
				if err != nil {
					return nil, err
				}
				d[k] = o
			}
		}
	case int64:
		if !refs {
			return v, nil
		}
		// Look ahead for "g R".
		save := l.pos
		t2, err := l.token()
		if g, ok := t2.(int64); err == nil && ok {
			t3, err := l.token()
			if err == nil && t3 == Operator("R") {
				return Ref{int(v), int(g)}, nil
			}
		}
		l.pos = save
		return v, nil
	}
	return t, nil
}
