package views

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"lilt/internal/domain"
	"lilt/internal/speech"
)

func TestStartupKeepsLastScreenWhenStreakLost(t *testing.T) {
	now := time.Now()
	prog := domain.NewProgress(now)
	prog.Settings.LastScreen = "listening"
	prog.Streak = 4
	prog.BestStreak = 4
	prog.LastDay = domain.DayKey(now.AddDate(0, 0, -2))
	sp := speech.New()
	sp.SetMuted(true)
	path := filepath.Join(t.TempDir(), "progress.json")
	a := New(prog, path, nil, sp)
	if a.screen != ScreenListening {
		t.Fatalf("startup screen = %v, want listening", a.screen)
	}
	if prog.Settings.LastScreen != "listening" {
		t.Fatalf("LastScreen = %q, want listening", prog.Settings.LastScreen)
	}
	if a.flameLost != 4 {
		t.Fatalf("flameLost = %d, want 4", a.flameLost)
	}
}

func TestImportMissingFileKeepsProgress(t *testing.T) {
	a, _ := newTestApp(t)
	a.Prog.XP = 123
	a.takeData(dataResult{kind: dataImport, path: filepath.Join(t.TempDir(), "missing.json")})
	if a.Prog.XP != 123 {
		t.Fatalf("xp = %d after importing a missing file, want 123", a.Prog.XP)
	}
	if !strings.Contains(a.note, "不存在") {
		t.Fatalf("note = %q, want a missing-file message", a.note)
	}
}
