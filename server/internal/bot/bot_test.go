package bot

import (
	"bytes"
	"errors"
	"testing"
)

// The hello both ways: three bytes, version 1, each kind and state.
func TestHelloCodec(t *testing.T) {
	for _, k := range Kinds {
		for _, on := range []bool{true, false} {
			h := Hello{Kind: k, On: on}
			raw := EncodeHello(h)
			state := byte(0)
			if on {
				state = 1
			}
			if !bytes.Equal(raw, []byte{1, byte(k), state}) {
				t.Fatalf("%+v encodes % x", h, raw)
			}
			got, err := DecodeHello(raw)
			if err != nil || got != h {
				t.Fatalf("% x decodes %+v %v", raw, got, err)
			}
		}
	}
	if len(Kinds) != 3 || KindExternal != 1 || KindBesideClient != 2 || KindBuiltin != 3 || Version != 1 || Size != 3 {
		t.Fatal("the wire's numbers moved")
	}
}

// What cannot be read: another version (ErrVersion, whatever follows), a
// wrong length, a kind or a state outside the lists.
func TestHelloRefused(t *testing.T) {
	for name, tc := range map[string]struct {
		raw     []byte
		version bool
	}{
		"empty":             {nil, false},
		"version 2":         {[]byte{2, 1, 1}, true},
		"version 0":         {[]byte{0, 1, 1}, true},
		"version 2, longer": {[]byte{2, 1, 1, 9, 9}, true},
		"short":             {[]byte{1, 1}, false},
		"long":              {[]byte{1, 1, 1, 0}, false},
		"kind 0":            {[]byte{1, 0, 1}, false},
		"kind 4":            {[]byte{1, 4, 1}, false},
		"state 2":           {[]byte{1, 3, 2}, false},
	} {
		_, err := DecodeHello(tc.raw)
		if err == nil {
			t.Errorf("%s: read", name)
			continue
		}
		if errors.Is(err, ErrVersion) != tc.version {
			t.Errorf("%s: ErrVersion %v, want %v (%v)", name, !tc.version, tc.version, err)
		}
	}
}

// The answer both ways, and what a client must not read as one.
func TestAnswerCodec(t *testing.T) {
	for v := VerdictAccepted; v <= VerdictAddressLimit; v++ {
		for p := PolicyAllowed; p <= PolicyRefused; p++ {
			a := Answer{Verdict: v, Policy: p}
			raw := EncodeAnswer(a)
			if !bytes.Equal(raw, []byte{1, byte(v), byte(p)}) {
				t.Fatalf("%+v encodes % x", a, raw)
			}
			got, err := DecodeAnswer(raw)
			if err != nil || got != a {
				t.Fatalf("% x decodes %+v %v", raw, got, err)
			}
		}
	}
	if VerdictAccepted != 1 || VerdictRefused != 2 || VerdictBuiltinOnly != 3 || VerdictAddressLimit != 4 ||
		PolicyAllowed != 1 || PolicyBuiltin != 2 || PolicyRefused != 3 {
		t.Fatal("the wire's numbers moved")
	}
	for name, raw := range map[string][]byte{
		"empty": nil, "short": {1, 1}, "long": {1, 1, 1, 1}, "verdict 0": {1, 0, 1}, "verdict 5": {1, 5, 1},
		"policy 0": {1, 1, 0}, "policy 4": {1, 1, 4},
	} {
		if _, err := DecodeAnswer(raw); err == nil || errors.Is(err, ErrVersion) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := DecodeAnswer([]byte{2, 1, 1}); !errors.Is(err, ErrVersion) {
		t.Errorf("version 2: %v", err)
	}
}

// Each policy against each kind.
func TestPolicyCheck(t *testing.T) {
	want := map[Policy][3]Verdict{
		PolicyAllowed: {VerdictAccepted, VerdictAccepted, VerdictAccepted},
		PolicyBuiltin: {VerdictBuiltinOnly, VerdictBuiltinOnly, VerdictAccepted},
		PolicyRefused: {VerdictRefused, VerdictRefused, VerdictRefused},
	}
	for p, vs := range want {
		for i, k := range Kinds {
			if got := p.Check(k); got != vs[i] {
				t.Errorf("policy %s, kind %s: verdict %s, want %s", p, k, got.Label(), vs[i].Label())
			}
		}
	}
}

// The names: the flag's values, the log's and the metrics' words.
func TestNames(t *testing.T) {
	for name, p := range map[string]Policy{"allowed": PolicyAllowed, "builtin": PolicyBuiltin, "refused": PolicyRefused} {
		got, err := ParsePolicy(name)
		if err != nil || got != p || p.String() != name {
			t.Errorf("%s: %v %v %s", name, got, err, p)
		}
	}
	for _, bad := range []string{"", "Allowed", "built-in", "no", "1"} {
		if _, err := ParsePolicy(bad); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
	if KindNone.String() != "-" || KindExternal.String() != "external" || KindBesideClient.String() != "beside-client" ||
		KindBuiltin.String() != "builtin" {
		t.Error("a kind's name moved")
	}
	if KindNone.Valid() || Kind(4).Valid() {
		t.Error("kind 0 or 4 is valid")
	}
	labels := map[string]bool{}
	for v := VerdictAccepted; v <= VerdictAddressLimit; v++ {
		labels[v.Label()] = true
		if v.Text() == "" || v.Accepted() != (v == VerdictAccepted) {
			t.Errorf("verdict %d", v)
		}
	}
	if len(labels) != 4 {
		t.Errorf("labels %v", labels)
	}
}
