//go:build darwin

package speech

import (
	"bufio"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
)

// speak starts `say` on text and returns a function that ends it.
//
// `say` is the command-line face of the same speech synthesizer macOS apps
// use, so the voices here are the system's own: the same ones in System
// Settings, with the same quality, including the enhanced and premium
// voices a learner may have downloaded.
func speak(text, voice string, rate int) func() {
	args := make([]string, 0, 6)
	if voice != "" {
		args = append(args, "-v", voice)
	}
	if rate > 0 {
		args = append(args, "-r", strconv.Itoa(rate))
	}
	args = append(args, "--", text)

	cmd := exec.Command("/usr/bin/say", args...)
	// It runs in its own process group so that ending one utterance cannot
	// reach anything else the app started.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return func() {}
	}
	var once sync.Once
	done := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(done)
	}()
	return func() {
		once.Do(func() {
			if cmd.Process != nil {
				_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			}
			select {
			case <-done:
			default:
			}
		})
	}
}

var (
	voicesOnce sync.Once
	voicesList []Voice
)

// Voices lists the system's English voices, best first.
//
// `say -v ?` prints one line per voice; the English ones are the only ones
// a lesson needs, and the ones the user has enhanced sort up because they
// sound better and read more naturally at speed.
func Voices() []Voice {
	voicesOnce.Do(func() {
		out, err := exec.Command("/usr/bin/say", "-v", "?").Output()
		if err != nil {
			return
		}
		type scored struct {
			v Voice
			s int
		}
		var all []scored
		sc := bufio.NewScanner(strings.NewReader(string(out)))
		for sc.Scan() {
			v, ok := parseVoice(sc.Text())
			if !ok || !strings.HasPrefix(v.Locale, "en") {
				continue
			}
			score := 0
			switch {
			case strings.Contains(v.Name, "Premium"):
				score = 3
			case strings.Contains(v.Name, "Enhanced"):
				score = 2
			}
			// The compact voices are the ones everyone has; an extended
			// one at the top is what a learner should hear first.
			all = append(all, scored{v, score})
		}
		// Highest score first, then alphabetical, without a sort package
		// import for four fields.
		for i := 1; i < len(all); i++ {
			for j := i; j > 0; j-- {
				if all[j].s > all[j-1].s ||
					(all[j].s == all[j-1].s && all[j].v.Name < all[j-1].v.Name) {
					all[j], all[j-1] = all[j-1], all[j]
				} else {
					break
				}
			}
		}
		for _, s := range all {
			voicesList = append(voicesList, s.v)
		}
	})
	return voicesList
}

// parseVoice reads one line of `say -v ?`:
//
//	Samantha            en_US    # Hello, my name is Samantha.
func parseVoice(line string) (Voice, bool) {
	if at := strings.IndexByte(line, '#'); at >= 0 {
		line = line[:at]
	}
	line = strings.TrimSpace(line)
	if line == "" {
		return Voice{}, false
	}
	// The locale is the last token; the name is everything before it, with
	// the column padding removed.
	cut := strings.LastIndexAny(line, " \t")
	if cut < 0 {
		return Voice{}, false
	}
	locale := strings.TrimSpace(line[cut+1:])
	name := strings.TrimSpace(line[:cut])
	if len(locale) != 5 || locale[2] != '_' || name == "" {
		return Voice{}, false
	}
	if novelty[name] {
		return Voice{}, false
	}
	return Voice{ID: name, Name: name, Locale: locale}, true
}

// novelty are the system's joke voices. They are delightful and useless
// for learning a language, so a lesson never offers them.
var novelty = map[string]bool{
	"Albert": true, "Bad News": true, "Bahh": true, "Bells": true,
	"Boing": true, "Bubbles": true, "Cellos": true, "Deranged": true,
	"Good News": true, "Hysterical": true, "Jester": true, "Organ": true,
	"Pipe Organ": true, "Superstar": true, "Trinoids": true,
	"Whisper": true, "Wobble": true, "Zarvox": true, "Junior": true,
	"Ralph": true, "Fred": true, "Kathy": true, "Princess": true,
	"Agnes": true, "Bruce": true, "Vicki": true, "Victoria": true,
}

// DefaultVoice picks a warm, clear American English voice to start with.
func DefaultVoice() string {
	for _, want := range []string{"Samantha", "Ava", "Allison", "Alex"} {
		for _, v := range Voices() {
			if strings.HasPrefix(v.ID, want) {
				return v.ID
			}
		}
	}
	if vs := Voices(); len(vs) > 0 {
		return vs[0].ID
	}
	return ""
}
