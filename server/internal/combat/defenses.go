package combat

// Mitigation holds one damage school's flat defense and percentage.
// Keep both in floating point through skill scaling and the low-damage roll.
type Mitigation struct {
	Flat, Percent float64
}

// Defenses holds the four independent values published by a creature.
// GObjMob_PublishStats (0x4c3730) writes columns 71..74 to params 5..8.
// Formula_MitigatePhysicalDamage (0x40e450) reads 5 and 7, the magical
// formula (0x40e830) reads 6 and 8. Neither substitutes the creature level.
type Defenses struct {
	Physical, Magical Mitigation
}

func (d Defenses) For(magical bool) Mitigation {
	if magical {
		return d.Magical
	}
	return d.Physical
}

// Only a spawn without a character row uses the old shared defense.
// An authored zero in any column is a valid value.
func (s Species) defenses(flat int) Defenses {
	if s.Defenses != nil {
		return *s.Defenses
	}
	legacy := Mitigation{Flat: float64(flat), Percent: float64(s.Level)}
	return Defenses{Physical: legacy, Magical: legacy}
}
