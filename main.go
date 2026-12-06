// Lilt is a small, quiet app for learning English by ear and by hand.
//
// It draws itself with MyGo on the GPU in pure Go: no web page, no web
// view, no JavaScript. The window, the type, the springs and the ink are
// all Go, and the vocabulary, the schedule and the record are plain Go
// values written to one file.
package main

import (
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"lilt/internal/design"
	"lilt/internal/domain"
	"lilt/internal/sfx"
	"lilt/internal/speech"
	"lilt/internal/views"
)

func main() {
	mygo.App.SetName("Lilt")

	// The shelf reads two folders: the books compiled into the program and
	// the learner's own. The second one is created on first run so the
	// folder exists to be found, rather than being a path only the source
	// code mentions.
	if dir := booksPath(); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			log.Printf("lilt: no book folder: %v", err)
		} else {
			domain.SetUserBookDir(dir)
		}
	}

	now := time.Now()
	path := statePath()
	prog, err := domain.Load(path, now)
	if err != nil {
		log.Printf("lilt: starting a fresh record: %v", err)
	}

	sp := speech.New()
	app := views.New(prog, path, speech.Voices(), sp)
	sfx.Start()

	mygo.App.OnQuit(func() { app.Save() })

	mygo.App.WhenReady(func() {
		w, h := 1180, 820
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
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:                "Lilt",
			Width:                w,
			Height:               h,
			MinWidth:             900,
			MinHeight:            640,
			TitleBarStyle:        mygo.TitleBarHidden,
			TrafficLightPosition: &mygo.Point{X: 16, Y: 20},
			// The window's own colour, so the first frame does not flash
			// the wrong way round before the view draws.
			BackgroundColor: "light-dark(#f4f4f6, #000000)",
			Content:         ui.View(app.View),
		})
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
	if screen := os.Getenv("LILT_SCREEN"); screen != "" {
		app.DebugShow(screen)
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
	if os.Getenv("LILT_EXIT") != "" {
		app.DebugExitAsk()
	}
	if os.Getenv("LILT_ACCENTPOP") != "" {
		app.DebugAccentPop()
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
	// be caught somewhere in the middle of playing.
	design.SetStill(true)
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
