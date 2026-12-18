package buff

// Sight is a snapshot of the current hide, dtt and dttp effects. READ
// FUN_0059e130 tests the subject's reveal mark, then the viewer's personal
// detection. A shared bit and sufficient rank are both required. READ
// ApplySkillParamsToChar only sets the mark for a cast on somebody else.
type Sight struct {
	Hide, Rank         uint32
	Detect, DetectRank uint32
	Reveal, RevealRank uint32
	// Noise and Harmony only affect an idle monster's scan.
	CalmMask, CalmLevel uint32
}

func (s Sight) BodyMode() byte {
	switch s.Hide {
	case 1:
		return 6
	case 2:
		return 7
	}
	return 0
}

// Sight is read from inside player view locks and on every monster scan.
func (b *Books) Sight(id int64) Sight {
	if v, ok := b.sight.Load(id); ok {
		return v.(Sight)
	}
	return Sight{}
}

func (b *Books) CanSee(viewer, target int64) bool {
	if viewer == target {
		return true
	}
	t := b.Sight(target)
	if t.Hide == 0 || t.Hide&t.Reveal != 0 && t.Rank <= t.RevealRank {
		return true
	}
	v := b.Sight(viewer)
	return t.Hide&v.Detect != 0 && t.Rank <= v.DetectRank
}

func (b *Books) refreshSightLocked(id int64, bk *book) {
	var s Sight
	if bk != nil {
		for _, r := range bk.records {
			// READ 0x4ab240 merges active pola records, using the
			// union of ranks and the highest of their level limits.
			s.CalmMask |= r.Sight.CalmMask
			s.CalmLevel = max(s.CalmLevel, r.Sight.CalmLevel)
			if r.Sight.Hide != 0 {
				s.Hide, s.Rank = r.Sight.Hide, r.Sight.Rank
			}
			if r.Sight.Detect != 0 {
				s.Detect, s.DetectRank = r.Sight.Detect, r.Sight.DetectRank
			}
			if r.HasDttp && !r.SelfCast() {
				s.Reveal, s.RevealRank = r.Dttp0, r.Dttp1
			}
		}
	}
	if s == (Sight{}) {
		b.sight.Delete(id)
	} else {
		b.sight.Store(id, s)
	}
}

// A party member's invisibility must also end on their own hit or action,
// even though their record was started by another character.
func (b *Books) EndHide(id int64, mask uint8) ([]Record, Speed) {
	return b.endWhere(id, func(r Record) bool {
		return r.Sight.Hide != 0 && r.SkcEnd&mask != 0
	})
}
