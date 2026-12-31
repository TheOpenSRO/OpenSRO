package wiretext

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestTextOfEveryLanguagePasses(t *testing.T) {
	for _, s := range []string{"", "hello, world", "two\nlines\tand a tab", "안녕하세요", "مُحَمَّدٌ رَسُولٌ", "ÇĞİÖŞÜ çğıöşü", "Straße", "日本語",
		"\u200fשָׁלוֹם\u200e", "👩\u200d👧 ❤\ufe0f", "e\u0301", "'; DROP TABLE characters; --", "%s %n [b]x[/b]"} {
		if got := Clean(s); got != s || !IsClean(s) || String([]byte(s)) != s {
			t.Errorf("Clean(%q) = %q", s, got)
		}
	}
}

func TestWhatIsTakenOut(t *testing.T) {
	for in, want := range map[string]string{
		"a\x00b\x01c\x7fd":              "abcd",
		"a\xffb\xc3":                    "ab",
		"\xed\xa0\x80x":                 "x", // half a surrogate pair
		"\xc0\xafx":                     "x", // an overlong slash
		"\xf4\x90\x80\x80x":             "x", // past the last code point
		"ad\u200bmin":                   "admin",
		"\u202egnp.exe":                 "gnp.exe",
		"\u2066a\u2069\ufeffb":          "ab",
		"\u3164\u115f":                  "",
		"a\ufffe\U0001ffffb\U000e0041c": "abc",
		"a\u0085b\u2028c":               "abc",
	} {
		if got := Clean(in); got != want || IsClean(in) {
			t.Errorf("Clean(%q) = %q, want %q", in, got, want)
		}
	}
	tower := "a" + strings.Repeat("\u0301\u200d", 400) + "b"
	if got := Clean(tower); utf8.RuneCountInString(got) != MaxMarks+2 {
		t.Errorf("a tower of accents keeps %d characters", utf8.RuneCountInString(got))
	}
	if got := Line("a\r\nb\tc"); got != "a  b c" {
		t.Errorf("Line = %q", got)
	}
}

func TestCutsBetweenCharacters(t *testing.T) {
	const s = "가나다" // three bytes each
	for limit, want := range map[int]string{0: "", 2: "", 3: "가", 5: "가", 8: "가나", 9: s, 99: s} {
		if got := Cut(s, limit); got != want {
			t.Errorf("Cut(%d) = %q, want %q", limit, got, want)
		}
	}
	if CutRunes(s, 2) != "가나" || CutRunes(s, 3) != s || CutRunes(s, 0) != "" {
		t.Error("CutRunes")
	}
	b := Append(nil, strings.Repeat("가", 30000))
	if n := int(b[0]) | int(b[1])<<8; n != len(b)-2 || !utf8.Valid(b[2:]) {
		t.Errorf("Append: length %d of %d bytes", n, len(b)-2)
	}
}

// Whatever the bytes, the result is valid, clean, no longer, and the same
// when cleaned again.
func TestAnyBytes(t *testing.T) {
	rnd := rand.New(rand.NewSource(1313))
	pieces := [][]byte{{0}, {0xff}, []byte("\u202e"), []byte("\u0301"), []byte("가"), []byte("م"), {0xe2, 0x80}, {0xf0, 0x9f}, []byte("a"), {'\n'}}
	for i := 0; i < 50000; i++ {
		var b []byte
		for n := rnd.Intn(20); n > 0; n-- {
			if rnd.Intn(2) == 0 {
				b = append(b, byte(rnd.Intn(256)))
			} else {
				b = append(b, pieces[rnd.Intn(len(pieces))]...)
			}
		}
		s := String(b)
		if !utf8.ValidString(s) || len(s) > len(b) || !IsClean(s) || strings.ContainsRune(s, 0) {
			t.Fatalf("String(%x) = %q", b, s)
		}
		if d := ForDatabase(string(b)); !utf8.ValidString(d) || strings.ContainsRune(d, 0) {
			t.Fatalf("ForDatabase(%x) = %q", b, d)
		}
		if utf8.Valid(b) && !bytes.ContainsRune(b, 0) && ForDatabase(string(b)) != string(b) {
			t.Fatalf("ForDatabase changed %q", b)
		}
	}
}

func TestPlainTextIsNotCopied(t *testing.T) {
	s := strings.Repeat("plain ", 20)
	if n := testing.AllocsPerRun(100, func() { _ = Clean(s) }); n != 0 {
		t.Errorf("%v allocations", n)
	}
}

// notWire is the packages that read files of the game or of the operator, not
// what a connection sent.
var notWire = map[string]bool{"ban": true, "bms": true, "bmt": true, "bsk": true, "bsr": true, "cpd": true, "ddj": true, "efp": true,
	"mapm": true, "mapo": true, "environment": true, "navmesh": true, "pk2": true, "quest": true, "namefilter": true, "refdata": true,
	"reftable": true, "assetfs": true, "nest": true, "leveldrop": true, "retexture": true, "settings": true, "testnpc": true, "clientpacks": true,
	"gameworld": true, "combat": true, "statuseffect": true, "skillparam": true, "objidx": true, "temple": true, "wiretext": true}

// raw is the conversions that may stay, by file and function, and why.
var raw = map[string]string{
	"retailgw/handshake_server.go:Respond":       "a challenge's bytes compared",
	"retailgw/wire.go:str":                       "a login's name and password: LoginService.Login refuses an unclean name, the password is only hashed",
	"retailsrv/agent.go:DecodeAgentLogin":        "the same; an unclean id is refused there",
	"session/buffs.go:DecodeBuffStart":           "a disguise: a record's bytes, checked by its own decoder",
	"session/chat.go:globalChatText":             "characters of a text already cleaned",
	"session/frontendtheme.go:sanitizeCopyright": "characters of the operator's own text",
	"session/wire.go:decodeRawStrings":           "what decodeStringsPrefix cleans, and what is refused instead: logins, GM commands",
}

// Every text a decoder takes out of a message goes through String.
func TestEveryDecoderReadsItsTextsHere(t *testing.T) {
	used := map[string]bool{}
	files, err := filepath.Glob("../*/*.go")
	if err != nil || len(files) < 200 {
		t.Fatalf("%d files, %v", len(files), err)
	}
	for _, file := range files {
		dir := filepath.Base(filepath.Dir(file))
		if notWire[dir] || strings.HasSuffix(file, "_test.go") {
			continue
		}
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, file, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			taken := map[string]bool{}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if a, ok := n.(*ast.AssignStmt); ok {
					for i, r := range a.Rhs { // b, err := r.bytes(n) too: the first name
						if id, ok := a.Lhs[i].(*ast.Ident); ok && cutOut(r) {
							taken[id.Name] = true
						}
					}
				}
				return true
			})
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				c, ok := n.(*ast.CallExpr)
				if !ok || len(c.Args) != 1 {
					return true
				}
				if id, ok := c.Fun.(*ast.Ident); !ok || id.Name != "string" {
					return true
				}
				id, isIdent := c.Args[0].(*ast.Ident)
				if !cutOut(c.Args[0]) && !(isIdent && taken[id.Name]) {
					return true
				}
				key := dir + "/" + filepath.Base(file) + ":" + fn.Name.Name
				if raw[key] == "" {
					t.Errorf("%s: %s makes a string of received bytes itself; use wiretext.String, or list %q with the reason", fset.Position(c.Pos()), fn.Name.Name, key)
				}
				used[key] = true
				return true
			})
		}
	}
	for key := range raw {
		if !used[key] {
			t.Errorf("%q is listed and has no such conversion", key)
		}
	}
}

// cutOut is x[a:b] or a reader's take(n) or bytes(n).
func cutOut(e ast.Expr) bool {
	switch v := e.(type) {
	case *ast.SliceExpr:
		return true
	case *ast.CallExpr:
		s, ok := v.Fun.(*ast.SelectorExpr)
		return ok && (s.Sel.Name == "take" || s.Sel.Name == "bytes")
	}
	return false
}
