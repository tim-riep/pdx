// Package hyph hyphenates words with Liang's algorithm (1983) using
// TeX hyphenation patterns from hyph-utf8. It covers the official languages
// of the European Union: most with embedded patterns (licenses in
// patterns/README.md), Czech, Finnish, Hungarian, Latvian, Maltese, Romanian
// and Swedish with rules.
package hyph

import (
	"bufio"
	"bytes"
	"embed"
	"strings"
	"sync"
	"unicode"

	"github.com/tim-riep/pdx/msg"
)

//go:embed patterns/*.txt
var files embed.FS

// Patterns is a loaded set of hyphenation patterns.
type Patterns struct {
	pats       map[string][]uint8 // letter sequence to values between the letters
	maxLen     int
	exceptions map[string][]int
	// LeftMin and RightMin are the minimum number of letters before and after a
	// hyphenation point, as specified by the patterns.
	LeftMin, RightMin int
	rules             *rules // instead of patterns
}

// Parse reads patterns in the hyph-utf8 text format (one pattern per line,
// such as "a1b2c") and optional exceptions (one word per line with hyphens).
func Parse(pat, hyp []byte, left, right int) (*Patterns, error) {
	p := &Patterns{pats: map[string][]uint8{}, exceptions: map[string][]int{}, LeftMin: left, RightMin: right}
	sc := bufio.NewScanner(bytes.NewReader(pat))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "%") {
			continue
		}
		var letters []rune
		var vals []uint8
		pending := uint8(0)
		for _, r := range line {
			if r >= '0' && r <= '9' {
				pending = uint8(r - '0')
				continue
			}
			vals = append(vals, pending)
			pending = 0
			letters = append(letters, r)
		}
		vals = append(vals, pending)
		if len(letters) == 0 {
			return nil, msg.Errorf("PDX-FONT-201", "hyphenation pattern %q without letters", line)
		}
		key := string(letters)
		p.pats[key] = vals
		p.maxLen = max(p.maxLen, len(letters))
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	sc = bufio.NewScanner(bytes.NewReader(hyp))
	for sc.Scan() {
		w := strings.TrimSpace(sc.Text())
		if w == "" || strings.HasPrefix(w, "%") {
			continue
		}
		var pos []int
		n := 0
		for _, r := range w {
			if r == '-' {
				pos = append(pos, n)
				continue
			}
			n++
		}
		p.exceptions[strings.ReplaceAll(strings.ToLower(w), "-", "")] = pos
	}
	return p, sc.Err()
}

// Hyphenate returns the hyphenation points of a word as the number of
// characters before the point. Only letter sequences are considered,
// punctuation at the start and end is left untouched. The parts of a word with
// apostrophes ("dell'università") are hyphenated on their own. left and right
// are the minimum number of characters before and after a hyphenation point
// (hyphenation-remain- and -push-character-count), 0 uses the pattern values.
func (p *Patterns) Hyphenate(word string, left, right int) []int {
	runes := []rune(word)
	start, end := 0, len(runes)
	for start < end && !unicode.IsLetter(runes[start]) {
		start++
	}
	for end > start && !unicode.IsLetter(runes[end-1]) {
		end--
	}
	var out []int
	from := start
	for i := start; i <= end; i++ {
		switch {
		case i == end || runes[i] == '\'' || runes[i] == '’':
			for _, c := range p.letters(runes[from:i], left, right) {
				out = append(out, from+c)
			}
			from = i + 1
		case !unicode.IsLetter(runes[i]):
			return nil // compound expressions with digits or symbols
		}
	}
	return out
}

// letters hyphenates a sequence of letters.
func (p *Patterns) letters(core []rune, left, right int) []int {
	left = max(left, p.LeftMin, 1)
	right = max(right, p.RightMin, 1)
	if len(core) < left+right {
		return nil
	}
	lower := []rune(strings.ToLower(string(core)))
	if len(lower) != len(core) {
		return nil
	}
	var cuts []int
	if ex, ok := p.exceptions[string(lower)]; ok {
		cuts = ex
	} else if p.rules != nil {
		cuts = p.rules.cuts(lower)
	} else {
		w := append(append([]rune{'.'}, lower...), '.')
		vals := make([]uint8, len(w)+1)
		for i := range w {
			for j := i + 1; j <= len(w) && j-i <= p.maxLen; j++ {
				if pv, ok := p.pats[string(w[i:j])]; ok {
					for k, v := range pv {
						if v > vals[i+k] {
							vals[i+k] = v
						}
					}
				}
			}
		}
		// vals[k] lies before w[k], w[0] is the dot. A point after n
		// letters of the word corresponds to vals[n+1].
		for n := 1; n < len(lower); n++ {
			if vals[n+1]%2 == 1 {
				cuts = append(cuts, n)
			}
		}
	}
	var out []int
	for _, c := range cuts {
		if c >= left && len(core)-c >= right {
			out = append(out, c)
		}
	}
	return out
}

var (
	mu    sync.Mutex
	cache = map[string]*Patterns{}
)

// languages maps language codes to the embedded patterns or, without a file,
// to rules. A code with a country takes precedence. English is American
// English except in the United Kingdom and in the EU countries Ireland and
// Malta. German in Austria and Switzerland uses the German patterns.
var languages = map[string]struct {
	file        string
	left, right int
}{
	"bg":    {"bg", 2, 2},
	"cs":    {"", 2, 2},
	"da":    {"da", 2, 2},
	"de":    {"de-1996", 2, 2},
	"el":    {"el-monoton", 2, 2},
	"en":    {"en-us", 2, 3},
	"en-gb": {"en-gb", 2, 3},
	"en-ie": {"en-gb", 2, 3},
	"en-mt": {"en-gb", 2, 3},
	"es":    {"es", 2, 2},
	"et":    {"et", 2, 2},
	"fi":    {"", 2, 2},
	"fr":    {"fr", 2, 2},
	"ga":    {"ga", 2, 3},
	"hr":    {"hr", 2, 2},
	"hu":    {"", 2, 2},
	"it":    {"it", 2, 2},
	"lt":    {"lt", 2, 2},
	"lv":    {"", 2, 2},
	"mt":    {"", 2, 2},
	"nl":    {"nl", 2, 2},
	"pl":    {"pl", 2, 2},
	"pt":    {"pt", 2, 3},
	"ro":    {"", 2, 2},
	"sk":    {"sk", 2, 3},
	"sl":    {"sl", 2, 2},
	"sv":    {"", 2, 2},
}

// ForLanguage returns the patterns for a language given as BCP 47 or XSL
// (language and country), such as "de", "de-DE" or "en-GB". ok is false if
// no patterns are available.
func ForLanguage(lang string) (*Patterns, bool, error) {
	l := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(lang)), "_", "-")
	spec, ok := languages[l]
	if !ok {
		l, _, _ = strings.Cut(l, "-")
		if spec, ok = languages[l]; !ok {
			return nil, false, nil
		}
	}
	if spec.file == "" {
		return &Patterns{rules: rulesets[l], LeftMin: spec.left, RightMin: spec.right}, true, nil
	}
	mu.Lock()
	defer mu.Unlock()
	if p, ok := cache[spec.file]; ok {
		return p, true, nil
	}
	pat, err := files.ReadFile("patterns/" + spec.file + ".pat.txt")
	if err != nil {
		return nil, false, err
	}
	hyp, _ := files.ReadFile("patterns/" + spec.file + ".hyp.txt")
	p, err := Parse(pat, hyp, spec.left, spec.right)
	if err != nil {
		return nil, false, msg.Errorf("PDX-FONT-202", "hyphenation patterns %s: %w", spec.file, err)
	}
	cache[spec.file] = p
	return p, true, nil
}
