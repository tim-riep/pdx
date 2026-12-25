package hyph

import "testing"

// eu lists the official languages of the European Union.
var eu = []string{"bg", "cs", "da", "de", "el", "en", "es", "et", "fi", "fr", "ga", "hr", "hu", "it", "lt", "lv", "mt", "nl", "pl", "pt", "ro", "sk", "sl", "sv"}

func TestLanguagesOfTheEU(t *testing.T) {
	cases := map[string][]string{
		"bg":    {"фак-ту-ра", "Бъл-га-рия"},
		"cs":    {"fak-tu-ra", "praž-ský", "přá-tel-ství", "pod-svě-tí", "ode-jít", "Če-cho-slo-ven-sko", "smrt"},
		"da":    {"reg-nings-num-mer"},
		"de-AT": {"Rech-nung"},
		"el":    {"τι-μο-λό-γιο"},
		"en":    {"hy-phen-ation"},
		"en-GB": {"hy-phen-a-tion"},
		"es":    {"fac-tu-ra-ción"},
		"et":    {"ar-ve"},
		"fi":    {"las-ku-tus", "ve-ro-tie-dot", "asia-kas", "mak-set-ta-va", "hel-sin-ki", "yh-teen-sä"},
		"fr":    {"fac-tu-ra-tion", "l'uni-ver-si-té"},
		"ga":    {"son-rasc"},
		"hr":    {"ra-čun"},
		"hu":    {"szám-la-szám", "asszony", "rend-szer", "igazság", "egész-ség", "ma-gyar", "megál-la-pít", "el-szá-mo-lás", "fi-ze-ten-dő", "tech-ni-ka", "ha-táridő"},
		"it":    {"fat-tu-ra-zio-ne", "dell’uni-ver-si-tà"},
		"lt":    {"są-skai-ta"},
		"lv":    {"rē-ķins", "aiz-nest", "Lat-vi-jas"},
		"mt":    {"kit-ba", "kon-ti-jiet", "Mal-ti"},
		"nl":    {"fac-tuur-num-mer"},
		"pl":    {"fak-tu-ra"},
		"pt":    {"fa-tu-ra-ção"},
		"ro":    {"fac-tu-ră", "con-struc-ție", "punc-taj", "pomi", "ro-mâ-nesc"},
		"sk":    {"fak-túra"},
		"sl":    {"ra-čun"},
		"sv":    {"fak-tu-ra", "fak-tu-ra-num-mer", "räk-ning", "flicka", "tryck-ning", "be-tal-ning", "för-säkring", "landskap", "bokstav", "sjunga", "män-nis-ka", "för-fal-lo-da-tum"},
	}
	for _, l := range eu {
		if _, ok, err := ForLanguage(l); err != nil || !ok {
			t.Errorf("%s: no hyphenation: %v", l, err)
		}
	}
	for lang, words := range cases {
		p, ok, err := ForLanguage(lang)
		if err != nil || !ok {
			t.Errorf("%s: %v", lang, err)
			continue
		}
		for _, want := range words {
			in := ""
			for _, r := range want {
				if r != '-' {
					in += string(r)
				}
			}
			if got := show(in, p.Hyphenate(in, 0, 0)); got != want {
				t.Errorf("%s: %s, expected %s", lang, got, want)
			}
		}
	}
}

func FuzzHyphenate(f *testing.F) {
	for _, s := range []string{"odejít", "l'université", "’’", "ĦGĦ", "\xff", "nc", "ch"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		for _, l := range []string{"cs", "fi", "hu", "lv", "mt", "ro", "sv", "it"} {
			p, _, err := ForLanguage(l)
			if err != nil {
				t.Fatal(err)
			}
			last := 0
			for _, c := range p.Hyphenate(s, 0, 0) {
				if c <= last || c >= len([]rune(s)) {
					t.Fatalf("%s %q: point %d after %d", l, s, c, last)
				}
				last = c
			}
		}
	})
}
