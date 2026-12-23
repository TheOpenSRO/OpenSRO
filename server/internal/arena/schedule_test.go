package arena

import (
	"strings"
	"testing"
	"time"
)

const testSchedule = `name,from,to,interval,weekday,hour,minute,second,length
SCHEDULE_DEF_BATTLE_ARENA_MATCH_POINT,2020-01-01,2040-01-01,1,0,0,0,0,86400
SCHEDULE_DEF_BATTLE_ARENA_RANDOM_PARTICIPATION,2020-01-01,2040-01-01,1,0,9,30,0,300
SCHEDULE_DEF_BATTLE_ARENA_RANDOM,2020-01-01,2040-01-01,1,0,9,35,1,600
SCHEDULE_DEF_BATTLE_ARENA_JOB_PARTICIPATION,2020-01-01,2040-01-01,3,2,13,0,0,3000
SCHEDULE_DEF_BATTLE_ARENA_JOB,2020-01-01,2040-01-01,3,2,13,50,1,1500
SCHEDULE_DEF_SOMETHING_ELSE,2020-01-01,2040-01-01,9,0,0,0,0,0
`

func TestARoundOfTheRandomArena(t *testing.T) {
	s, err := ReadSchedule(strings.NewReader(testSchedule))
	if err != nil || s.Empty() {
		t.Fatalf("schedule %v, %v", s, err)
	}
	c := NewClock(s)
	at := map[Event]string{}
	day := time.Date(2030, 5, 7, 9, 0, 0, 0, time.Local) // a Tuesday
	for now := day; now.Before(day.Add(time.Hour)); now = now.Add(time.Second) {
		for _, h := range c.Tick(now) {
			if h.Kind != KindRandom {
				t.Fatalf("%v at %v", h, now)
			}
			at[h.Event] += now.Format("15:04:05")
			if h.Event == Go && h.Length != 300*time.Second {
				t.Errorf("the match has %v", h.Length)
			}
		}
	}
	for e, want := range map[Event]string{
		SignUpOpens: "09:30:00", SignUpReminder: "", SignUpCloses: "09:35:00", FiveMinutes: "09:35:01", OneMinute: "09:39:01",
		Go: "09:40:01", StopRevive: "09:44:36", EndPlay: "09:44:46", RoundOver: "09:45:01",
	} {
		if at[e] != want {
			t.Errorf("event %d at %q, want %q", e, at[e], want)
		}
	}
	if s.Goals(day) != GoalScore.Bit() {
		t.Errorf("goals %#x", s.Goals(day))
	}
}

func TestTheJobArenaHasItsDay(t *testing.T) {
	s, _ := ReadSchedule(strings.NewReader(testSchedule))
	noon := time.Date(2030, 5, 6, 13, 10, 0, 0, time.Local) // a Monday
	if _, ok := s.SigningUp(KindJob, noon); !ok {
		t.Error("weekday 2 is Monday")
	}
	if _, ok := s.SigningUp(KindJob, noon.AddDate(0, 0, 1)); ok {
		t.Error("open on Tuesday")
	}
	c, n := NewClock(s), 0
	for now := noon.Truncate(time.Hour); now.Before(noon.Add(39 * time.Minute)); now = now.Add(time.Second) {
		for _, h := range c.Tick(now) {
			if h.Event == SignUpReminder {
				n++
			}
		}
	}
	if n != 4 {
		t.Errorf("%d reminders in 49 minutes", n)
	}
}

func TestAServerStartedLate(t *testing.T) {
	s, _ := ReadSchedule(strings.NewReader(testSchedule))
	if h := NewClock(s).Tick(time.Date(2030, 5, 7, 9, 41, 0, 0, time.Local)); len(h) != 0 {
		t.Errorf("a match nobody was matched for: %v", h)
	}
	if h := NewClock(s).Tick(time.Date(2030, 5, 7, 9, 33, 0, 0, time.Local)); len(h) != 1 || h[0].Event != SignUpOpens {
		t.Errorf("a sign-up under way: %v", h)
	}
}

func TestBadScheduleRows(t *testing.T) {
	for _, bad := range []string{"2020-01-01,2040-01-01,3,8,1,0,0,1", "2020-01-01,2040-01-01,2,1,1,0,0,1", "x,2040-01-01,1,0,1,0,0,1", "2020-01-01,2040-01-01,1,0,a,0,0,1"} {
		if _, err := ReadSchedule(strings.NewReader("h,,,,,,,,\nSCHEDULE_DEF_BATTLE_ARENA_JOB," + bad + "\n")); err == nil {
			t.Errorf("%q was read", bad)
		}
	}
}
