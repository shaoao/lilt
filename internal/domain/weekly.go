package domain

import (
	"math"
	"time"
)

// A weekly report gathers one Monday-to-Sunday week from every part of the
// record — lessons, reviews, typing, listening and lookups — and sets it
// beside the week before, so the page can say what changed rather than only
// what happened. The week being lived is included as far as today: a report
// opened on Sunday closes the week, and one opened earlier is a draft of the
// same shape rather than an empty page.

// WeekDay is one column of a week: the calendar day and what was done on it.
type WeekDay struct {
	Day            time.Time
	XP             int
	Reviews        int
	New            int
	Correct        int
	Lessons        int
	TypingRuns     int
	TypingChars    int
	TypingSeconds  float64
	StudySeconds   int64
	ListenSeconds  int64
	ReadingSeconds int64
	CourseSeconds  int64
	Lookups        int
	Active         bool
	Future         bool
}

// WeekReport is one week's summary with the week before beside it.
type WeekReport struct {
	Start, End time.Time
	Today      time.Time
	// Through is the last moment the report counts: today, or the week's end.
	Through time.Time
	Days    [7]WeekDay

	XP             int
	Reviews        int
	New            int
	Correct        int
	Lessons        int
	TypingRuns     int
	TypingChars    int
	TypingSeconds  float64
	StudySeconds   int64
	ListenSeconds  int64
	ReadingSeconds int64
	CourseSeconds  int64
	Lookups        int
	ActiveDays     int
	BestDay        time.Time
	BestDayXP      int
	BestWPM        float64
	TypingAccuracy float64
	Accuracy       float32

	PrevXP             int
	PrevReviews        int
	PrevNew            int
	PrevCorrect        int
	PrevLessons        int
	PrevTypingRuns     int
	PrevTypingChars    int
	PrevTypingSeconds  float64
	PrevStudySeconds   int64
	PrevListenSeconds  int64
	PrevReadingSeconds int64
	PrevCourseSeconds  int64
	PrevLookups        int
	PrevActiveDays     int
	PrevBestWPM        float64
	PrevTypingAccuracy float64
	PrevAccuracy       float32

	// The record as it stands now, for the page's closing note.
	Known           int
	Due             int
	Streak          int
	BestStreak      int
	Level           int
	Into, Need      int
	Achievements    int
	AchievementsAll int
	Retention       float32
	Solid           int
	Slipping        int
	AtRisk          int
	WeakWords       []TypingWeak
	Weakest         []string
	IsSunday        bool
}

// WeekMonday returns the Monday of the week a moment belongs to, at
// midnight in its own time zone. Sunday closes the week, as a calendar does.
func WeekMonday(t time.Time) time.Time {
	wd := int(t.Weekday())
	if wd == 0 {
		wd = 7
	}
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
	return day.AddDate(0, 0, -(wd - 1))
}

// WeekReport summarizes the week containing now and the week before it.
func (p *Progress) WeekReport(now time.Time) WeekReport {
	start := WeekMonday(now)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	return p.weekReport(now, start, today)
}

// WeekReportFor summarizes the week starting at a given Monday. A future
// week is empty rather than imaginary.
func (p *Progress) WeekReportFor(now, start time.Time) WeekReport {
	wd := int(start.Weekday())
	if wd == 0 {
		wd = 7
	}
	monday := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, start.Location()).
		AddDate(0, 0, -(wd - 1))
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	return p.weekReport(now, monday, today)
}

func (p *Progress) weekReport(now, monday, today time.Time) WeekReport {
	r := WeekReport{
		Start:    monday,
		End:      monday.AddDate(0, 0, 6),
		Today:    today,
		IsSunday: now.Weekday() == time.Sunday,
	}
	prevMonday := monday.AddDate(0, 0, -7)

	// Typing runs are keyed by their own time, so a day's typing is read
	// from the runs themselves: records written before days carried typing
	// still report it, and the two can never disagree.
	typingByDay := map[string]struct {
		runs, chars int
		secs        float64
		bestWPM     float64
		accSum      float64
		accN        int
	}{}
	for _, run := range p.Typing.Runs {
		at := time.Unix(run.At, 0).In(now.Location())
		k := DayKey(at)
		v := typingByDay[k]
		v.runs++
		v.chars += run.Chars
		v.secs += run.Seconds
		if run.WPM > v.bestWPM {
			v.bestWPM = run.WPM
		}
		if run.Seconds > 0 || run.Chars > 0 {
			v.accSum += run.Accuracy
			v.accN++
		}
		typingByDay[k] = v
	}

	fill := func(day time.Time, prev bool) WeekDay {
		st := p.Days[DayKey(day)]
		wd := WeekDay{
			Day:            day,
			XP:             st.XP,
			Reviews:        st.Reviews,
			New:            st.New,
			Correct:        st.Correct,
			Lessons:        st.Lessons,
			TypingRuns:     st.TypingRuns,
			TypingChars:    st.TypingChars,
			TypingSeconds:  st.TypingSeconds,
			StudySeconds:   st.StudySeconds,
			ListenSeconds:  st.ListenSeconds,
			ReadingSeconds: st.ReadingSeconds,
			CourseSeconds:  st.CourseSeconds,
			Lookups:        st.Lookups,
		}
		if t, ok := typingByDay[DayKey(day)]; ok {
			wd.TypingRuns = max(wd.TypingRuns, t.runs)
			wd.TypingChars = max(wd.TypingChars, t.chars)
			wd.TypingSeconds = math.Max(wd.TypingSeconds, t.secs)
		}
		if !prev && day.After(today) {
			wd.Future = true
			return wd
		}
		wd.Active = wd.XP > 0 || wd.Reviews > 0 || wd.New > 0 || wd.Lessons > 0 ||
			wd.TypingRuns > 0 || wd.Lookups > 0 || wd.StudySeconds > 0 ||
			wd.ListenSeconds > 0 || wd.ReadingSeconds > 0 || wd.CourseSeconds > 0
		return wd
	}

	for i := 0; i < 7; i++ {
		d := fill(monday.AddDate(0, 0, i), false)
		r.Days[i] = d
		r.XP += d.XP
		r.Reviews += d.Reviews
		r.New += d.New
		r.Correct += d.Correct
		r.Lessons += d.Lessons
		r.TypingRuns += d.TypingRuns
		r.TypingChars += d.TypingChars
		r.TypingSeconds += d.TypingSeconds
		r.StudySeconds += d.StudySeconds
		r.ListenSeconds += d.ListenSeconds
		r.ReadingSeconds += d.ReadingSeconds
		r.CourseSeconds += d.CourseSeconds
		r.Lookups += d.Lookups
		if d.Active {
			r.ActiveDays++
			if d.XP > r.BestDayXP {
				r.BestDayXP, r.BestDay = d.XP, d.Day
			}
			if d.XP == 0 && r.BestDay.IsZero() {
				r.BestDay = d.Day
			}
		}
		if t, ok := typingByDay[DayKey(d.Day)]; ok {
			if t.bestWPM > r.BestWPM {
				r.BestWPM = t.bestWPM
			}
		}
		pd := fill(prevMonday.AddDate(0, 0, i), true)
		r.PrevXP += pd.XP
		r.PrevReviews += pd.Reviews
		r.PrevNew += pd.New
		r.PrevCorrect += pd.Correct
		r.PrevLessons += pd.Lessons
		r.PrevTypingRuns += pd.TypingRuns
		r.PrevTypingChars += pd.TypingChars
		r.PrevTypingSeconds += pd.TypingSeconds
		r.PrevStudySeconds += pd.StudySeconds
		r.PrevListenSeconds += pd.ListenSeconds
		r.PrevReadingSeconds += pd.ReadingSeconds
		r.PrevCourseSeconds += pd.CourseSeconds
		r.PrevLookups += pd.Lookups
		if pd.Active {
			r.PrevActiveDays++
		}
		if t, ok := typingByDay[DayKey(pd.Day)]; ok && t.bestWPM > r.PrevBestWPM {
			r.PrevBestWPM = t.bestWPM
		}
	}
	if r.Reviews > 0 {
		r.Accuracy = float32(r.Correct) / float32(r.Reviews)
	}
	if r.PrevReviews > 0 {
		r.PrevAccuracy = float32(r.PrevCorrect) / float32(r.PrevReviews)
	}
	// Typing accuracy is the mean of the week's runs, not a ratio of
	// characters: a run is one sitting, and a long clean run should not
	// drown out three short careful ones.
	n, sum := 0, 0.0
	for i := 0; i < 7; i++ {
		if t, ok := typingByDay[DayKey(monday.AddDate(0, 0, i))]; ok && t.accN > 0 {
			sum += t.accSum
			n += t.accN
		}
	}
	if n > 0 {
		r.TypingAccuracy = sum / float64(n)
	}
	pn, psum := 0, 0.0
	for i := -7; i < 0; i++ {
		if t, ok := typingByDay[DayKey(monday.AddDate(0, 0, i))]; ok && t.accN > 0 {
			psum += t.accSum
			pn += t.accN
		}
	}
	if pn > 0 {
		r.PrevTypingAccuracy = psum / float64(pn)
	}

	switch {
	case today.Before(r.Start):
		r.Through = r.Start
	case today.After(r.End):
		r.Through = r.End
	default:
		r.Through = today
	}

	r.Known = p.KnownCount()
	r.Due = p.DueCount(now)
	r.Streak = p.Streak
	r.BestStreak = p.BestStreak
	r.Level, r.Into, r.Need = LevelForXP(p.XP)
	r.Achievements, r.AchievementsAll = p.Earned(now)
	r.Retention = p.AverageRetrievability(now)
	b := p.RetentionBuckets(now)
	r.Solid, r.Slipping, r.AtRisk = b[0], b[1], b[2]
	r.WeakWords = p.TypingWeakWords(3)
	r.Weakest = p.DueIDs(now, 5)
	return r
}

// RecordLookup counts one lookup in a day's record. It is a count for the
// weekly report, not an answer: it never touches the memory schedule or the
// streak.
func (p *Progress) RecordLookup(now time.Time) {
	day := DayKey(now)
	d := p.Days[day]
	d.Lookups++
	p.Days[day] = d
	p.touch()
}
