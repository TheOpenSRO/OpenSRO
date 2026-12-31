package metrics

import (
	"database/sql"
	"database/sql/driver"
	"reflect"
	"testing"
)

type anyConn struct{ driver.Conn }

func (anyConn) CheckNamedValue(*driver.NamedValue) error { return nil }

// Round 1313: whatever reaches a query as text, PostgreSQL can take it.
func TestQueryTextIsRepaired(t *testing.T) {
	bad, good := "a\x00b\xffc", "abc"
	keep := []string{"가", bad}
	for _, c := range []struct{ in, want any }{
		{bad, good}, {"안녕 مرحبا", "안녕 مرحبا"}, {&bad, &good}, {(*string)(nil), (*string)(nil)}, {int64(7), int64(7)},
		{sql.NullString{String: bad, Valid: true}, sql.NullString{String: good, Valid: true}},
		{keep, []string{"가", good}}, {[]byte(bad), []byte(bad)}, {nil, nil},
	} {
		nv := &driver.NamedValue{Value: c.in}
		if err := (&conn_{Conn: anyConn{}}).CheckNamedValue(nv); err != nil || !reflect.DeepEqual(nv.Value, c.want) {
			t.Errorf("%#v became %#v, %v", c.in, nv.Value, err)
		}
	}
	if bad != "a\x00b\xffc" || keep[1] != bad {
		t.Error("the caller's own text was changed")
	}
}
