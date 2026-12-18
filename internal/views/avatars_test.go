package views

import (
	"testing"
	"time"

	"lilt/internal/design"
)

// The picker holds two clearly different families: 39 Doodle portraits
// (the original twenty plus nineteen more) and 40 Ink portraits, twenty of
// each gender in the Ink set. Every key resolves and every old key survives.
func TestAvatarCatalogue(t *testing.T) {
	if len(doodleAvatars) != 39 || len(inkAvatars) != 40 || len(avatarOptions) != 79 {
		t.Fatalf("families are %d doodle + %d ink = %d, want 39 + 40 = 79",
			len(doodleAvatars), len(inkAvatars), len(avatarOptions))
	}
	m, f := map[string]int{}, map[string]int{}
	files := map[string]bool{}
	for _, o := range avatarOptions {
		if o.Key == "" || o.Name == "" || o.File == "" {
			t.Fatalf("incomplete avatar option %+v", o)
		}
		if _, dup := avatarIndex[o.Key]; !dup {
			t.Fatalf("key %q is missing from the index", o.Key)
		}
		if files[o.Style+"/"+o.File] {
			t.Fatalf("duplicate portrait file %s/%s", o.Style, o.File)
		}
		files[o.Style+"/"+o.File] = true
		switch o.Gender {
		case genderMale:
			m[o.Style]++
		case genderFemale:
			f[o.Style]++
		default:
			t.Fatalf("%s has unknown gender %q", o.Key, o.Gender)
		}
		if svg := avatarByKey(o.Key); svg == nil {
			t.Fatalf("portrait %s (%s) did not load", o.Key, o.File)
		}
	}
	if m[styleDoodle] != 18 || f[styleDoodle] != 21 {
		t.Fatalf("doodle genders are %d male / %d female, want 18 / 21", m[styleDoodle], f[styleDoodle])
	}
	if m[styleInk] != 20 || f[styleInk] != 20 {
		t.Fatalf("ink genders are %d male / %d female, want 20 / 20", m[styleInk], f[styleInk])
	}
	// Every portrait saved by 0.1.79 and earlier must still resolve.
	for _, old := range []string{"alex", "amir", "anas", "aria", "avery", "chris", "cleo",
		"ellis", "harper", "jordan", "kai", "leo", "max", "maya", "nora", "oliver",
		"sam", "sara", "sasha", "skyler"} {
		if o, ok := avatarIndex[old]; !ok || o.Style != styleDoodle {
			t.Fatalf("legacy key %q no longer opens a doodle portrait", old)
		}
	}
	if avatarByKey("not-a-portrait") != nil {
		t.Fatal("unknown key returned a portrait instead of the monogram")
	}
	trimAvatarCache("")
}

// The switcher's four faces are Doodle portraits kept out of the picker, so
// no app icon is also one of the learner's choices.
func TestAppIconsAreDistinctDoodleFaces(t *testing.T) {
	chosen := map[string]bool{}
	for _, src := range [][2]string{{"learn", "doodle-adalee-m"}, {"listen", "doodle-sasha-m"},
		{"type", "doodle-max-m"}, {"read", "doodle-nora-m"}} {
		if avatarIndex[src[1]].Key == src[1] {
			t.Fatalf("%s uses %s, which is also offered as an avatar", src[0], src[1])
		}
		if svg := appIcon(src[0]); svg == nil {
			t.Fatalf("app icon %q did not load", src[0])
		}
		chosen[src[0]] = true
	}
	if len(chosen) != 4 {
		t.Fatalf("loaded %d app icons, want 4", len(chosen))
	}
	// The four switcher portraits are not byte-identical to any avatar file.
	for name := range chosen {
		icon, err := appIconFS.ReadFile("appicons/" + name + ".svg")
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		for _, o := range avatarOptions {
			fs := doodleAvatarFS
			path := "avatars/" + o.File
			if o.Style == styleInk {
				fs, path = inkAvatarFS, "inkavatars/"+o.File
			}
			if b, err := fs.ReadFile(path); err == nil && string(b) == string(icon) {
				t.Fatalf("app icon %s duplicates avatar %s", name, o.Key)
			}
		}
	}
}

// Tapping the portrait on 我的 opens the chooser, with no extra tag or hint.
// Doodle is the first tab, Ink the second with its own forty faces, and
// picking a face closes the panel and saves it immediately.
func TestAvatarPickerFlows(t *testing.T) {
	a, tt := newTestApp(t)
	a.screen = ScreenProfile
	tt.Frame()
	if tt.HasText("点头像换头像") {
		t.Fatal("the avatar hint should not be shown")
	}
	if tt.HasText("换头像") {
		t.Fatal("the old 换头像 tag should be gone")
	}
	if err := tt.Click("我的头像"); err != nil {
		t.Fatalf("click the profile portrait: %v", err)
	}
	tt.Frame()
	if !a.avatarPickOpen {
		t.Fatal("tapping the portrait did not open the chooser")
	}
	if a.avatarPickTab != 0 {
		t.Fatalf("chooser opened on tab %d, want Doodle first", a.avatarPickTab)
	}
	for _, want := range []string{"Doodle", "Ink", "Doodle · 39", "全部", "♂", "♀", "收起"} {
		if !tt.HasText(want) {
			t.Fatalf("chooser missing %q; texts=%v", want, tt.Texts())
		}
	}
	if tt.HasText("选择头像") {
		t.Fatal("the chooser title should not be shown")
	}
	// The panel unfolds on a transition, so it is tapped after it has
	// settled on screen.
	shown := func() {
		tt.Advance(380 * time.Millisecond)
		tt.Frame()
	}
	// Pick the first Taylor in the Doodle tab (the masculine cut). The tap
	// starts a short loading ring before the portrait lands and the
	// chooser retreats.
	settle := func() {
		tt.Advance(avatarPickLoad + design.SheetExit + 40*time.Millisecond)
		tt.Frame()
	}
	shown()
	if err := tt.Click("Taylor"); err != nil {
		t.Fatalf("click a doodle portrait: %v", err)
	}
	tt.Frame()
	if !a.avatarPickLoading || a.Prog.Settings.Avatar == "doodle-taylor-m" {
		t.Fatal("the tapped portrait did not show its loading ring first")
	}
	settle()
	if a.Prog.Settings.Avatar != "doodle-taylor-m" {
		t.Fatalf("picked %q, want doodle-taylor-m", a.Prog.Settings.Avatar)
	}
	if a.avatarPickOpen {
		t.Fatal("choosing a portrait left the chooser open")
	}
	// Reopen, switch to Ink, filter to ♀, and pick a face: the male cut of
	// the same name must not be reachable through the female filter.
	if err := tt.Click("我的头像"); err != nil {
		t.Fatalf("reopen chooser: %v", err)
	}
	tt.Frame()
	shown()
	if err := tt.Click("Ink"); err != nil {
		t.Fatalf("click Ink tab: %v", err)
	}
	tt.Frame()
	if a.avatarPickTab != 1 {
		t.Fatal("clicking Ink did not switch tab")
	}
	if !tt.HasText("墨线肖像") {
		t.Fatalf("Ink tab description missing; texts=%v", tt.Texts())
	}
	if err := tt.Click("♀"); err != nil {
		t.Fatalf("click ♀ filter: %v", err)
	}
	tt.Frame()
	if a.avatarPickSex != avatarSexFemale {
		t.Fatalf("gender filter is %d, want female", a.avatarPickSex)
	}
	if err := tt.Click("Taylor"); err != nil {
		t.Fatalf("click an ink portrait: %v", err)
	}
	tt.Frame()
	if !a.avatarPickLoading {
		t.Fatal("clicking an ink portrait did not start its loading ring")
	}
	settle()
	if a.Prog.Settings.Avatar != "ink-taylor-f" {
		t.Fatalf("picked %q from the ♀ ink filter, want ink-taylor-f", a.Prog.Settings.Avatar)
	}
	if a.avatarPickOpen || a.avatarPickTab != 0 || a.avatarPickSex != avatarSexAll {
		t.Fatal("choosing a portrait did not reset and close the chooser")
	}

	// Closing via 收起 must not change the saved portrait.
	before := a.Prog.Settings.Avatar
	if err := tt.Click("我的头像"); err != nil {
		t.Fatalf("reopen chooser: %v", err)
	}
	tt.Frame()
	shown()
	if err := tt.Click("收起"); err != nil {
		t.Fatalf("click 收起: %v", err)
	}
	tt.Frame()
	// The panel stops being built at once; its exit is a compositor copy,
	// so no frame rebuilds the page while it lifts away.
	if a.avatarPickOpen || a.Prog.Settings.Avatar != before {
		t.Fatal("收起 did not close the chooser cleanly")
	}
	tt.Advance(260*time.Millisecond + 30*time.Millisecond)
	tt.Frame()
	if a.avatarPickOpen {
		t.Fatal("收起 reopened the chooser")
	}
	if tt.HasText("收起") {
		t.Fatal("the chooser was still on the page after 收起")
	}
	if a.Prog.Settings.Avatar != before {
		t.Fatal("收起 changed the saved portrait")
	}

	// The monogram remains selectable in the Doodle tab.
	if err := tt.Click("我的头像"); err != nil {
		t.Fatalf("reopen chooser: %v", err)
	}
	tt.Frame()
	shown()
	if err := tt.Click("默认字母"); err != nil {
		t.Fatalf("click default tile: %v", err)
	}
	tt.Frame()
	settle()
	if a.Prog.Settings.Avatar != "" {
		t.Fatalf("default tile set avatar %q, want empty", a.Prog.Settings.Avatar)
	}
	// A saved key from before this update still renders on the card and bar.
	a.Prog.Settings.Avatar = "alex"
	tt.Frame()
	if a.avatarFor() == nil || a.Prog.Settings.Avatar != "alex" {
		t.Fatal("legacy portrait key did not render")
	}
}

// On 收起 the rows under the chooser must ride up with it. Before the fix
// they snapped to their resting place on the very first frame, while the
// panel's exit copy was still fading — the two came apart and read as a
// stutter. Now the rows carry avatarFollow, so their y moves through
// intermediate positions and only settles once the panel has collapsed.
func TestAvatarCloseRowsRideUp(t *testing.T) {
	design.SetStill(false)
	defer design.SetStill(true)
	a, tt := newTestApp(t)
	a.screen = ScreenProfile
	tt.Frame()
	if err := tt.Click("我的头像"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(avatarPanelOpen + 40*time.Millisecond)
	tt.Frame()
	open, ok := tt.Find("认识的词")
	if !ok {
		t.Fatal("the figure row is not on the open page")
	}

	if err := tt.Click("收起"); err != nil {
		t.Fatal(err)
	}
	// One short step in: the row has moved up but is not yet home.
	tt.Advance(40 * time.Millisecond)
	tt.Frame()
	mid, ok := tt.Find("认识的词")
	if !ok {
		t.Fatal("the figure row vanished during the close")
	}
	if !(mid.Y < open.Y && mid.Y > open.Y-400) {
		t.Fatalf("row did not glide up with the panel: open=%v, step=%v", open.Y, mid.Y)
	}

	// Several steps later it is still moving, not parked at the final spot.
	tt.Advance(60 * time.Millisecond)
	tt.Frame()
	later, _ := tt.Find("认识的词")
	if !(later.Y < mid.Y) {
		t.Fatalf("row stopped moving before the panel finished: step=%v, later=%v", mid.Y, later.Y)
	}

	tt.Advance(avatarPanelClose + 120*time.Millisecond)
	tt.Frame()
	settled, ok := tt.Find("认识的词")
	if !ok {
		t.Fatal("the figure row is not on the resting page")
	}
	if settled.Y >= later.Y {
		t.Fatalf("row did not finish rising: later=%v, settled=%v", later.Y, settled.Y)
	}
	if a.avatarPickOpen || tt.HasText("收起") {
		t.Fatal("chooser did not close")
	}
}

// With reduced motion the rows jump straight to rest: no compositor copy
// and no position glide, matching the rest of the app's Still behaviour.
func TestAvatarCloseStillHasNoGlide(t *testing.T) {
	design.SetStill(true)
	defer design.SetStill(false)
	a, tt := newTestApp(t)
	a.screen = ScreenProfile
	tt.Frame()
	if err := tt.Click("我的头像"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	open, _ := tt.Find("认识的词")
	if err := tt.Click("收起"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	just, _ := tt.Find("认识的词")
	// It jumps straight to rest on the first frame, with no in-between.
	if just.Y == open.Y {
		t.Fatalf("Still mode kept the row at the open spot: %v", open.Y)
	}
	tt.Advance(avatarPanelClose + 120*time.Millisecond)
	tt.Frame()
	later, _ := tt.Find("认识的词")
	if later.Y != just.Y {
		t.Fatalf("Still mode glided the row: after=%v, later=%v", just.Y, later.Y)
	}
}
