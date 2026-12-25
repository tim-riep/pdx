package hyph

import "strings"

// rules hyphenates by syllables for languages without patterns under a
// license that fits the Apache License 2.0. The rules are deliberately cautious: where the point depends on
// the origin of a word (prefixes, compounds, vowels in a row), there is none.
type rules struct {
	vowels string
	// units are letter groups that stand for one consonant and never break.
	units []string
	// onsets are consonant groups that go to the next line together.
	onsets []string
	// liquids are consonants that stay with the obstruent before them.
	obstruents, liquids string
	// after are groups that stay on the line when a third consonant follows.
	after []string
	// first keeps only the first of three or more consonants on the line, not
	// all but the last.
	first bool
	// prefixes take precedence over the consonant rules: before a consonant
	// the first point lies after a prefix that ends with a consonant
	// ("pod-světí"). Before a vowel ("od-ejít") and for a prefix with a vowel
	// before several consonants ("po-svěcovat") the origin of the word decides,
	// there is no point.
	prefixes []string
	// never are letter groups without a point before or within them.
	never []string
	// unclear are ends of the consonants between two vowels. If one of them
	// matches a longer group, it may belong to a compound and there is no point.
	unclear []string
	// silent is a final letter that is no syllable after a consonant.
	silent rune
}

// rulesets are the rules per language.
var rulesets = map[string]*rules{
	// Czech: pravidla.cz and Internetová jazyková příručka, section on
	// breaking words at the end of a line.
	"cs": {
		vowels: "aáeéěiíoóuúůyý", units: []string{"ch"},
		obstruents: "bcčdďfghkpstťvzšž", liquids: "lrř",
		onsets: []string{"stv", "sk", "ck", "šk", "čt", "zk"},
		prefixes: []string{"od", "nad", "pod", "před", "bez", "roz", "ob", "nej", "in", "dis", "ex", "sub", "ad", "ab",
			"po", "za", "na", "ná", "vy", "vý", "pro", "při", "pře", "do", "ne", "sou", "u", "ú", "o", "se", "zá", "pře", "de", "re"},
	},
	// Latvian: the last consonant before a vowel goes to the next line,
	// prefixes stay whole.
	"lv": {
		vowels: "aāeēiīoōuū", units: []string{"dz", "dž"},
		obstruents: "bcčdfgģhkķpstvzšž", liquids: "lļrj",
		prefixes: []string{"aiz", "ap", "at", "iz", "uz", "ie", "no", "sa", "pa", "ne", "pie", "bez", "caur", "pār", "jā", "vis"},
	},
	// Maltese: between two consonants, a single one goes to the next line.
	"mt": {
		vowels: "aàeèiìoòuù", units: []string{"għ"},
	},
	// Finnish: there is a point before every consonant with a vowel after it.
	"fi": {
		vowels: "aeiouyäöå",
	},
	// Hungarian: the last consonant goes to the next line, letters written with
	// several characters stay whole. The doubled ones would change their
	// spelling ("asszony", "asz-szony"), "dz" and "zs" at the seam of "-ság"
	// depend on the word. "határidő" (deadline) is a compound.
	"hu": {
		vowels: "aáeéiíoóöőuúüű", units: []string{"ch", "cs", "gy", "ly", "ny", "sz", "ty", "zs"},
		never:    []string{"ccs", "ggy", "lly", "nny", "ssz", "tty", "zzs", "dz", "azsá", "ázsá", "ezsé", "ézsé", "özsé", "áridő"},
		prefixes: []string{"meg", "el", "fel", "le", "be", "ki", "át", "szét", "túl", "leg", "össz", "ön", "fel", "vissza", "össze", "rá", "ide", "oda", "alá"},
	},
	// Swedish: one consonant goes to the next line, "ck", "ng", "x" and
	// the spellings of the sje and tje sounds are not broken.
	"sv": {
		vowels: "aeiouyåäöé",
		never: []string{"ck", "ng", "x", "sch", "sj", "tj", "kj", "bl", "fl", "gl", "kl", "pl",
			"br", "dr", "fr", "gr", "kr", "pr", "tr", "qu"},
		unclear: []string{"sk", "sp", "st", "sl", "sm", "sn", "sv", "tv", "kv"},
		prefixes: []string{"för", "be", "ge", "in", "ut", "upp", "av", "om", "under", "över", "an", "till", "med", "mot", "sam",
			"fram", "från", "åter", "miss", "bort", "hem", "ner", "ned", "på", "o"},
	},
	// Romanian: DOOM3, phonetic hyphenation.
	"ro": {
		vowels: "aăâeiîou", units: []string{"ch", "gh", "qu"},
		obstruents: "bcdfghptv", liquids: "lr",
		after: []string{"lp", "mp", "nc", "nd", "rc", "rt", "st"}, first: true,
		prefixes: []string{"in", "dez", "sub", "ad", "ab", "ob", "trans", "inter", "super", "an", "ex", "des"},
		silent:   'i',
	},
}

// cuts returns the points of a word in lower case as the number of letters
// before them.
func (r *rules) cuts(w []rune) []int {
	vowel := func(i int) bool { return strings.ContainsRune(r.vowels, w[i]) }
	first, prefix := 0, -1
	for _, p := range r.prefixes {
		n := len([]rune(p))
		if n >= len(w)-1 || string(w[:n]) != p || n < prefix {
			continue
		}
		switch {
		case vowel(n - 1):
			if !vowel(n) && !vowel(n+1) && r.split(w[n:n+2]) > 0 {
				first = max(first, n+3)
			}
		case vowel(n):
			first = max(first, n+1)
		default:
			prefix = n
		}
	}
	end := len(w)
	if r.silent != 0 && end > 1 && w[end-1] == r.silent && !vowel(end-2) {
		end-- // the final i of "pomi" is not a syllable
	}
	var out []int
	last := -1 // last vowel
	for i := 0; i < end; i++ {
		if !vowel(i) {
			continue
		}
		if last >= 0 && i > last+1 {
			run := w[last+1 : i]
			c := last + 1 + r.split(run)
			if prefix > last && prefix < i {
				c = prefix
			}
			if c >= first && (c == prefix || !r.isUnclear(run)) && !r.forbidden(w, c) {
				out = append(out, c)
			}
		}
		last = i
	}
	return out
}

// isUnclear reports whether the seam of a compound may lie in the consonants.
func (r *rules) isUnclear(run []rune) bool {
	for _, u := range r.unclear {
		if len(run) > len([]rune(u)) && strings.HasSuffix(string(run), u) {
			return true
		}
	}
	return false
}

// forbidden reports whether a point after c letters lies before or within a
// group that is never broken.
func (r *rules) forbidden(w []rune, c int) bool {
	for _, g := range r.never {
		n := len([]rune(g))
		for i := max(c-n+1, 0); i <= c && i+n <= len(w); i++ {
			if string(w[i:i+n]) == g {
				return true
			}
		}
	}
	return false
}

// split returns how many letters of the consonants between two vowels stay on
// the line.
func (r *rules) split(c []rune) int {
	// Bounds between consonants, with letter groups as one.
	var at []int
	for i := 0; i < len(c); {
		at = append(at, i)
		n := 1
		for _, u := range r.units {
			if strings.HasPrefix(string(c[i:]), u) {
				n = len([]rune(u))
			}
		}
		i += n
	}
	if len(at) == 1 {
		return 0
	}
	s := string(c)
	best := at[len(at)-1]
	if len(at) >= 2 {
		k := at[len(at)-2]
		if best-k == 1 && strings.ContainsRune(r.obstruents, c[k]) && strings.ContainsRune(r.liquids, c[best]) {
			best = k
		}
	}
	if len(at) > 2 {
		for _, a := range r.after {
			if n := len([]rune(a)); strings.HasPrefix(s, a) && n <= best {
				return best
			}
		}
		if r.first && best > at[1] {
			best = at[1]
		}
		for _, o := range r.onsets {
			if n := len(c) - len([]rune(o)); strings.HasSuffix(s, o) && n > 0 && n < best {
				best = n
			}
		}
	}
	return best
}
