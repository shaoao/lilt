package domain

import (
	"fmt"
	"time"
)

// A learner's rank, and what they have earned along the way.
//
// The numbers here are the whole game layer: nothing is spent, nothing is
// lost, and nothing is bought. A rank only ever says how far along the road
// someone is, which is the one thing a learning app can honestly reward.

// LevelForXP splits experience into a rank and the progress through it.
// Each rank costs a little more than the last, so the first one arrives in a
// couple of lessons and the twentieth takes a season: a curve that is flat
// at the start is a curve nobody is standing on.
func LevelForXP(xp int) (level, into, need int) {
	if xp < 0 {
		xp = 0
	}
	level, into = 1, xp
	for level < 99 {
		need = 60 + 40*(level-1)
		if into < need {
			return level, into, need
		}
		into -= need
		level++
	}
	return level, 0, 60 + 40*(level-1)
}

// LevelName is what a rank is called, in the order one earns them.
func LevelName(level int) string {
	switch {
	case level >= 20:
		return "炉火纯青"
	case level >= 15:
		return "出口成章"
	case level >= 10:
		return "应对自如"
	case level >= 6:
		return "渐入佳境"
	case level >= 3:
		return "初上路"
	default:
		return "刚起步"
	}
}

// GoalXP is how much experience a day is aiming for.
func (p *Progress) GoalXP() int {
	if p.Settings.Goal <= 0 {
		return DefaultSettings().Goal
	}
	return p.Settings.Goal
}

// TodayXP is what today has earned so far.
func (p *Progress) TodayXP(now time.Time) int {
	if p.Days == nil {
		return 0
	}
	return p.Days[DayKey(now)].XP
}

// PerfectCount is how many lessons have been run without a mistake.
func (p *Progress) PerfectCount() int {
	n := 0
	for _, l := range p.Lessons {
		if l.Perfect {
			n++
		}
	}
	return n
}

// Achievement is one thing worth earning, with how far along it is. The
// progress matters more than the badge: a locked row that says 320 of 500
// words is an invitation, and a locked row that says nothing is a wall.
type Achievement struct {
	ID    string
	Title string
	Hint  string
	At    int
	Of    int
}

// Have reports whether the badge is earned.
func (a Achievement) Have() bool { return a.At >= a.Of && a.Of > 0 }

// Fraction is how far along the badge is, from 0 to 1.
func (a Achievement) Fraction() float32 {
	if a.Of <= 0 {
		return 0
	}
	return min(1, float32(a.At)/float32(a.Of))
}

// Achievements lists every badge in the order they come up, which is also the
// order of how soon a learner meets them.
func (p *Progress) Achievements(now time.Time) []Achievement {
	level, _, _ := LevelForXP(p.XP)
	best := 0
	for _, d := range p.Days {
		if d.XP > best {
			best = d.XP
		}
	}
	// The profile asks for this list on every frame; read each count once
	// instead of walking the lesson table three times for the same number.
	done := p.DoneCount()
	perfect := p.PerfectCount()
	known := p.KnownCount()
	return []Achievement{
		{ID: "first", Title: "第一课", Hint: "学完第一课", At: done, Of: 1},
		{ID: "ten", Title: "十课", Hint: "学完十课", At: done, Of: 10},
		{ID: "fifty", Title: "五十课", Hint: "学完五十课", At: done, Of: 50},
		{ID: "streak3", Title: "三日不断", Hint: "连续学三天", At: p.BestStreak, Of: 3},
		{ID: "streak7", Title: "一周不断", Hint: "连续学七天", At: p.BestStreak, Of: 7},
		{ID: "streak30", Title: "一月不断", Hint: "连续学三十天", At: p.BestStreak, Of: 30},
		{ID: "words50", Title: "五十个词", Hint: "认识五十个词", At: known, Of: 50},
		{ID: "words500", Title: "五百个词", Hint: "认识五百个词", At: known, Of: 500},
		{ID: "perfect5", Title: "五次全对", Hint: "五课没有错一次", At: perfect, Of: 5},
		{ID: "day100", Title: "一天一百", Hint: "一天挣到一百经验", At: best, Of: 100},
		{ID: "reviews200", Title: "答题二百", Hint: "累计答题二百次", At: p.TotalReviews(), Of: 200},
		{ID: "level5", Title: "五级", Hint: "升到第五级", At: level, Of: 5},
	}
}

// Earned is how many badges are done, for the profile's one-line summary.
func (p *Progress) Earned(now time.Time) (have, of int) {
	for _, a := range p.Achievements(now) {
		if a.Have() {
			have++
		}
	}
	return have, len(p.Achievements(now))
}

// GoalLine says how today is going, in the one sentence a learner reads
// before deciding whether to keep going.
func (p *Progress) GoalLine(now time.Time) string {
	got, goal := p.TodayXP(now), p.GoalXP()
	switch {
	case got >= goal:
		return fmt.Sprintf("今天的目标已经完成 · %d/%d", got, goal)
	default:
		return fmt.Sprintf("离今天的目标还差 %d 经验 · %d/%d", goal-got, got, goal)
	}
}

// StreakGoal is one rung of the streak ladder: a number of days and the name
// that rung carries.
//
// The ladder exists because "keep going" is not a goal. A number of days is.
// The names are deliberately plain — a learner should feel that the tenth day
// meant something, not that they collected a toy.
type StreakGoal struct {
	Days int
	Name string
}

// StreakGoals is the ladder, shortest first.
var StreakGoals = []StreakGoal{
	{7, "小试牛刀"},
	{14, "一展锋芒"},
	{30, "长风破浪"},
	{50, "势不可挡"},
}

// StreakLadder says where a learner stands on it: the next rung (zero days
// when the ladder is done) and which rungs are already behind them.
func StreakLadder(streak int) (next StreakGoal, left int, done int) {
	done = 0
	for _, g := range StreakGoals {
		if streak >= g.Days {
			done++
		}
	}
	if done < len(StreakGoals) {
		next = StreakGoals[done]
		left = next.Days - streak
	}
	return next, left, done
}
