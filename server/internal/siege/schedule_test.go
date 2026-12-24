package siege

import (
	"bytes"
	"testing"
	"time"
)

func at(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", s, time.UTC)
	if err != nil {
		panic(err)
	}
	return t
}

func TestSchedulePeriods(t *testing.T) {
	s, err := ParseSchedule(DefaultTimes)
	if err != nil {
		t.Fatal(err)
	}
	for when, want := range map[string]byte{
		"2026-03-02 00:00": PeriodRequest,
		"2026-03-02 11:59": PeriodRequest,
		"2026-03-02 12:00": 0,
		"2026-03-02 13:29": 0,
		"2026-03-02 13:30": PeriodWar,
		"2026-03-02 15:29": PeriodWar,
		"2026-03-02 15:30": 0,
	} {
		if got := s.Periods(at(when)); got != want {
			t.Errorf("%s: periods %d, want %d", when, got, want)
		}
	}
	if (*Schedule)(nil).Periods(at("2026-03-02 13:30")) != 0 {
		t.Error("no schedule has a period running")
	}
}

func TestScheduleOnChosenDays(t *testing.T) {
	// 2026-03-07 is a Saturday.
	s, err := ParseSchedule("sat 0:00-12:00 13:30-15:30")
	if err != nil {
		t.Fatal(err)
	}
	for now, want := range map[string][2]string{
		"2026-03-02 14:00": {"2026-02-28 13:30", "2026-03-07 13:30"},
		"2026-03-07 14:00": {"2026-02-28 13:30", "2026-03-07 13:30"},
		"2026-03-07 15:30": {"2026-03-07 13:30", "2026-03-14 13:30"},
	} {
		if got := s.LastWar(at(now)).Start; !got.Equal(at(want[0])) {
			t.Errorf("%s: last war %v, want %s", now, got, want[0])
		}
		if got := s.War(at(now)).Start; !got.Equal(at(want[1])) {
			t.Errorf("%s: war %v, want %s", now, got, want[1])
		}
	}
	if p := s.Periods(at("2026-03-06 14:00")); p != 0 {
		t.Errorf("Friday has periods %d", p)
	}
}

func TestSignedUpFor(t *testing.T) {
	s, _ := ParseSchedule("sat 9:00-12:00 13:30-15:30")
	for now, want := range map[string]bool{
		"2026-03-07 08:59": false, "2026-03-07 09:00": true, "2026-03-07 15:29": true,
		"2026-03-07 15:30": false, "2026-03-09 10:00": false,
	} {
		if got := s.SignedUpFor(at(now)); got != want {
			t.Errorf("%s: %v, want %v", now, got, want)
		}
	}
}

func TestParseScheduleRefusals(t *testing.T) {
	for _, s := range []string{"13:30-15:30", "0:00-12:00 11:00-13:00", "12:00-0:00 13:30-15:30", "someday 0:00-1:00 2:00-3:00", "0:00 1:00-2:00", "a b c d"} {
		if _, err := ParseSchedule(s); err == nil {
			t.Errorf("%q was accepted", s)
		}
	}
	for _, s := range []string{"", "off"} {
		if got, err := ParseSchedule(s); got != nil || err != nil {
			t.Errorf("%q: %v, %v", s, got, err)
		}
	}
}

func TestScheduleAnswers(t *testing.T) {
	s, _ := ParseSchedule(DefaultTimes)
	now := at("2026-03-02 14:00") // a Monday, mid-war
	if got, want := s.EncodeTimetable(now, true), []byte{5, 1, 3, 1, 0, 13, 30, 3, 2, 1, 13, 30, 1}; !bytes.Equal(got, want) {
		t.Errorf("timetable % x, want % x", got, want)
	}
	dates := []byte{6, 1, 3, 2, 13, 30, 3, 2, 15, 30, 3, 3, 0, 0, 3, 3, 12, 0}
	if got := s.EncodeRequestInfo(now, nil); !bytes.Equal(got, append(append([]byte{}, dates...), 0)) {
		t.Errorf("sign-up info % x", got)
	}
	if got := s.EncodeRequestInfo(now, &Request{Fortress: 3, AsUnion: true}); !bytes.Equal(got, append(append([]byte{}, dates...), 1, 3, 0, 0, 0, 1)) {
		t.Errorf("signed-up info % x", got)
	}
}
