package gen

// toUpperCase and toLowerCase as Node writes them: Go's strings.ToUpper
// and ToLower map each rune to one rune, of Go's Unicode, where JavaScript
// maps some to several (ß is SS) and Σ at the end of a word to ς. The
// code points whose case differs were read from Node 24 (Unicode 17).

func init() {
	helperDefs["godeToUpper"] = helperDef{imports: []string{"strings"}, deps: []string{"godeCaseTabs", "godeASCII"}, code: `
// godeToUpper is s.toUpperCase().
func godeToUpper(s string) string {
	if godeASCII(s) {
		return strings.ToUpper(s)
	}
	var b strings.Builder
	for _, r := range s {
		if m, ok := godeUpperTab[r]; ok {
			b.WriteString(m)
			continue
		}
		b.WriteString(strings.ToUpper(string(r)))
	}
	return b.String()
}
`}
	helperDefs["godeToLower"] = helperDef{imports: []string{"strings", "unicode"}, deps: []string{"godeCaseTabs", "godeASCII"}, code: `
// godeToLower is s.toLowerCase(): Σ is ς where it ends a word, after a
// letter and before none.
func godeToLower(s string) string {
	if godeASCII(s) {
		return strings.ToLower(s)
	}
	rs := []rune(s)
	var b strings.Builder
	for i, r := range rs {
		if r == 0x3a3 && godeFinalSigma(rs, i) {
			b.WriteRune(0x3c2)
			continue
		}
		if m, ok := godeLowerTab[r]; ok {
			b.WriteString(m)
			continue
		}
		b.WriteString(strings.ToLower(string(r)))
	}
	return b.String()
}

// godeFinalSigma reports whether the Σ at i ends a word: a cased letter
// before it and none after it, the marks between them skipped.
func godeFinalSigma(rs []rune, i int) bool {
	ignorable := func(r rune) bool {
		return unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf, unicode.Lm, unicode.Sk) || r == '\'' || r == '.' || r == ':' || r == 0xb7 || r == 0x2019
	}
	cased := func(r rune) bool {
		return unicode.IsUpper(r) || unicode.IsLower(r) || unicode.IsTitle(r)
	}
	before := false
	for j := i - 1; j >= 0; j-- {
		if ignorable(rs[j]) {
			continue
		}
		before = cased(rs[j])
		break
	}
	if !before {
		return false
	}
	for j := i + 1; j < len(rs); j++ {
		if ignorable(rs[j]) {
			continue
		}
		return !cased(rs[j])
	}
	return true
}
`}
	helperDefs["godeCaseTabs"] = helperDef{code: `
var godeUpperTab = map[rune]string{
	0xdf: "\u0053\u0053",
	0x149: "\u02bc\u004e",
	0x19b: "\ua7dc",
	0x1f0: "\u004a\u030c",
	0x264: "\ua7cb",
	0x390: "\u0399\u0308\u0301",
	0x3b0: "\u03a5\u0308\u0301",
	0x587: "\u0535\u0552",
	0x1c8a: "\u1c89",
	0x1e96: "\u0048\u0331",
	0x1e97: "\u0054\u0308",
	0x1e98: "\u0057\u030a",
	0x1e99: "\u0059\u030a",
	0x1e9a: "\u0041\u02be",
	0x1f50: "\u03a5\u0313",
	0x1f52: "\u03a5\u0313\u0300",
	0x1f54: "\u03a5\u0313\u0301",
	0x1f56: "\u03a5\u0313\u0342",
	0x1f80: "\u1f08\u0399",
	0x1f81: "\u1f09\u0399",
	0x1f82: "\u1f0a\u0399",
	0x1f83: "\u1f0b\u0399",
	0x1f84: "\u1f0c\u0399",
	0x1f85: "\u1f0d\u0399",
	0x1f86: "\u1f0e\u0399",
	0x1f87: "\u1f0f\u0399",
	0x1f88: "\u1f08\u0399",
	0x1f89: "\u1f09\u0399",
	0x1f8a: "\u1f0a\u0399",
	0x1f8b: "\u1f0b\u0399",
	0x1f8c: "\u1f0c\u0399",
	0x1f8d: "\u1f0d\u0399",
	0x1f8e: "\u1f0e\u0399",
	0x1f8f: "\u1f0f\u0399",
	0x1f90: "\u1f28\u0399",
	0x1f91: "\u1f29\u0399",
	0x1f92: "\u1f2a\u0399",
	0x1f93: "\u1f2b\u0399",
	0x1f94: "\u1f2c\u0399",
	0x1f95: "\u1f2d\u0399",
	0x1f96: "\u1f2e\u0399",
	0x1f97: "\u1f2f\u0399",
	0x1f98: "\u1f28\u0399",
	0x1f99: "\u1f29\u0399",
	0x1f9a: "\u1f2a\u0399",
	0x1f9b: "\u1f2b\u0399",
	0x1f9c: "\u1f2c\u0399",
	0x1f9d: "\u1f2d\u0399",
	0x1f9e: "\u1f2e\u0399",
	0x1f9f: "\u1f2f\u0399",
	0x1fa0: "\u1f68\u0399",
	0x1fa1: "\u1f69\u0399",
	0x1fa2: "\u1f6a\u0399",
	0x1fa3: "\u1f6b\u0399",
	0x1fa4: "\u1f6c\u0399",
	0x1fa5: "\u1f6d\u0399",
	0x1fa6: "\u1f6e\u0399",
	0x1fa7: "\u1f6f\u0399",
	0x1fa8: "\u1f68\u0399",
	0x1fa9: "\u1f69\u0399",
	0x1faa: "\u1f6a\u0399",
	0x1fab: "\u1f6b\u0399",
	0x1fac: "\u1f6c\u0399",
	0x1fad: "\u1f6d\u0399",
	0x1fae: "\u1f6e\u0399",
	0x1faf: "\u1f6f\u0399",
	0x1fb2: "\u1fba\u0399",
	0x1fb3: "\u0391\u0399",
	0x1fb4: "\u0386\u0399",
	0x1fb6: "\u0391\u0342",
	0x1fb7: "\u0391\u0342\u0399",
	0x1fbc: "\u0391\u0399",
	0x1fc2: "\u1fca\u0399",
	0x1fc3: "\u0397\u0399",
	0x1fc4: "\u0389\u0399",
	0x1fc6: "\u0397\u0342",
	0x1fc7: "\u0397\u0342\u0399",
	0x1fcc: "\u0397\u0399",
	0x1fd2: "\u0399\u0308\u0300",
	0x1fd3: "\u0399\u0308\u0301",
	0x1fd6: "\u0399\u0342",
	0x1fd7: "\u0399\u0308\u0342",
	0x1fe2: "\u03a5\u0308\u0300",
	0x1fe3: "\u03a5\u0308\u0301",
	0x1fe4: "\u03a1\u0313",
	0x1fe6: "\u03a5\u0342",
	0x1fe7: "\u03a5\u0308\u0342",
	0x1ff2: "\u1ffa\u0399",
	0x1ff3: "\u03a9\u0399",
	0x1ff4: "\u038f\u0399",
	0x1ff6: "\u03a9\u0342",
	0x1ff7: "\u03a9\u0342\u0399",
	0x1ffc: "\u03a9\u0399",
	0xa7cd: "\ua7cc",
	0xa7cf: "\ua7ce",
	0xa7d3: "\ua7d2",
	0xa7d5: "\ua7d4",
	0xa7db: "\ua7da",
	0xfb00: "\u0046\u0046",
	0xfb01: "\u0046\u0049",
	0xfb02: "\u0046\u004c",
	0xfb03: "\u0046\u0046\u0049",
	0xfb04: "\u0046\u0046\u004c",
	0xfb05: "\u0053\u0054",
	0xfb06: "\u0053\u0054",
	0xfb13: "\u0544\u0546",
	0xfb14: "\u0544\u0535",
	0xfb15: "\u0544\u053b",
	0xfb16: "\u054e\u0546",
	0xfb17: "\u0544\u053d",
	0x10d70: "\U00010d50",
	0x10d71: "\U00010d51",
	0x10d72: "\U00010d52",
	0x10d73: "\U00010d53",
	0x10d74: "\U00010d54",
	0x10d75: "\U00010d55",
	0x10d76: "\U00010d56",
	0x10d77: "\U00010d57",
	0x10d78: "\U00010d58",
	0x10d79: "\U00010d59",
	0x10d7a: "\U00010d5a",
	0x10d7b: "\U00010d5b",
	0x10d7c: "\U00010d5c",
	0x10d7d: "\U00010d5d",
	0x10d7e: "\U00010d5e",
	0x10d7f: "\U00010d5f",
	0x10d80: "\U00010d60",
	0x10d81: "\U00010d61",
	0x10d82: "\U00010d62",
	0x10d83: "\U00010d63",
	0x10d84: "\U00010d64",
	0x10d85: "\U00010d65",
	0x16ebb: "\U00016ea0",
	0x16ebc: "\U00016ea1",
	0x16ebd: "\U00016ea2",
	0x16ebe: "\U00016ea3",
	0x16ebf: "\U00016ea4",
	0x16ec0: "\U00016ea5",
	0x16ec1: "\U00016ea6",
	0x16ec2: "\U00016ea7",
	0x16ec3: "\U00016ea8",
	0x16ec4: "\U00016ea9",
	0x16ec5: "\U00016eaa",
	0x16ec6: "\U00016eab",
	0x16ec7: "\U00016eac",
	0x16ec8: "\U00016ead",
	0x16ec9: "\U00016eae",
	0x16eca: "\U00016eaf",
	0x16ecb: "\U00016eb0",
	0x16ecc: "\U00016eb1",
	0x16ecd: "\U00016eb2",
	0x16ece: "\U00016eb3",
	0x16ecf: "\U00016eb4",
	0x16ed0: "\U00016eb5",
	0x16ed1: "\U00016eb6",
	0x16ed2: "\U00016eb7",
	0x16ed3: "\U00016eb8",
}

var godeLowerTab = map[rune]string{
	0x130: "\u0069\u0307",
	0x1c89: "\u1c8a",
	0xa7cb: "\u0264",
	0xa7cc: "\ua7cd",
	0xa7ce: "\ua7cf",
	0xa7d2: "\ua7d3",
	0xa7d4: "\ua7d5",
	0xa7da: "\ua7db",
	0xa7dc: "\u019b",
	0x10d50: "\U00010d70",
	0x10d51: "\U00010d71",
	0x10d52: "\U00010d72",
	0x10d53: "\U00010d73",
	0x10d54: "\U00010d74",
	0x10d55: "\U00010d75",
	0x10d56: "\U00010d76",
	0x10d57: "\U00010d77",
	0x10d58: "\U00010d78",
	0x10d59: "\U00010d79",
	0x10d5a: "\U00010d7a",
	0x10d5b: "\U00010d7b",
	0x10d5c: "\U00010d7c",
	0x10d5d: "\U00010d7d",
	0x10d5e: "\U00010d7e",
	0x10d5f: "\U00010d7f",
	0x10d60: "\U00010d80",
	0x10d61: "\U00010d81",
	0x10d62: "\U00010d82",
	0x10d63: "\U00010d83",
	0x10d64: "\U00010d84",
	0x10d65: "\U00010d85",
	0x16ea0: "\U00016ebb",
	0x16ea1: "\U00016ebc",
	0x16ea2: "\U00016ebd",
	0x16ea3: "\U00016ebe",
	0x16ea4: "\U00016ebf",
	0x16ea5: "\U00016ec0",
	0x16ea6: "\U00016ec1",
	0x16ea7: "\U00016ec2",
	0x16ea8: "\U00016ec3",
	0x16ea9: "\U00016ec4",
	0x16eaa: "\U00016ec5",
	0x16eab: "\U00016ec6",
	0x16eac: "\U00016ec7",
	0x16ead: "\U00016ec8",
	0x16eae: "\U00016ec9",
	0x16eaf: "\U00016eca",
	0x16eb0: "\U00016ecb",
	0x16eb1: "\U00016ecc",
	0x16eb2: "\U00016ecd",
	0x16eb3: "\U00016ece",
	0x16eb4: "\U00016ecf",
	0x16eb5: "\U00016ed0",
	0x16eb6: "\U00016ed1",
	0x16eb7: "\U00016ed2",
	0x16eb8: "\U00016ed3",
}
`}
}
