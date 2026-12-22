package nest

import (
	"strings"
	"testing"
)

// Round 1031: the shape a skill belongs to and the shape it gives.
func TestSkillShapes(t *testing.T) {
	for in, want := range map[uint8]uint8{'P': 0, 'X': ShapeSecond, 'Y': ShapeThird, 0: 0, 'D': 0} {
		if got := FormOf(in); got != want {
			t.Errorf("FormOf(%d) = %d, want %d", in, got, want)
		}
	}
	const msch = "1836278632"
	csv := "ID,Basic_Code,AI_SkillType,Param1,Param2,Param3,Param4\n" +
		"1,CHANGE5,80,0," + msch + ",5,126\n" +
		"2,CHANGE6,88,0," + msch + ",6,128\n" +
		"3,DISGUISE,80,0," + msch + ",2,0\n" +
		"4,PLAIN,89,0,0,0,0\n"
	rows, err := ReadSkills(strings.NewReader(csv))
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[int64][2]uint8{1: {80, ShapeSecond}, 2: {88, ShapeThird}, 3: {80, 0}, 4: {89, 0}} {
		if r := rows[id]; r.AIType != want[0] || r.Shape != want[1] {
			t.Errorf("row %d: type %d shape %d, want %v", id, r.AIType, r.Shape, want)
		}
	}
	old, err := ReadSkills(strings.NewReader("ID,Basic_Code,Param1\n1,A,0\n"))
	if err != nil || old[1].AIType != 0 {
		t.Fatalf("a file without AI_SkillType: %+v, %v", old, err)
	}
}
