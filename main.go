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
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"lilt/internal/domain"
	"lilt/internal/speech"
	"lilt/internal/views"
)

func main() {
	mygo.App.SetName("Lilt")

	now := time.Now()
	path := statePath()
	prog, err := domain.Load(path, now)
	if err != nil {
		log.Printf("lilt: starting a fresh record: %v", err)
	}

	sp := speech.New()
	app := views.New(prog, path, speech.Voices(), sp)

	mygo.App.OnQuit(func() { app.Save() })

	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:                "Lilt",
			Width:                1180,
			Height:               820,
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
	if ap := os.Getenv("LILT_APPEARANCE"); ap != "" {
		app.DebugAppearance(ap)
	}
	screen := os.Getenv("LILT_SCREEN")
	if screen != "" {
		app.DebugShow(screen)
	}
	if kind := os.Getenv("LILT_EX"); kind != "" {
		app.DebugExercise(kind)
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
