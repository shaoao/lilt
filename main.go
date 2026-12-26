// Lilt is a small, quiet app for learning English by ear and by hand.
//
// It draws itself with MyGo on the GPU in pure Go: no web page, no web
// view, no JavaScript. The window, the type, the springs and the ink are
// all Go, and the vocabulary, the schedule and the record are plain Go
// values written to one file.
package main

import (
	_ "embed"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	rdebug "runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"lilt/internal/cache"
	"lilt/internal/design"
	"lilt/internal/domain"
	"lilt/internal/listening"
	"lilt/internal/sfx"
	"lilt/internal/speech"
	"lilt/internal/speecher"
	"lilt/internal/views"
)

// logoPNG is the app mark shown in the Dock when Lilt runs outside a
// bundle; the .app carries the same artwork as Lilt.icns.
//
//go:embed assets/logo-512.png
var logoPNG []byte

// Memory discipline: Lilt is a quiet study app, so its heap is kept small
// between pages rather than left to drift up to twice what the last page
// touched. The limit is the ceiling Go's collector works under, the percent
// leaves ordinary frames room to allocate without collecting every frame,
// and the idle housekeeper below returns what a page leaves behind.
const (
	gcPercent   = 100
	memoryLimit = 64 << 20
	// housekeepEvery is how often the idle housekeeper looks; idleAfter is
	// how still the window must have been for it to hand pages back.
	housekeepEvery = 2 * time.Second
	idleAfter      = 1500 * time.Millisecond
)

func main() {
	rdebug.SetGCPercent(gcPercent)
	rdebug.SetMemoryLimit(memoryLimit)
	mygo.App.SetName("Lilt")

	// The shelf reads two folders: the books compiled into the program and
	// the learner's own. The second one is created on first run so the
	// folder exists to be found, rather than being a path only the source
	// code mentions.
	bookDir := booksPath()
	if bookDir != "" {
		if err := os.MkdirAll(bookDir, 0o755); err != nil {
			log.Printf("lilt: no book folder: %v", err)
			bookDir = ""
		}
	}
	// The online shelf keeps a book it has opened here, so a book studied
	// from the network is on the shelf next launch without being downloaded.
	onlineDir := onlinePath()
	if onlineDir != "" {
		if err := os.MkdirAll(onlineDir, 0o755); err != nil {
			log.Printf("lilt: no online cache: %v", err)
			onlineDir = ""
		}
	}
	// 听力 keeps the lessons it has fetched here, beside the word books, so a
	// lesson heard once is here offline next time.
	listenDir := listeningPath()
	if listenDir != "" {
		if err := os.MkdirAll(listenDir, 0o755); err != nil {
			log.Printf("lilt: no listening cache: %v", err)
			listenDir = ""
		} else {
			listening.SetCacheDir(listenDir)
			speecher.SetCacheDir(listenDir)
			// Keep the folder out of Spotlight and say what it is, so the
			// learner's downloads read as data worth keeping.
			listening.Protect()
		}
	}
	// The fetch caches share one 100 MB budget and a month's expiry. The
	// online shelf and the listening folder are cache; the learner's own
	// books (bookDir) are not touched here.
	cache.SetRoots(listenDir, onlineDir)
	cache.Enforce()
	if bookDir != "" {
		domain.SetUserBookDir(bookDir)
	}
	if onlineDir != "" {
		domain.SetOnlineBookDir(onlineDir)
	}

	now := time.Now()
	path := statePath()
	prog, err := domain.Load(path, now)
	if err != nil {
		log.Printf("lilt: starting a fresh record: %v", err)
		if prog == nil {
			prog = domain.NewProgress(now)
		}
	}

	sp := speech.New()
	app := views.New(prog, path, speech.Voices(), sp)
	// A text field asks the system for an English keyboard while it has the
	// caret. The screenshot harness never types, and must not touch the
	// machine's input source.
	app.IMEAuto = os.Getenv("LILT_CAPTURE") == ""
	// The online listening and reading catalogues are large pages; fetching
	// them while the learner is still on the home page makes the first visit
	// to either library instant. The two shelves are already on screen from
	// the built-in snapshot, so the fetch waits a moment: the first frame
	// and its GPU surfaces are the startup's peak, and the page's decode
	// should not pile onto it.
	time.AfterFunc(2500*time.Millisecond, app.PrewarmOnline)
	// The window is mostly still: a page is drawn, read, and drawn again
	// only when something changes. Once it has been still for a moment,
	// hand the transient pages back to the system, so an app sitting on
	// the home page keeps a modest footprint instead of the peak of the
	// busiest page it has shown.
	go func() {
		tick := time.NewTicker(housekeepEvery)
		var trimmed int64
		for range tick.C {
			stamp := app.ViewStamp()
			if stamp != 0 && stamp != trimmed && app.IdleFor() >= idleAfter {
				trimmed = stamp
				// FreeOSMemory runs a collection itself; calling GC first
				// collected the same heap twice.
				rdebug.FreeOSMemory()
			}
		}
	}()
	sfx.Start()

	mygo.App.OnQuit(func() {
		app.ReleaseInput()
		app.Save()
	})

	mygo.App.WhenReady(func() {
		if err := mygo.App.Dock.SetIcon(logoPNG); err != nil {
			log.Printf("lilt: dock icon: %v", err)
		}
		w, h := 1180, 820
		// The window opens where it was left: a learner who moved it to the
		// side of the screen should not have to move it again every launch.
		opts := mygo.WindowOptions{
			Title:                "Lilt",
			MinWidth:             900,
			MinHeight:            640,
			TitleBarStyle:        mygo.TitleBarHidden,
			TrafficLightPosition: &mygo.Point{X: 16, Y: 20},
			// The window's own colour, so the first frame does not flash
			// the wrong way round before the view draws.
			BackgroundColor: "light-dark(#f4f4f6, #000000)",
			Content:         ui.View(app.View),
		}
		if saved, ok := loadWindow(); ok {
			w, h = saved.W, saved.H
			opts.Position = &mygo.Point{X: saved.X, Y: saved.Y}
		}
		// A capture can ask for a taller window, which is how a long page
		// is looked at whole instead of a screen at a time.
		if size := os.Getenv("LILT_SIZE"); size != "" {
			if a, b, ok := strings.Cut(size, "x"); ok {
				if n, err := strconv.Atoi(a); err == nil && n > 0 {
					w = n
				}
				if n, err := strconv.Atoi(b); err == nil && n > 0 {
					h = n
				}
			}
		}
		opts.Width, opts.Height = w, h
		win := mygo.NewWindow(opts)
		rememberWindow(win)
		// A field is only focused while the window is in front; leaving for
		// another app must not leave the system on an English keyboard.
		win.OnBlur(func() {
			app.ReleaseInput()
			app.PauseSession()
		})
		win.OnFocus(func() { app.ResumeSession() })
		debug(win, app)
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// statePath is where the learner's record lives, under the platform's own
// per-user application data directory.
func statePath() string {
	// A harness can point the record elsewhere, so a screenshot run never
	// touches a real learner's history.
	if dir := os.Getenv("LILT_DATA"); dir != "" {
		return filepath.Join(dir, "progress.json")
	}
	if dir, err := mygo.App.Path(mygo.PathUserData); err == nil && dir != "" {
		return filepath.Join(dir, "progress.json")
	}
	if dir, err := os.UserConfigDir(); err == nil {
		return filepath.Join(dir, "lilt", "progress.json")
	}
	return "progress.json"
}

// booksPath is the folder a learner drops their own book files into. It sits
// beside the record, under the platform's per-user application data.
func booksPath() string {
	if dir := os.Getenv("LILT_DATA"); dir != "" {
		return filepath.Join(dir, "books")
	}
	if dir, err := mygo.App.Path(mygo.PathUserData); err == nil && dir != "" {
		return filepath.Join(dir, "books")
	}
	if dir, err := os.UserConfigDir(); err == nil {
		return filepath.Join(dir, "lilt", "books")
	}
	return ""
}

// onlinePath is the cache a book opened from the online shelf is kept in. It
// sits beside the learner's record and their own books.
func onlinePath() string {
	if dir := os.Getenv("LILT_DATA"); dir != "" {
		return filepath.Join(dir, "online")
	}
	if dir, err := mygo.App.Path(mygo.PathUserData); err == nil && dir != "" {
		return filepath.Join(dir, "online")
	}
	if dir, err := os.UserConfigDir(); err == nil {
		return filepath.Join(dir, "lilt", "online")
	}
	return ""
}

// listeningPath is the cache 听力 keeps fetched lessons in.
func listeningPath() string {
	if dir := os.Getenv("LILT_DATA"); dir != "" {
		return filepath.Join(dir, "listening")
	}
	if dir, err := mygo.App.Path(mygo.PathUserData); err == nil && dir != "" {
		return filepath.Join(dir, "listening")
	}
	if dir, err := os.UserConfigDir(); err == nil {
		return filepath.Join(dir, "lilt", "listening")
	}
	return ""
}

// windowState is the rectangle the window was last left at.
type windowState struct {
	X, Y, W, H int
}

// windowPath sits beside the learner's record, so the two travel together.
func windowPath() string {
	return filepath.Join(filepath.Dir(statePath()), "window.json")
}

// loadWindow reads the last place the window was left. A missing or
// unusable file simply means "open where the system puts it".
func loadWindow() (windowState, bool) {
	b, err := os.ReadFile(windowPath())
	if err != nil {
		return windowState{}, false
	}
	var s windowState
	if json.Unmarshal(b, &s) != nil || s.W < 900 || s.H < 640 {
		return windowState{}, false
	}
	return s, true
}

// rememberWindow writes the window's place a moment after it stops moving,
// and once more as it closes. A move fires continuously while dragging, so
// writing on every event would be a file write per frame.
func rememberWindow(win *mygo.Window) {
	if os.Getenv("LILT_CAPTURE") != "" {
		return
	}
	var timer *time.Timer
	save := func() {
		b := win.Bounds()
		if b.Width < 900 || b.Height < 640 {
			return
		}
		data, err := json.Marshal(windowState{X: b.X, Y: b.Y, W: b.Width, H: b.Height})
		if err == nil {
			_ = os.MkdirAll(filepath.Dir(windowPath()), 0o755)
			_ = os.WriteFile(windowPath(), data, 0o644)
		}
	}
	debounce := func() {
		if timer != nil {
			timer.Stop()
		}
		timer = time.AfterFunc(500*time.Millisecond, save)
	}
	win.OnMove(debounce)
	win.OnResize(debounce)
	win.OnClose(func(*mygo.CloseEvent) {
		if timer != nil {
			timer.Stop()
		}
		save()
	})
}

// debug drives the app from the environment, for the screenshot harness:
//
//	LILT_SCREEN=lesson LILT_CAPTURE=/tmp/shot.png go run .
//
// It does nothing at all in a normal run.
func debug(win *mygo.Window, app *views.App) {
	if os.Getenv("LILT_SEED") != "" {
		app.DebugSeedHistory()
	}
	if xp := os.Getenv("LILT_XP"); xp != "" {
		if n, err := strconv.Atoi(xp); err == nil {
			app.DebugXP(n)
		}
	}
	// Settling the vocabulary comes first, so the run that follows is
	// planned for a learner who already knows the words.
	if os.Getenv("LILT_KNOWN") != "" {
		app.DebugKnowEverything()
	}
	if warm := os.Getenv("LILT_WARM"); warm != "" {
		if n, err := strconv.Atoi(warm); err == nil {
			app.DebugWarm(n)
		}
	}
	if b := os.Getenv("LILT_BOOK"); b != "" {
		app.DebugBook(b)
	}
	// Opening a book's page directly is how the shelf detail is checked
	// without clicking through the list first.
	if d := os.Getenv("LILT_DICT"); d != "" {
		if _, ok := domain.DictByID(d); ok {
			app.DebugBook(d)
			app.DebugDict(d)
		}
	}
	if ap := os.Getenv("LILT_APPEARANCE"); ap != "" {
		app.DebugAppearance(ap)
	}
	if ac := os.Getenv("LILT_ACCENT"); ac != "" {
		app.DebugAccent(ac)
	}
	if av := os.Getenv("LILT_AVATAR"); av != "" {
		app.DebugAvatar(av)
	}
	if slug := os.Getenv("LILT_READSLUG"); slug != "" {
		app.DebugReadingCurrent(slug)
	}
	if screen := os.Getenv("LILT_SCREEN"); screen != "" {
		app.DebugShow(screen)
	}
	if os.Getenv("LILT_AVATARPICK") != "" {
		app.DebugAvatarPick()
	}
	if tab := os.Getenv("LILT_AVATARTAB"); tab != "" {
		app.DebugAvatarTab(tab)
	}
	if sex := os.Getenv("LILT_AVATARSEX"); sex != "" {
		app.DebugAvatarSex(sex)
	}
	if mode := os.Getenv("LILT_TYPE_MODE"); mode != "" {
		m, _ := strconv.Atoi(mode)
		src, _ := strconv.Atoi(os.Getenv("LILT_TYPE_SOURCE"))
		app.DebugTypeMode(m, src)
		if s := os.Getenv("LILT_SCREEN"); s == "typing-round" || s == "typing-result" {
			app.DebugShow(s)
		}
	}
	if typed := os.Getenv("LILT_TYPE_TYPED"); typed != "" {
		app.DebugTypeTyped(typed)
	}
	if os.Getenv("LILT_TYPE_LIST") != "" {
		app.DebugTypeList()
	}
	if os.Getenv("LILT_TYPE_WEAK") != "" {
		app.DebugTypeWeak()
	}
	if os.Getenv("LILT_TYPE_AUTO") != "" {
		app.DebugTypeAuto()
	}
	if os.Getenv("LILT_TICKET") != "" {
		app.DebugTicket()
	}
	if u := os.Getenv("LILT_UNIT"); u != "" {
		if n, err := strconv.Atoi(u); err == nil {
			app.DebugUnit(n)
		}
	}
	if kind := os.Getenv("LILT_EX"); kind != "" {
		app.DebugExercise(kind)
	}
	if n := os.Getenv("LILT_STREAK"); n != "" {
		if v, err := strconv.Atoi(n); err == nil {
			app.DebugStreak(v)
		}
	}
	if n, err := strconv.Atoi(os.Getenv("LILT_BUILT")); err == nil && n > 0 {
		app.DebugBuilt(n)
	}
	if typed := os.Getenv("LILT_TYPED"); typed != "" {
		app.DebugType(typed)
	}
	if os.Getenv("LILT_EXIT") != "" {
		app.DebugExitAsk()
	}
	if os.Getenv("LILT_ACCENTPOP") != "" {
		app.DebugAccentPop()
	}
	if os.Getenv("LILT_APPSWITCH") != "" {
		app.DebugAppSwitch()
	}
	if q := os.Getenv("LILT_FIND"); q != "" {
		app.DebugFind(q)
	}
	if os.Getenv("LILT_TYPEBOOK") != "" {
		app.DebugTypingBooks()
	}
	if v := os.Getenv("LILT_FLAME"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			app.DebugFlameLost(n)
		}
	}
	if v := os.Getenv("LILT_RESTORE"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			app.DebugRestore(n)
		}
	}
	if v := os.Getenv("LILT_LISTEN"); v != "" {
		if a, b, ok := strings.Cut(v, ":"); ok {
			book, _ := strconv.Atoi(a)
			lesson, _ := strconv.Atoi(b)
			if book > 0 {
				app.DebugListen(book, lesson)
			}
		}
	}
	if v := os.Getenv("LILT_LISTENAT"); v != "" {
		if ms, err := strconv.Atoi(v); err == nil {
			app.DebugListenAt(ms)
		}
	}
	if os.Getenv("LILT_LISTENVIEW") == "offline" {
		app.DebugListenOffline()
	}
	if os.Getenv("LILT_LISTENDEL") != "" {
		app.DebugListenAskDelete()
	}
	if v := os.Getenv("LILT_LISTENMENU"); v != "" {
		switch v {
		case "mode":
			app.DebugListenMenu(1)
		case "speed":
			app.DebugListenMenu(2)
		case "text":
			app.DebugListenMenu(3)
		case "lessons":
			app.DebugListenMenu(4)
		}
	}
	if v := os.Getenv("LILT_LISTENTEXT"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			app.DebugListenText(n)
		}
	}
	if os.Getenv("LILT_WEEKLY") != "" {
		app.DebugWeekly()
	}
	if os.Getenv("LILT_WRONG") != "" {
		app.DebugAnswer(false)
	}
	if os.Getenv("LILT_MATCHMISS") != "" {
		app.DebugMatchMiss()
	}
	if os.Getenv("LILT_MATCHONE") != "" {
		app.DebugMatchOne()
	}
	if os.Getenv("LILT_MATCHALL") != "" {
		app.DebugMatchAll()
	}
	out := os.Getenv("LILT_CAPTURE")
	if out == "" {
		return
	}
	// A capture is a still: every entrance in the picture would otherwise
	// be caught somewhere in the middle of playing. LILT_ANIM keeps the
	// motion on, which is how the confetti is looked at.
	if os.Getenv("LILT_ANIM") == "" {
		design.SetStill(true)
	}
	delay := 900 * time.Millisecond
	if ms, err := strconv.Atoi(os.Getenv("LILT_CAPTURE_MS")); err == nil {
		delay = time.Duration(ms) * time.Millisecond
	}
	go func() {
		time.Sleep(delay)
		win.Update(func() {})
		time.Sleep(120 * time.Millisecond)
		png, err := win.CapturePage()
		if err != nil {
			log.Printf("lilt: capture: %v", err)
			mygo.App.Quit()
			return
		}
		if err := os.WriteFile(out, png, 0o644); err != nil {
			log.Printf("lilt: capture: %v", err)
		}
		mygo.App.Quit()
	}()
}
