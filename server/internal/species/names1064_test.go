package species

import "testing"

// Both layouts of the names' table: with the row's number and without it.
func TestObjectNamesWithRowNumber1064(t *testing.T) {
	got := ParseObjectNames([][]string{
		{"1", "414", "SN_A", "x", "0", "0", "0", "0", "0", "Guard A"},
		{"1", "SN_B", "x", "0", "0", "0", "0", "0", "Guard B"},
		{"0", "415", "SN_C", "x", "0", "0", "0", "0", "0", "Off"},
	})
	if len(got) != 2 || got["SN_A"] != "Guard A" || got["SN_B"] != "Guard B" {
		t.Fatalf("%+v", got)
	}
}
