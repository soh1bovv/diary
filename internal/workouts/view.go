package workouts

// Методы для шаблонов.

// TimeText — общее время, «6 ч 30 мин».
func (m MonthStats) TimeText() string { return DurationText(m.Minutes) }

// VolumeText — тоннаж, «12 450 кг».
func (m MonthStats) VolumeText() string { return VolumeText(m.VolumeG) }

// KmText — дистанция кардио, «25,4».
func (m MonthStats) KmText() string { return KmText(m.DistanceM) }

// VolumeText — тоннаж дня.
func (p Progress) VolumeText() string { return VolumeText(p.VolumeG) }

// MaxText — рекордный вес упражнения, «80 кг» или «свой вес».
func (e ExerciseSummary) MaxText() string {
	if e.MaxG == 0 {
		return "свой вес"
	}
	return KgText(e.MaxG) + " кг"
}

// KmText — дистанция кардио.
func (c Cardio) KmText() string { return KmText(c.DistanceM) }

// TimeText — время кардио.
func (c Cardio) TimeText() string { return DurationText(c.DurationMin) }

// MaxKg — рекорд для подписи графика.
func (v ExerciseView) MaxKg() string { return KgText(v.MaxG) }
