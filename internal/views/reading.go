package views

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/lucide"

	"lilt/internal/design"
	"lilt/internal/dictionary"
	"lilt/internal/domain"
	"lilt/internal/speecher"
)

// 阅读 is the third app in the window: graded English passages with
// comprehension questions and a pronunciation check recorded from the
// microphone. It has two pages — the shelf with search and level filters,
// and one article with its quiz, player and check — and it uses the same
// palette, entrances and springs as the rest of Lilt.

// readColors is the reading app's ink: an indigo that sits beside the
// listening volumes' warm reds and the typing app's green.
func readColors(tk design.Palette) listenInk {
	if tk.Dark {
		return listenInk{ui.RGB(44, 56, 104), ui.RGB(140, 164, 234), ui.RGBA(140, 164, 234, 0.15)}
	}
	return listenInk{ui.RGB(56, 76, 142), ui.RGB(74, 100, 180), ui.RGBA(74, 100, 180, 0.11)}
}

// readAccentColors is the reading app's tile colour in the switcher.
func readAccentColors(tk design.Palette) (ui.Color, ui.Color) {
	ink := readColors(tk)
	return ink.text(tk), ink.tint
}

var readLevels = []string{"", "a1", "a2", "b1", "b2", "c1"}
var readLevelShorts = []string{"全部", "A1", "A2", "B1", "B2", "C1"}

// ensureReadingCatalog puts the reading shelf on screen at once from the
// local copy, then refreshes it quietly in the background. A refresh that
// fails or meets the picture check is ignored: the shelf already shown is
// the last good catalogue.
func (a *App) ensureReadingCatalog() {
	if a.readCatalogLoaded || a.readCatalogBusy {
		return
	}
	a.readCatalogBusy = true
	a.readCatalogErr = ""
	go func() {
		cat, err := speecher.ReadingLibrary(context.Background())
		a.readCatalogCh <- readCatalogResult{cat: cat, err: err}
		if err != nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if fresh, rerr := speecher.RefreshReadingLibrary(ctx); rerr == nil && fresh != nil {
			a.readCatalogCh <- readCatalogResult{cat: fresh, refresh: true}
		}
	}()
}

// readingPage is the app's root: it polls whatever is in flight, then draws
// the shelf or the article with the app's own page entrance.
func (a *App) readingPage(c *ui.Context, tk design.Palette) {
	a.pollRead(c)
	a.ensureReadingCatalog()
	page := ui.Column(c).Grow(1).Basis(0).MinHeight(0).Key("read-page:" + itoa(a.readView))
	design.PageIn(c, page, a.readDir, 600+a.readPageKey)
	page.Children(func() {
		if a.readView == 1 {
			a.readArticlePage(c, tk)
		} else {
			a.readShelfPage(c, tk)
		}
	})
}

// pollRead takes results from the workers.
func (a *App) pollRead(c *ui.Context) {
	a.pollPron(c)
	for n := 0; n < 4; n++ {
		select {
		case r := <-a.readCatalogCh:
			a.readCatalogBusy = false
			if r.err != nil {
				if r.refresh {
					continue
				}
				a.readCatalogErr = a.speecherError(r.err)
				a.addCheckRetry(r.err, func() {
					a.readCatalogBusy = false
					a.readCatalogErr = ""
					a.ensureReadingCatalog()
				})
				continue
			}
			if r.cat != nil {
				a.readCatalog = r.cat.Lessons
				a.readCatalogLoaded = true
				a.readCatalogErr = ""
				if a.readLevel == "" {
					a.readLevel = "a1"
				}
			}
		default:
			n = 4
		}
	}
	for n := 0; n < 4; n++ {
		select {
		case r := <-a.readLessonCh:
			if r.gen != a.readGen {
				continue
			}
			a.readLessonBusy = false
			if r.err != nil {
				a.readLessonErr = a.speecherError(r.err)
				slug := a.readSlug
				a.addCheckRetry(r.err, func() {
					if slug == "" || a.readSlug != slug || a.screen != ScreenReading || a.readView != 1 {
						return
					}
					a.readLessonErr = ""
					for i, l := range a.readCatalog {
						if l.Slug == slug {
							a.openReadingArticle(i)
							return
						}
					}
				})
				continue
			}
			a.applyReadLesson(r.lesson)
		default:
			n = 4
		}
	}
	select {
	case r := <-a.readZHCh:
		if r.gen == a.readZHGen {
			a.readZHBusy = false
			if len(r.zh) > 0 {
				a.readZH = r.zh
			}
		}
	default:
	}
	for n := 0; n < 4; n++ {
		select {
		case r := <-a.readAudioLoadCh:
			if r.gen != a.readAudioGen {
				if r.player != nil {
					r.player.Close()
				}
				continue
			}
			a.readAudioBusy = false
			if r.err != "" {
				a.readAudioErr = r.err
				if r.swap {
					// The accent switch failed: put the accent label back and
					// let the recording that was already loaded carry on.
					if r.prev != "" {
						a.readAudioAccent = r.prev
					}
					if p := a.readAudioPlayer; p != nil {
						if r.pos > 0 && r.pos < a.readAudioDur {
							p.Seek(r.pos)
						}
						if r.play {
							p.Play()
						}
					}
				}
				continue
			}
			if r.swap {
				if a.readAudioPlayer != nil {
					a.readAudioPlayer.Close()
				}
				a.readAudioPlayer = r.player
				a.readAudioDur = r.duration
				a.readAudioPos = r.pos
				a.readFollowTL = r.follow
				a.readAudioErr = ""
				if r.accent != "" {
					a.readAudioAccent = r.accent
				}
				r.player.SetPreservesPitch(true)
				r.player.SetSpeed(a.readAudioSpeed)
				if r.pos > 0 && r.pos < r.duration {
					r.player.Seek(r.pos)
				}
				if r.play {
					r.player.Play()
				}
				continue
			}
			if a.readAudioPlayer != nil {
				a.readAudioPlayer.Close()
			}
			a.readAudioPlayer = r.player
			a.readAudioDur = r.duration
			a.readAudioPos = 0
			a.readFollowTL = r.follow
			a.readAudioErr = ""
			r.player.SetPreservesPitch(true)
			r.player.SetSpeed(a.readAudioSpeed)
			r.player.Play()
		default:
			n = 4
		}
	}
	// Progress and animation frames.
	if a.readAudioPlayer != nil {
		a.readAudioPos = a.readAudioPlayer.Position()
		if a.readAudioPlayer.Playing() {
			if a.Prog.Settings.ListenFollow {
				c.AnimationFrame()
			} else {
				c.After(90 * time.Millisecond)
			}
		}
		if a.readAudioDur <= 0 {
			a.readAudioDur = a.readAudioPlayer.Duration()
		}
	}
	if a.readCatalogBusy || a.readLessonBusy || a.readZHBusy || a.readAudioBusy {
		c.After(80 * time.Millisecond)
	}
}

func (a *App) applyReadLesson(l speecher.Lesson) {
	a.readLesson = l
	a.readLessonLoaded = true
	a.readLessonErr = ""
	a.readParas = speecher.SplitParagraphs(l.Body)
	a.readPronDiscard()
	a.ensureReadTokens(l.Body)
	a.readAnswers = make([]int, len(l.Questions))
	for i := range a.readAnswers {
		a.readAnswers[i] = -1
	}
	a.readChecked = false
	a.readCheckedAt = time.Time{}
	a.readZH = nil
	a.readZHBusy = false
	a.readZHGen++
	// The translation is fetched quietly as soon as the body lands, whether
	// or not 中文 is on. Switching to the bilingual reading then only paints
	// what is already cached instead of making the reader wait at the switch.
	a.readEnsureZH()
}

// openReadingArticle opens one passage: the catalogue entry gives the title
// at once, the body and questions follow on the channel.
func (a *App) openReadingArticle(idx int) {
	if idx < 0 || idx >= len(a.readCatalog) {
		return
	}
	l := a.readCatalog[idx]
	a.readSlug = l.Slug
	a.readView = 1
	a.readDir = 1
	a.readPageKey++
	a.readLessonLoaded = false
	a.readLessonBusy = true
	a.readLessonErr = ""
	a.readLesson = speecher.Lesson{Slug: l.Slug, Level: l.Level, Title: l.Title}
	a.readParas = nil
	a.readAnswers = nil
	a.readChecked = false
	a.readCheckedAt = time.Time{}
	a.readShowZH = false
	a.readZH = nil
	a.readZHBusy = false
	a.readZHGen++
	a.readStopAudio()
	a.readPronDiscard()
	a.readSpeedOpen = false
	a.readDetailScroll.Y = 0
	// The passage's recorded place, applied once the body has a height.
	rec := a.Prog.ReadingRecordOf(l.Slug)
	a.readResumeRatio = rec.Ratio
	a.readResumeTry = 0
	a.readResumeDone = rec.Ratio < 0.01
	a.readSavedRatio = rec.Ratio
	if a.Prog.LastReading != l.Slug || rec.At == 0 {
		a.Prog.PutReadingRecord(l.Slug, rec, time.Now())
	}
	a.beginLiveClock(liveReading)
	a.save()
	a.readGen++
	gen := a.readGen
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		lesson, err := speecher.FetchLesson(ctx, l.Slug)
		a.readLessonCh <- readLessonResult{gen: gen, lesson: lesson, err: err}
	}()
}

// readBack walks the reading stack back one page.
func (a *App) readBack() {
	if a.readLessonLoaded {
		a.readStoreSpot(time.Now())
	}
	a.endLiveClock()
	a.readStopAudio()
	a.readPronDiscard()
	a.readSpeedOpen = false
	a.readGen++
	a.readLessonBusy = false
	a.readView = 0
	a.readDir = -1
	a.readPageKey++
	a.save()
}

// leaveReading stops the reading players when the learner leaves the app
// for another Lilt page or another app, and keeps the passage's place.
func (a *App) leaveReading(next Screen) {
	if a.screen != ScreenReading || next == ScreenReading {
		return
	}
	if a.readLessonLoaded {
		a.readStoreSpot(time.Now())
	}
	a.endLiveClock()
	a.readStopAudio()
	a.readPronDiscard()
	a.readGen++
	a.readLessonBusy = false
	a.save()
}

// readStoreSpot writes how far the passage has been read, as a fraction of
// its scroll. It returns whether the record changed.
func (a *App) readStoreSpot(now time.Time) bool {
	if a.readSlug == "" || !a.readLessonLoaded || a.readDetailScroll.MaxY <= 0 {
		return false
	}
	ratio := a.readDetailScroll.Y / a.readDetailScroll.MaxY
	ratio = min(1, max(0, ratio))
	if rec := a.Prog.ReadingRecordOf(a.readSlug); rec.At > 0 && absf(rec.Ratio-ratio) < 0.01 {
		return false
	}
	a.Prog.PutReadingRecord(a.readSlug, domain.ReadingRecord{Ratio: ratio}, now)
	a.readSavedRatio = ratio
	return true
}

// readApplyResume scrolls the article to its recorded fraction once the
// body has a height. A couple of frames are spent waiting, because the
// first frame that draws the passage does not know how tall it is.
func (a *App) readApplyResume(c *ui.Context) {
	if a.readResumeDone || a.readResumeRatio <= 0.001 {
		a.readResumeDone = true
		return
	}
	if a.readDetailScroll.MaxY <= 0 {
		a.readResumeTry++
		if a.readResumeTry < 40 {
			c.After(50 * time.Millisecond)
		}
		return
	}
	a.readDetailScroll.ScrollTo(0, a.readResumeRatio*a.readDetailScroll.MaxY, design.Settle)
	a.readResumeTry++
	if a.readResumeTry >= 2 {
		a.readResumeDone = true
	} else {
		c.After(50 * time.Millisecond)
	}
}

// readNoteProgress keeps the study clock and the passage's place while the
// article is on screen.
func (a *App) readNoteProgress(c *ui.Context) {
	now := time.Now()
	moving := a.scrollMoved(a.readDetailScroll.Y) || a.readAudioPlaying()
	a.liveClock(c, liveReading, moving)
	if a.readSaveAt.IsZero() || now.After(a.readSaveAt) {
		if a.readStoreSpot(now) {
			a.saveSoon(c)
		}
		a.readSaveAt = now.Add(1500 * time.Millisecond)
	}
}

// readAudioPlaying reports whether the passage's recording is moving.
func (a *App) readAudioPlaying() bool {
	return a.readAudioPlayer != nil && a.readAudioPlayer.Playing()
}

// readToggleAudio is the article's natural recording. Pressing play fetches
// it once (cached by slug and accent) and starts; pressing again pauses.
func (a *App) readToggleAudio(c *ui.Context) {
	a.touchLiveClock()
	if a.readAudioBusy {
		return
	}
	if p := a.readAudioPlayer; p != nil {
		if p.Playing() {
			p.Pause()
		} else {
			if a.readAudioDur > 0 && p.Position() >= a.readAudioDur-40*time.Millisecond {
				p.Seek(0)
			}
			a.readPronQuiet()
			p.Play()
		}
		a.readAudioPos = p.Position()
		c.Invalidate()
		return
	}
	a.readStartAudio(c)
}

func (a *App) readStartAudio(c *ui.Context) {
	a.readPronQuiet()
	a.readAudioBusy = true
	a.readAudioErr = ""
	a.readAudioGen++
	gen := a.readAudioGen
	slug := a.readSlug
	accent := a.readAudioAccent
	if accent == "" {
		accent = "gb"
	}
	body := a.readLesson.Body
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 170*time.Second)
		defer cancel()
		data, err := speecher.ReadingAudioData(ctx, slug, accent, nil)
		if err != nil {
			a.readAudioLoadCh <- readAudioLoaded{gen: gen, err: "录音没有加载下来：" + a.speecherError(err)}
			return
		}
		p, err := openListenAudioBytes(data)
		if err != nil {
			a.readAudioLoadCh <- readAudioLoaded{gen: gen, err: "录音读不出来：" + err.Error()}
			return
		}
		dur := p.Duration()
		sents := speecher.SplitSentences(body)
		if len(sents) == 0 {
			sents = []string{body}
		}
		tl := buildFollowTimeline(sents, speechEnvelope(data), dur)
		a.readAudioLoadCh <- readAudioLoaded{gen: gen, player: p, duration: dur, follow: tl}
	}()
	c.Invalidate()
}

// readSwapAudio switches the article recording between British and American
// without rebuilding the page: the text, translation, quiz and scroll stay
// where they are and only the player is replaced at the same playhead.
func (a *App) readSwapAudio(c *ui.Context, prev, next string) {
	if prev == next {
		return
	}
	if a.readAudioPlayer == nil && !a.readAudioBusy {
		a.readAudioAccent = next
		c.Invalidate()
		return
	}
	pos := time.Duration(0)
	play := false
	if p := a.readAudioPlayer; p != nil {
		pos = p.Position()
		play = p.Playing()
		if play {
			p.Pause()
		}
	}
	a.readAudioAccent = next
	a.readAudioBusy = true
	a.readAudioErr = ""
	a.readAudioGen++
	gen := a.readAudioGen
	slug := a.readSlug
	body := a.readLesson.Body
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 170*time.Second)
		defer cancel()
		data, err := speecher.ReadingAudioData(ctx, slug, next, nil)
		if err != nil {
			a.readAudioLoadCh <- readAudioLoaded{gen: gen, swap: true, prev: prev, pos: pos,
				play: play, err: "录音没有加载下来：" + a.speecherError(err)}
			return
		}
		p, err := openListenAudioBytes(data)
		if err != nil {
			a.readAudioLoadCh <- readAudioLoaded{gen: gen, swap: true, prev: prev, pos: pos,
				play: play, err: "录音读不出来：" + err.Error()}
			return
		}
		dur := p.Duration()
		sents := speecher.SplitSentences(body)
		if len(sents) == 0 {
			sents = []string{body}
		}
		tl := buildFollowTimeline(sents, speechEnvelope(data), dur)
		a.readAudioLoadCh <- readAudioLoaded{gen: gen, swap: true, prev: prev, accent: next,
			player: p, duration: dur, follow: tl, pos: pos, play: play}
	}()
	c.Invalidate()
}

func (a *App) readStopAudio() {
	a.readAudioGen++
	a.readAudioBusy = false
	a.readAudioErr = ""
	if a.readAudioPlayer != nil {
		a.readAudioPlayer.Close()
		a.readAudioPlayer = nil
	}
	a.readAudioPos = 0
	a.readAudioDur = 0
	a.readFollowTL = nil
}

// readSeek moves the article recording to a fraction of its length.
func (a *App) readSeek(frac float32) {
	p := a.readAudioPlayer
	if p == nil || a.readAudioDur <= 0 {
		return
	}
	frac = min(1, max(0, frac))
	pos := time.Duration(float64(a.readAudioDur) * float64(frac))
	p.Seek(pos)
	a.readAudioPos = pos
}

// readEnsureZH translates the article one original paragraph at a time. The
// translation layer splits a long paragraph into sentences internally, so the
// result is complete without turning the reading page into one line per
// sentence: each English paragraph still has its own Chinese paragraph below
// it, exactly where the English one was.
func (a *App) readEnsureZH() {
	if a.readZHBusy || len(a.readParas) == 0 || len(a.readZH) >= len(a.readParas) {
		return
	}
	a.readZHBusy = true
	a.readZHGen++
	gen := a.readZHGen
	paras := append([]string(nil), a.readParas...)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer cancel()
		zh := dictionary.TranslateLines(ctx, paras)
		a.readZHCh <- readZHResult{gen: gen, zh: zh}
	}()
}

// ---- shelf -----------------------------------------------------------------

func (a *App) readShelfPage(c *ui.Context, tk design.Palette) {
	ink := readColors(tk)
	ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).TrackScroll(&a.readScroll).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(820).PaddingX(28).PaddingTop(24).PaddingBottom(64).
			Gap(20).AlignSelf(ui.Center).Children(func() {

			// Header
			ui.Row(c).FillWidth().AlignItems(ui.End).Gap(12).Children(func() {
				ui.Column(c).Grow(1).Basis(0).Gap(5).Children(func() {
					sketchPageTitle(c, tk, "阅读", sketchBook, 46, 38, -4)
					text(c, "英语分级阅读 · A1 到 C1 · 先读文章，再回答理解题",
						design.SizeCallout, 400, tk.Muted)
				})
				if a.readCatalogLoaded {
					n := len(a.readCatalog)
					ui.Column(c).AlignItems(ui.End).Gap(2).Children(func() {
						text(c, itoa(n)+" 篇", design.SizeHeadline, 700, ink.text(tk))
						text(c, "来自 speecher.org", design.SizeMicro, 400, tk.Faint)
					})
				}
			})

			// Search and level filter
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Box(c).Width(250).Shrink(0).Children(func() {
					a.searchField(c, tk, &a.readQuery, "搜索文章标题…", "搜索阅读文章", 38, 10, false, true)
				})
				ui.Spacer(c).Grow(1)
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					for i, lv := range readLevels {
						i, lv := i, lv
						on := a.readLevel == lv
						readlvlInk := levelInk(tk, lv)
						b := tap(c).Key("readlvl:" + itoa(i)).Height(30).PaddingX(12).Radius(9).
							Center().Cursor(ui.CursorPointer)
						if on {
							b.Background(readlvlInk.tint)
						} else {
							b.Background(tk.Well)
							if b.Hovered() {
								b.Background(hoverWash(tk))
							}
						}
						if tk.Sketch {
							if on {
								skOutline(b, 8, withAlpha(readlvlInk.bright, 0.62), 1.4, skSeed("readlvl"+itoa(i)))
							} else {
								skOutline(b, 8, withAlpha(tk.Ink, 0.45), 1.2, skSeed("readlvl"+itoa(i)))
							}
						}
						b.Label(readLevelShorts[i])
						pressPose(b)
						b.Children(func() {
							fg := tk.Muted
							if on {
								fg = readlvlInk.text(tk)
							}
							text(c, readLevelShorts[i], design.SizeCaption, pickN(500, 700, on), fg)
						})
						if b.Clicked() {
							a.readLevel = lv
							a.readLimit = 0
							a.readScroll.Y = 0
							c.Invalidate()
						}
					}
				})
				a.topicFilterButton(c, tk, ink, 2, a.readTopic)
			})

			a.readResumeHero(c, tk, ink)

			switch {
			case a.readCatalogBusy && len(a.readCatalog) == 0:
				a.loadingPanel(c, tk, ink, "正在获取阅读目录…",
					"从 speecher.org 读取分级文章列表；近期读过的文章与朗读会缓存在本地，总量不超过 100 MB。")
				c.After(90 * time.Millisecond)
			case a.readCatalogErr != "" && len(a.readCatalog) == 0:
				box := card(c, tk).FillWidth().Padding(24).Gap(10)
				box.Children(func() {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, lucide.AlertCircle()).FontSize(16).TextColor(tk.Error)
						text(c, "阅读目录没有拿到", design.SizeCallout, 600, tk.Text)
					})
					text(c, a.readCatalogErr, design.SizeCaption, 400, tk.Muted)
					btn, clicked := tagButton(c, tk, "read-retry", "再试一次", lucide.RotateCw())
					btn.AlignSelf(ui.Start)
					if clicked {
						a.readCatalogBusy = false
						a.readCatalogErr = ""
						a.ensureReadingCatalog()
					}
				})
			case a.readCatalogLoaded:
				a.readShelfList(c, tk, ink)
			}

			ui.Column(c).Gap(3).PaddingTop(2).Children(func() {
				text(c, "文章、理解题与朗读语音来自 speecher.org；用过的会缓存在本地，总量不超过 100 MB，一个月未用会自动清理。",
					design.SizeMicro, 400, tk.Faint)
				text(c, "每篇文章都可以听录音、检查发音、查看中文翻译并做理解题。",
					design.SizeMicro, 400, tk.Faint)
			})
		})
	})
	if a.topicOpen == 2 {
		a.topicSheet(c, tk, ink)
	}
}

// readResumeHero is the shelf's first card when a passage is in progress:
// the passage, how much of it was read, and one press to go back to it.
func (a *App) readResumeHero(c *ui.Context, tk design.Palette, ink listenInk) {
	if !a.readCatalogLoaded {
		return
	}
	slug := a.Prog.LastReading
	if slug == "" {
		return
	}
	idx := -1
	for i, l := range a.readCatalog {
		if l.Slug == slug {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	l := a.readCatalog[idx]
	rec := a.Prog.ReadingRecordOf(slug)
	if rec.At == 0 && rec.Ratio <= 0.001 {
		return
	}
	lvInk := levelInk(tk, l.Level)
	pct := int(min(1, max(0, rec.Ratio))*100 + 0.5)
	done := rec.Ratio >= 0.98
	box := card(c, tk).FillWidth().Padding(14).Gap(12).Row().AlignItems(ui.Center)
	if !tk.Sketch {
		box.Background(ink.tint)
	}
	box.Children(func() {
		ui.Box(c).Width(38).Height(38).Radius(11).Center().Shrink(0).
			Background(pick(tk.Surface, lvInk.tint, !tk.Sketch)).Children(func() {
			if done {
				ui.Icon(c, lucide.Check()).FontSize(17).TextColor(tk.Success)
			} else {
				text(c, strings.ToUpper(l.Level), 11, 700, lvInk.text(tk))
			}
		})
		ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
				text(c, "继续上次阅读", design.SizeMicro, 650, ink.text(tk)).LetterSpacing(0.3)
				if done {
					chip(c, tk, "已读完", lucide.Check(), tk.Success, tk.SuccessTint)
				} else {
					chip(c, tk, "已读 "+itoa(pct)+"%", nil, ink.text(tk), ink.tint)
				}
			})
			text(c, l.Title, design.SizeBody, 650, tk.Text).MaxLines(1).Ellipsis("…")
			meta := itoa(l.Words) + " 词 · " + itoa(l.Questions) + " 题 · 约 " +
				itoa(max(1, (l.Words+129)/130)) + " 分钟"
			text(c, meta, design.SizeMicro, 400, tk.Muted).MaxLines(1).Ellipsis("…")
			bar(c, tk, rec.Ratio, "read-hero:"+slug)
		})
		resume := tap(c).Key("read-resume:" + slug).Height(34).PaddingX(16).Radius(10).
			Row().AlignItems(ui.Center).Gap(5).Cursor(ui.CursorPointer).
			Background(ink.text(tk))
		pressPose(resume)
		resume.Label("继续阅读")
		resume.Children(func() {
			fg := ui.RGB(255, 255, 255)
			if tk.Dark {
				fg = ink.deep
			}
			text(c, pickTernary("继续阅读", "再看一遍", done), design.SizeCaption, 650, fg)
			ui.Icon(c, lucide.ArrowRight()).FontSize(12).TextColor(fg)
		})
		if resume.Clicked() {
			a.openReadingArticle(idx)
			c.Invalidate()
		}
	})
}

// readShelfList narrows the catalogue by level, subject and query, then
// draws it as one list or as a group per level.
func (a *App) readShelfList(c *ui.Context, tk design.Palette, ink listenInk) {
	q := strings.ToLower(strings.TrimSpace(a.readQuery))
	topic := a.readTopic
	if topic == "all" {
		topic = ""
	}
	filtered := make([]int, 0, 128)
	for i, l := range a.readCatalog {
		if a.readLevel != "" && l.Level != a.readLevel {
			continue
		}
		if topic != "" && l.Topic != topic {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(l.Title+" "+l.Excerpt), q) {
			continue
		}
		filtered = append(filtered, i)
	}
	if len(filtered) == 0 {
		box := card(c, tk).FillWidth().Padding(28).Center().Gap(8)
		box.Children(func() {
			ui.Box(c).Size(46, 46).Radius(13).Center().Background(ink.tint).Children(func() {
				ui.Icon(c, lucide.Search()).FontSize(21).TextColor(ink.text(tk))
			})
			text(c, "没有找到匹配的文章", design.SizeHeadline, 600, tk.Text)
			text(c, "换一个关键词，或切到其他级别看看。", design.SizeCaption, 400, tk.Faint)
			btn, clicked := tagButton(c, tk, "read-clear", "清除搜索和筛选", lucide.RotateCcw())
			_ = btn
			if clicked {
				a.readQuery = ""
				a.readLevel = ""
				a.readTopic = ""
				a.readLimit = 0
				c.Invalidate()
			}
		})
		return
	}
	key := a.readLevel + "\x00" + a.readQuery + "\x00" + topic
	if a.readShelfKey != key {
		a.readShelfKey = key
		a.readLimit = 0
		a.readLevelAll = nil
		a.readScroll.Y = 0
	}

	if a.readLevel == "" {
		// 全部 reads like the online listening shelf: one group per level,
		// scrolling down to the next. Each group keeps its own reveal state,
		// so opening B1 does not unfold every other level at once.
		groups := map[string][]int{}
		for _, idx := range filtered {
			lv := strings.ToLower(a.readCatalog[idx].Level)
			if lv == "" {
				lv = "a1"
			}
			groups[lv] = append(groups[lv], idx)
		}
		for _, lv := range readLevels[1:] {
			idxs := groups[lv]
			if len(idxs) == 0 {
				continue
			}
			a.readLevelSection(c, tk, lv, idxs)
		}
		return
	}

	// A single level stays as one compact list with a 加载剩余 button.
	limit := a.readLimit
	if limit <= 0 {
		limit = 8
	}
	show := min(len(filtered), limit)
	a.readRows(c, tk, filtered[:show], uint64(a.readPageKey+1)*97+uint64(len(a.readLevel))*13+uint64(len(a.readQuery)))
	if show < len(filtered) {
		more := ui.Row(c).FillWidth().Center().PaddingTop(6)
		more.Children(func() {
			btn, clicked := tagButton(c, tk, "read-more",
				"加载剩余 "+itoa(len(filtered)-show)+" 条", lucide.ChevronDown())
			_ = btn
			if clicked {
				a.readLimit = len(filtered)
				a.moreAt = time.Now()
				c.Invalidate()
			}
		})
	}
}

// readLevelSection is one grade in the 全部 shelf: a tinted level badge,
// the grade's name, how many passages it holds and, beneath, the passages
// themselves. It is the same shape as the online listening groups so the
// two shelves read as one family.
func (a *App) readLevelSection(c *ui.Context, tk design.Palette, level string, idxs []int) {
	ink := levelInk(tk, level)
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Box(c).Height(30).PaddingX(10).Radius(9).Center().Shrink(0).
				Background(ink.tint).Children(func() {
				text(c, strings.ToUpper(level), 12, 700, ink.text(tk))
			})
			text(c, listenLevelNamesFull[level], design.SizeHeadline, 650, tk.Text)
			text(c, itoa(len(idxs))+" 篇", design.SizeCaption, 500, tk.Faint)
			ui.Spacer(c).Grow(1)
			if desc := listenLevelDescs[level]; desc != "" {
				text(c, desc, design.SizeMicro, 400, tk.Faint).MaxLines(1).Ellipsis("…")
			}
		})
		show := len(idxs)
		if !a.readLevelAll[level] && show > 8 {
			show = 8
		}
		a.readRows(c, tk, idxs[:show], uint64(a.readPageKey+1)*97+uint64(len(level))*13)
		if show < len(idxs) {
			more := ui.Row(c).FillWidth().Center().PaddingTop(2)
			more.Children(func() {
				btn, clicked := tagButton(c, tk, "readlvlmore:"+level,
					"加载剩余 "+itoa(len(idxs)-show)+" 条", lucide.ChevronDown())
				_ = btn
				if clicked {
					if a.readLevelAll == nil {
						a.readLevelAll = map[string]bool{}
					}
					a.readLevelAll[level] = true
					a.moreAt = time.Now()
					c.Invalidate()
				}
			})
		}
	})
}

// readRows lays out a run of passage rows. Both the single-level list and
// each 全部 group use it, so a passage looks the same wherever it appears.
func (a *App) readRows(c *ui.Context, tk design.Palette, idxs []int, run uint64) {
	ink := readColors(tk)
	list := card(c, tk).FillWidth().Padding(6).Gap(1)
	list.Children(func() {
		for n, idx := range idxs {
			idx := idx
			l := a.readCatalog[idx]
			rec := a.Prog.ReadingRecordOf(l.Slug)
			last := rec.At > 0 && a.Prog.LastReading == l.Slug
			readDone := rec.Ratio >= 0.98
			row := ui.ButtonBase(c).Key("read:" + l.Slug).FillWidth().Height(88).
				PaddingX(12).Radius(10).Row().AlignItems(ui.Center).Gap(12).
				Cursor(ui.CursorPointer)
			cur := a.readSlug != "" && a.readSlug == l.Slug
			bg := ui.Transparent
			if cur {
				bg = tk.Well
			} else if row.Hovered() {
				bg = tk.Well
			}
			row.Background(row.AnimateColor("bg", bg, design.Cross))
			pressPose(row)
			row.Label(l.Title)
			row.Children(func() {
				lvInk := levelInk(tk, l.Level)
				ui.Box(c).Width(42).Height(30).Radius(9).Center().Shrink(0).
					Background(lvInk.tint).Children(func() {
					text(c, strings.ToUpper(l.Level), 11, 700, lvInk.text(tk))
				})
				ui.Column(c).Grow(1).Basis(0).Gap(3).Children(func() {
					text(c, l.Title, design.SizeBody, 620, tk.Text).
						MaxLines(1).Ellipsis("…")
					if l.Excerpt != "" {
						text(c, l.Excerpt, design.SizeCaption, 400, tk.Muted).
							MaxLines(1).Ellipsis("…")
					}
					meta := itoa(l.Words) + " 词 · " + itoa(l.Questions) + " 题 · 约 " +
						itoa(max(1, (l.Words+129)/130)) + " 分钟"
					text(c, meta, design.SizeMicro, 400, tk.Faint)
					if rec.Ratio > 0.02 && !readDone {
						bar(c, tk, rec.Ratio, "read-row:"+l.Slug)
					}
				})
				if readDone {
					chip(c, tk, "已读完", lucide.Check(), tk.Success, tk.SuccessTint)
				} else if last && rec.Ratio > 0.01 {
					chip(c, tk, "继续 "+itoa(int(rec.Ratio*100+0.5))+"%", lucide.Play(),
						ink.text(tk), ink.tint)
				}
				if cur {
					ui.Icon(c, lucide.Check()).FontSize(16).TextColor(tk.Text)
				} else {
					ui.Icon(c, lucide.ChevronRight()).FontSize(16).TextColor(tk.Faint)
				}
			})
			if n < 8 {
				stagger(row, run, n)
			} else {
				a.moreReveal(c, row, n, 8)
			}
			if row.Clicked() {
				a.openReadingArticle(idx)
				c.Invalidate()
			}
		}
	})
}

// ---- article page ----------------------------------------------------------

func (a *App) readArticleMeta() (level, title string, words, questions int) {
	for _, l := range a.readCatalog {
		if l.Slug == a.readSlug {
			return l.Level, l.Title, l.Words, l.Questions
		}
	}
	if a.readLesson.Slug != "" {
		return a.readLesson.Level, a.readLesson.Title, a.readLesson.WordCount, len(a.readLesson.Questions)
	}
	return "", "", 0, 0
}

func (a *App) readArticlePage(c *ui.Context, tk design.Palette) {
	ink := readColors(tk)
	level, title, words, _ := a.readArticleMeta()
	if title == "" {
		if a.readLessonLoaded {
			title = a.readLesson.Title
			level = a.readLesson.Level
			words = a.readLesson.WordCount
		}
	}
	if a.readLessonBusy && !a.readLessonLoaded {
		ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).TrackScroll(&a.readDetailScroll).Children(func() {
			ui.Column(c).FillWidth().MaxWidth(780).PaddingX(28).PaddingTop(16).PaddingBottom(64).
				Gap(16).AlignSelf(ui.Center).Children(func() {
				a.readArticleHead(c, tk, ink, level, title, words, 0)
				a.loadingPanel(c, tk, ink, "正在打开文章…",
					"正文、理解题与朗读正在从 speecher.org 加载；用过的会缓存在本地，总量不超过 100 MB。")
				c.After(80 * time.Millisecond)
			})
		})
		return
	}
	if a.readLessonErr != "" && !a.readLessonLoaded {
		ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).TrackScroll(&a.readDetailScroll).Children(func() {
			ui.Column(c).FillWidth().MaxWidth(780).PaddingX(28).PaddingTop(16).PaddingBottom(64).
				Gap(16).AlignSelf(ui.Center).Children(func() {
				a.readArticleHead(c, tk, ink, level, title, words, 0)
				box := card(c, tk).FillWidth().Padding(24).Gap(10)
				box.Children(func() {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, lucide.AlertCircle()).FontSize(16).TextColor(tk.Error)
						text(c, "这篇文章没有打开", design.SizeCallout, 600, tk.Text)
					})
					text(c, a.readLessonErr, design.SizeCaption, 400, tk.Muted)
					btn, clicked := tagButton(c, tk, "read-again", "再试一次", lucide.RotateCw())
					btn.AlignSelf(ui.Start)
					if clicked && a.readSlug != "" {
						for i, l := range a.readCatalog {
							if l.Slug == a.readSlug {
								a.openReadingArticle(i)
								break
							}
						}
					}
					back, clickedBack := tagButton(c, tk, "read-back", "返回文章列表", lucide.ChevronLeft())
					back.AlignSelf(ui.Start)
					if clickedBack {
						a.readBack()
					}
				})
			})
		})
		return
	}

	ui.Scroll(c).Grow(1).Basis(0).MinHeight(0).TrackScroll(&a.readDetailScroll).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(780).PaddingX(28).PaddingTop(10).PaddingBottom(72).
			Gap(16).AlignSelf(ui.Center).Children(func() {

			a.readArticleHead(c, tk, ink, level, title, words, len(a.readLesson.Questions))
			a.readControls(c, tk, ink)
			if a.readAudioBusy || a.readAudioPlayer != nil || a.readAudioErr != "" {
				a.readAudioBar(c, tk, ink)
			}
			if a.readAudioErr != "" {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, lucide.AlertCircle()).FontSize(13).TextColor(tk.Error)
					text(c, a.readAudioErr, design.SizeCaption, 500, tk.Error)
				})
			}
			a.readPronStatusRow(c, tk, ink)
			a.readPassage(c, tk, ink)
			a.readPronMistakes(c, tk, ink)
			if len(a.readLesson.Questions) > 0 {
				a.readQuiz(c, tk, ink)
			}
			a.readNextCard(c, tk, ink)
		})
	})
	a.readApplyResume(c)
	if a.readResumeDone {
		a.readNoteProgress(c)
	} else {
		a.liveClock(c, liveReading, false)
	}
	if a.readSpeedOpen {
		a.readSpeedMenu(c, tk, ink)
	}
}

func (a *App) readArticleHead(c *ui.Context, tk design.Palette, ink listenInk,
	level, title string, words, questions int) {
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if level != "" {
				lvInk := levelInk(tk, level)
				ui.Box(c).Height(24).PaddingX(9).Radius(7).Center().Background(lvInk.tint).
					Children(func() {
						text(c, strings.ToUpper(level), 10, 700, lvInk.text(tk))
					})
			}
			if words > 0 {
				pill(c, tk, itoa(words)+" 词", nil, tk.Muted, tk.Well)
			}
			if words > 0 {
				pill(c, tk, "约 "+itoa(max(1, (words+129)/130))+" 分钟", lucide.Clock(), tk.Muted, tk.Well)
			}
			if questions > 0 {
				pill(c, tk, itoa(questions)+" 题", lucide.ListChecks(), tk.Muted, tk.Well)
			}
		})
		if title != "" {
			text(c, title, design.SizeTitle, 700, tk.Text).LineHeight(1.22)
		}
	})
}

func (a *App) readControls(c *ui.Context, tk design.Palette, ink listenInk) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
		// Article recording play/pause
		playing := a.readAudioPlayer != nil && a.readAudioPlayer.Playing()
		label := "听录音"
		ic := lucide.Play()
		if a.readAudioBusy {
			label = "加载中…"
		} else if playing {
			label = "暂停"
			ic = lucide.Pause()
		} else if a.readAudioPlayer != nil && a.readAudioPlayer.Position() > 0 {
			label = "继续"
		}
		play := tap(c).Key("read-audio").Height(36).PaddingX(14).Radius(10).
			Row().AlignItems(ui.Center).Gap(6).Cursor(ui.CursorPointer).
			Background(ink.text(tk))
		if a.readAudioBusy {
			play.Opacity(0.70)
		}
		if tk.Sketch {
			play.Shadow(1.5, 2, 0, 0, ui.RGBA(43, 43, 43, 0.22))
			skOutline(play, 9, withAlpha(tk.Ink, 0.82), 1.5, skSeed("read-audio")+1.3)
		}
		pressPose(play)
		play.Label(label)
		play.Children(func() {
			fg := ui.RGB(255, 255, 255)
			if tk.Dark {
				fg = ui.RGB(20, 22, 32)
			}
			if a.readAudioBusy {
				spinner(c, tk, fg, 12)
			} else {
				ui.Icon(c, ic).FontSize(13).TextColor(fg)
			}
			text(c, label, design.SizeCaption, 650, fg)
		})
		if play.Clicked() {
			a.readToggleAudio(c)
		}

		// Accent segmented
		accGroup := ui.Row(c).Padding(2).Radius(10).Background(tk.Well).Gap(1)
		if tk.Sketch {
			skOutline(accGroup, 10, withAlpha(tk.Ink, 0.42), 1.35, skSeed("read-acc")+1.7)
		}
		accGroup.Children(func() {
			for _, acc := range []string{"gb", "us"} {
				acc := acc
				on := a.readAudioAccent == acc
				lab := "英音"
				if acc == "us" {
					lab = "美音"
				}
				b := tap(c).Key("read-acc:" + acc).Height(28).PaddingX(10).Radius(8).
					Center().Cursor(ui.CursorPointer)
				if on {
					b.Background(tk.Surface)
				}
				b.Label(lab)
				pressPose(b)
				b.Children(func() {
					fg := pick(tk.Text, tk.Muted, on)
					text(c, lab, design.SizeMicro, 600, fg)
				})
				if b.Clicked() && !on {
					prev := a.readAudioAccent
					if prev == "" {
						prev = "gb"
					}
					a.readSwapAudio(c, prev, acc)
				}
			}
		})

		// 检查发音
		a.readPronButton(c, tk, ink)

		// Chinese toggle
		a.readModeToggle(c, tk, ink, "read-zh", "中文", lucide.Languages(),
			a.readShowZH, func() {
				a.readShowZH = !a.readShowZH
				if a.readShowZH {
					a.readEnsureZH()
				}
				c.Invalidate()
			})

		// Playback speed: only while a recording is being loaded or played,
		// and kept to its compact chip. It arrives with a small spring when
		// the player opens.
		if a.readAudioPlayer != nil || a.readAudioBusy {
			sp := tap(c).Key("read-speed").Height(36).PaddingX(10).Radius(10).
				Row().AlignItems(ui.Center).Gap(3).Cursor(ui.CursorPointer)
			spBg := tk.Well
			if a.readSpeedOpen {
				spBg = tk.Raised
			} else if sp.Hovered() {
				spBg = hoverWash(tk)
			}
			sp.Background(sp.AnimateColor("bg", spBg, design.Cross))
			if tk.Sketch {
				col := withAlpha(tk.Ink, 0.42)
				if a.readSpeedOpen {
					col = withAlpha(ink.text(tk), 0.6)
				}
				skOutline(sp, 10, col, 1.35, skSeed("read-speed")+2.1)
			}
			sp.Label("播放速度")
			smallTip(c, tk, sp, "播放速度")
			pressPose(sp)
			sp.Children(func() {
				text(c, speedText(a.readAudioSpeed), design.SizeCaption, 650, tk.Text)
				ui.Icon(c, lucide.ChevronDown()).FontSize(10).TextColor(tk.Faint)
			})
			design.Enter(c, sp, "speed-in", ui.Pose{Y: 4, Scale: 0.9, Fade: 1}, design.Settle)
			if sp.Clicked() {
				if a.readSpeedOpen {
					a.readSpeedOpen = false
				} else {
					a.readSpeedOpen = true
					a.readSpeedAt = sp.Bounds()
					a.readSpeedAt0 = time.Now()
				}
				c.Invalidate()
			}
		}

		// 朗读跟随: the passage lights word by word as the recording plays.
		a.readModeToggle(c, tk, ink, "read-follow", "朗读跟随", lucide.Highlighter(),
			a.Prog.Settings.ListenFollow, func() {
				a.Prog.Settings.ListenFollow = !a.Prog.Settings.ListenFollow
				a.save()
				c.Invalidate()
			})

		ui.Spacer(c).Grow(1)

		// Font size
		fontGroup := ui.Row(c).Padding(2).Radius(10).Background(tk.Well).Gap(1)
		if tk.Sketch {
			skOutline(fontGroup, 10, withAlpha(tk.Ink, 0.42), 1.35, skSeed("read-font")+1.4)
		}
		fontGroup.Children(func() {
			sm := tap(c).Key("read-font-sm").Width(32).Height(28).Radius(8).Center().
				Cursor(ui.CursorPointer)
			sm.Label("缩小字号")
			smallTip(c, tk, sm, "缩小字号")
			pressPose(sm)
			sm.Children(func() {
				text(c, "A−", 12, 600, pick(tk.Muted, tk.Faint, a.readFont <= -1))
			})
			if sm.Clicked() && a.readFont > -1 {
				a.readFont--
				c.Invalidate()
			}
			lg := tap(c).Key("read-font-lg").Width(32).Height(28).Radius(8).Center().
				Cursor(ui.CursorPointer)
			lg.Label("放大字号")
			smallTip(c, tk, lg, "放大字号")
			pressPose(lg)
			lg.Children(func() {
				text(c, "A+", 12, 600, pick(tk.Muted, tk.Faint, a.readFont >= 1))
			})
			if lg.Clicked() && a.readFont < 1 {
				a.readFont++
				c.Invalidate()
			}
		})
	})
}

// readSpeedMenu lists the playback speeds for the article recording, in a
// small sheet under the speed chip, like the listening player's own menu.
func (a *App) readSpeedMenu(c *ui.Context, tk design.Palette, ink listenInk) {
	winW, winH := c.Size()
	const rowH = float32(34)
	pw := float32(150)
	ph := float32(len(listenSpeedChoices))*rowH + 12
	x := min(max(a.readSpeedAt.X, 12), max(12, winW-pw-12))
	y := a.readSpeedAt.Y + a.readSpeedAt.H + 6
	if y+ph > winH-12 {
		y = max(12, a.readSpeedAt.Y-ph-6)
	}
	if c.KeyDown(ui.KeyEscape) {
		a.readSpeedOpen = false
		return
	}
	sheetScrim(c, tk, false, false, func() { a.readSpeedOpen = false })
	ui.Overlay(c, func() {
		k := windowIn(a.readSpeedAt0, time.Time{}, false)
		panel := ui.Column(c).Absolute().Left(x).Top(y).Width(pw).
			Radius(design.RadiusPanel).Modal()
		panel.OnClick(func() {})
		windowSurface(c, tk, panel, k, false)
		panel.Children(func() {
			ui.Column(c).FillWidth().Padding(6).Gap(1).Children(func() {
				for i, sp := range listenSpeedChoices {
					sp := sp
					active := a.readAudioSpeed == sp
					row := ui.ButtonBase(c).Key("readspeed:" + itoa(i)).FillWidth().
						Height(rowH).PaddingX(10).Radius(8).Row().AlignItems(ui.Center).
						Gap(8).Cursor(ui.CursorPointer)
					bg := ui.Transparent
					if active {
						bg = tk.Well
					} else if row.Hovered() {
						bg = tk.Well
					}
					row.Background(row.AnimateColor("bg", bg, design.Cross))
					row.Label(speedText(sp))
					row.Children(func() {
						text(c, speedText(sp), design.SizeCaption, pickN(500, 650, active), tk.Text)
						ui.Spacer(c).Grow(1)
						if active {
							ui.Icon(c, lucide.Check()).FontSize(13).TextColor(ink.text(tk))
						}
					})
					if row.Clicked() {
						a.readSpeedOpen = false
						a.setReadSpeed(sp)
						c.Invalidate()
					}
				}
			})
		})
	})
}

// setReadSpeed changes how fast the article recording plays, keeping the
// pitch, and applies it to the open player at once.
func (a *App) setReadSpeed(s float64) {
	if !validSpeed(s) {
		return
	}
	a.readAudioSpeed = s
	if p := a.readAudioPlayer; p != nil {
		p.SetSpeed(s)
	}
}

func (a *App) readModeToggle(c *ui.Context, tk design.Palette, ink listenInk,
	key, label string, icon *ui.SVG, active bool, act func()) {
	b := tap(c).Key(key).Height(36).PaddingX(12).Radius(10).Row().AlignItems(ui.Center).
		Gap(6).Cursor(ui.CursorPointer)
	bg := tk.Well
	fg := tk.Muted
	if active {
		bg = ink.tint
		fg = ink.text(tk)
	} else if b.Hovered() {
		bg = hoverWash(tk)
	}
	b.Background(b.AnimateColor("bg", bg, design.Cross))
	if tk.Sketch {
		col := withAlpha(tk.Ink, 0.42)
		if active {
			col = withAlpha(ink.text(tk), 0.58)
		}
		skOutline(b, 10, col, 1.35, skSeed(key)+2.4)
	}
	b.Label(label)
	pressPose(b)
	b.Children(func() {
		ui.Icon(c, icon).FontSize(13).TextColor(fg)
		text(c, label, design.SizeCaption, 600, fg)
	})
	if b.Clicked() {
		act()
	}
}

// readAudioBar is the slim progress line under the controls.
func (a *App) readAudioBar(c *ui.Context, tk design.Palette, ink listenInk) {
	dur := a.readAudioDur
	pos := a.readAudioPos
	if p := a.readAudioPlayer; p != nil {
		pos = p.Position()
		if d := p.Duration(); d > 0 {
			dur = d
		}
	}
	frac := float32(0)
	if dur > 0 {
		frac = float32(pos) / float32(dur)
	}
	frac = min(1, max(0, frac))
	ui.Column(c).FillWidth().Gap(4).Children(func() {
		track := ui.Box(c).FillWidth().Height(18).Center().Cursor(ui.CursorPointer)
		bh := float32(4)
		if tk.Sketch {
			bh = 6
		}
		track.Children(func() {
			rail := ui.Box(c).FillWidth().Height(bh).Radius(bh / 2).Background(tk.Well)
			if tk.Sketch {
				rail = skBarTrack(rail, tk, 3, skSeed("read-rail"))
			}
			rail.Children(func() {
				fill := ui.Box(c).Height(bh).Radius(bh / 2).WidthPercent(frac * 100).
					Background(ink.bright)
				if tk.Sketch {
					fill = skBarFill(fill, tk, 3, 4.6)
				}
				fill.Children(func() {
					knob := ui.Box(c).Absolute().Right(-5).Top(-4).Size(14, 14).Radius(7).
						Background(ink.bright).Border(2, tk.Surface).PassThrough()
					if tk.Sketch {
						knob.Border(0, ui.Transparent)
						skOutline(knob, 7, withAlpha(tk.Ink, 0.72), 1.4, 5.8)
					}
				})
			})
		})
		if x, _, ok := track.PointerPosition(); ok && track.Pressed() && dur > 0 {
			if w := track.Bounds().W; w > 0 {
				a.readSeek(min(1, max(0, x/w)))
			}
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			if a.readAudioBusy {
				spinner(c, tk, tk.Faint, 11)
				text(c, "正在加载录音…", 11, 500, tk.Faint)
			} else {
				text(c, clockOf(pos), 11, 500, tk.Faint)
			}
			ui.Spacer(c).Grow(1)
			text(c, clockOf(dur), 11, 500, tk.Faint)
		})
	})
}

// readFontSize is the body size for the chosen text scale.
func (a *App) readFontSize() float32 {
	switch a.readFont {
	case -1:
		return 14
	case 1:
		return 19
	}
	return 16
}

// readPassage is the article itself, in the paragraph shape the lesson gives
// it. Every word stays a click target: hovering washes it in the app accent
// and turns the pointer into a hand, and only the click opens the lookup card.
// In the bilingual reading each Chinese paragraph sits directly under the
// English paragraph it belongs to, so the two read as one pair.
func (a *App) readPassage(c *ui.Context, tk design.Palette, ink listenInk) {
	fs := a.readFontSize()
	marks := a.readPron.marks
	box := card(c, tk).FillWidth().Padding(24).Gap(14)
	box.Children(func() {
		if a.readShowZH && a.readZHBusy && len(a.readZH) == 0 {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				spinner(c, tk, ink.text(tk), 12)
				text(c, "正在翻译全文…", design.SizeMicro, 500, tk.Faint)
			})
		}
		base := 0
		follow := a.Prog.Settings.ListenFollow
		pos := a.readFollowPos()
		tl := a.readFollowTL
		frac := a.readFollowFrac()
		totalW := float32(0)
		for _, para := range a.readParas {
			for _, word := range strings.Fields(para) {
				totalW += readFollowWeight(word)
			}
		}
		baseW := float32(0)
		for i, para := range a.readParas {
			i, para := i, para
			words := strings.Fields(para)
			ui.Column(c).FillWidth().Gap(5).Children(func() {
				switch {
				case len(marks) > 0:
					a.readPassageMarked(c, tk, para, fs, "readw:"+itoa(i), base, marks)
				case follow && tl != nil:
					a.readPassageTimed(c, tk, ink, para, fs, "readw:"+itoa(i), base, tl, pos)
				case follow:
					a.readPassageFollow(c, tk, ink, para, fs, "readw:"+itoa(i), baseW, totalW, frac)
				default:
					a.englishLineClickLead(c, tk, para, fs, 400, tk.Text, "readw:"+itoa(i), 1.64)
				}
				if a.readShowZH && i < len(a.readZH) && a.readZH[i] != "" {
					line := ui.Box(c).FillWidth().Padding(0, 2).Children(func() {
						text(c, a.readZH[i], fs-3, 400, tk.Muted).LineHeight(1.55)
					})
					line.Translate(0, 0)
					stagger(line, uint64(i+1), 0)
				}
			})
			for _, word := range words {
				baseW += readFollowWeight(word)
			}
			base += len(words)
		}
	})
	_ = ink
}

// readFollowWeight is how much of the recording a word takes up in the
// reading pages' word-by-word follow: roughly its length plus the gap after.
func readFollowWeight(word string) float32 {
	if n := len([]rune(word)); n > 0 {
		return float32(n) + 1
	}
	return 1
}

// readFollowFrac is how far the article recording has played, from 0 to 1.
func (a *App) readFollowFrac() float32 {
	dur, pos := a.readAudioDur, a.readAudioPos
	if p := a.readAudioPlayer; p != nil {
		pos = p.Position()
		if d := p.Duration(); d > 0 {
			dur = d
		}
	}
	if dur <= 0 {
		return 0
	}
	return min(1, max(0, float32(pos)/float32(dur)))
}

// readFollowPos is where the article recording is right now.
func (a *App) readFollowPos() time.Duration {
	if p := a.readAudioPlayer; p != nil {
		return p.Position()
	}
	return a.readAudioPos
}

// readPassageTimed draws one paragraph with the 朗读跟随 wash driven by the
// recording's word timeline. The recording goes straight into the passage,
// and pauses between sentences do not advance the timeline, so the wash
// lands on the word the voice is actually saying. Every word keeps its
// lookup click.
func (a *App) readPassageTimed(c *ui.Context, tk design.Palette, ink listenInk, para string, fs float32,
	key string, base int, tl *followTimeline, pos time.Duration) {
	wash := func(e ui.Element, lookupKey string, lit float32) ui.Element {
		bg := ui.Transparent
		switch {
		case a.lookupOn && a.lookupClick && a.lookupKey == lookupKey:
			bg = withAlpha(tk.Accent, 0.24)
		case e.Hovered():
			bg = withAlpha(tk.Accent, 0.14)
		case lit > 0:
			bg = withAlpha(ink.bright, 0.30*lit)
		}
		return e.Radius(4).Padding(1, 2).Background(e.AnimateColor("follow-wash", bg, design.Cross))
	}
	litOf := func(gi int) float32 {
		return tl.litFlat(gi, pos)
	}
	row := ui.Row(c).FillWidth().Wrap().AlignItems(ui.Start).AlignContent(ui.Start).Gap(fs * 0.28)
	row.Children(func() {
		fields := strings.Fields(para)
		for i := 0; i < len(fields); {
			if n, hit, ok := domain.ResolvePhrase(fields[i:]); ok {
				var lit float32
				for k := 0; k < n; k++ {
					lit += litOf(base + i + k)
				}
				lit /= float32(n)
				span := strings.Join(fields[i:i+n], " ")
				lookupKey := key + ":" + itoa(i)
				w := text(c, span, fs, 400, tk.Text).LineHeight(1.64).Key(key + ":fw" + itoa(i))
				w = a.clickHit(c, tk, hit, lookupKey, w)
				w = wash(w, lookupKey, lit)
				i += n
				continue
			}
			lookupKey := key + ":" + itoa(i)
			w := text(c, fields[i], fs, 400, tk.Text).LineHeight(1.64).Key(key + ":fw" + itoa(i))
			w = a.clickWord(c, tk, fields[i], lookupKey, w)
			w = wash(w, lookupKey, litOf(base+i))
			i++
		}
	})
}

// readPassageFollow draws one paragraph with the 朗读跟随 wash: words the
// recording has already passed keep a soft accent background, the word being
// said is filling in, and words still ahead stay plain. Every word keeps the
// lookup click it has in plain reading.
func (a *App) readPassageFollow(c *ui.Context, tk design.Palette, ink listenInk, para string, fs float32,
	key string, baseW, totalW, frac float32) {
	target := frac * totalW
	wsum := baseW
	litOf := func(word string) float32 {
		ww := readFollowWeight(word)
		lit := (target - wsum) / ww
		wsum += ww
		return min(1, max(0, lit))
	}
	wash := func(e ui.Element, lookupKey string, lit float32) ui.Element {
		bg := ui.Transparent
		switch {
		case a.lookupOn && a.lookupClick && a.lookupKey == lookupKey:
			bg = withAlpha(tk.Accent, 0.24)
		case e.Hovered():
			bg = withAlpha(tk.Accent, 0.14)
		case lit > 0:
			bg = withAlpha(ink.bright, 0.30*lit)
		}
		return e.Radius(4).Padding(1, 2).
			Background(e.AnimateColor("follow-wash", bg, design.Cross))
	}
	row := ui.Row(c).FillWidth().Wrap().AlignItems(ui.Start).AlignContent(ui.Start).Gap(fs * 0.28)
	row.Children(func() {
		fields := strings.Fields(para)
		for i := 0; i < len(fields); {
			if n, hit, ok := domain.ResolvePhrase(fields[i:]); ok {
				var lit float32
				for _, f := range fields[i : i+n] {
					lit += litOf(f)
				}
				lit /= float32(n)
				span := strings.Join(fields[i:i+n], " ")
				lookupKey := key + ":" + itoa(i)
				w := text(c, span, fs, 400, tk.Text).LineHeight(1.64).Key(key + ":fw" + itoa(i))
				w = a.clickHit(c, tk, hit, lookupKey, w)
				w = wash(w, lookupKey, lit)
				i += n
				continue
			}
			lookupKey := key + ":" + itoa(i)
			lit := litOf(fields[i])
			w := text(c, fields[i], fs, 400, tk.Text).LineHeight(1.64).Key(key + ":fw" + itoa(i))
			w = a.clickWord(c, tk, fields[i], lookupKey, w)
			w = wash(w, lookupKey, lit)
			i++
		}
	})
}

// readPassageMarked draws one paragraph word by word with the pronunciation
// check's verdict painted on each word: green for words read right, red for
// wrong ones with a wavy underline, faded for words not read. Every word is
// still a lookup target.
func (a *App) readPassageMarked(c *ui.Context, tk design.Palette, para string, fs float32,
	key string, base int, marks []pronMark) {
	row := ui.Row(c).FillWidth().Wrap().AlignItems(ui.Start).AlignContent(ui.Start).Gap(fs * 0.28)
	okRGB, badRGB := ui.Color(ui.RGB(0, 163, 131)), ui.Color(ui.RGB(230, 57, 85))
	okFg, badFg := ui.RGB(0, 120, 95), ui.RGB(194, 33, 60)
	if tk.Dark {
		okRGB, badRGB = ui.RGB(0, 212, 170), ui.RGB(255, 77, 106)
		okFg, badFg = ui.RGB(0, 212, 170), ui.RGB(255, 77, 106)
	}
	row.Children(func() {
		for j, word := range strings.Fields(para) {
			w := text(c, word, fs, 400, tk.Text).LineHeight(1.64)
			w = a.clickWord(c, tk, word, key+":"+itoa(j), w)
			gi := base + j
			if gi >= len(marks) {
				continue
			}
			m := marks[gi]
			switch m.kind {
			case 'o':
				alpha := float32(0.14)
				if w.Hovered() {
					alpha = 0.24
				}
				w = w.TextColor(okFg).Radius(4).Padding(1, 2).Background(withAlpha(okRGB, alpha))
			case 'w':
				alpha := float32(0.14)
				if w.Hovered() {
					alpha = 0.24
				}
				w = w.TextColor(badFg).Radius(4).Padding(1, 2).Background(withAlpha(badRGB, alpha)).
					WavyUnderline().DecorationColor(badFg).DecorationThickness(1.3)
			case 'm':
				w = w.TextColor(tk.Faint).Opacity(0.65).Radius(4).Padding(1, 2)
			}
		}
	})
}

// readQuiz is the comprehension questions below the passage. Like the
// listening quiz, it checks once and marks right and wrong in place; here
// the cards live in the page rather than in a sheet.
func (a *App) readQuiz(c *ui.Context, tk design.Palette, ink listenInk) {
	qs := a.readLesson.Questions
	right, answered := 0, 0
	for i, q := range qs {
		if i < len(a.readAnswers) && a.readAnswers[i] >= 0 {
			answered++
			if a.readAnswers[i] == q.Correct {
				right++
			}
		}
	}
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
		text(c, "理解题", design.SizeHeadline, 650, tk.Text)
		text(c, itoa(len(qs))+" 题", design.SizeCaption, 500, tk.Faint)
		ui.Spacer(c).Grow(1)
		if a.readChecked {
			pill(c, tk, "答对 "+itoa(right)+" / "+itoa(len(qs)),
				lucide.CircleCheck(), tk.Success, tk.SuccessTint)
		} else {
			text(c, "已答 "+itoa(answered)+" / "+itoa(len(qs)), design.SizeCaption, 500, tk.Faint)
		}
	})
	cardBox := card(c, tk).FillWidth().Padding(18).Gap(18)
	cardBox.Children(func() {
		for qi, q := range qs {
			qi, q := qi, q
			sel := -1
			if qi < len(a.readAnswers) {
				sel = a.readAnswers[qi]
			}
			ui.Column(c).FillWidth().Gap(8).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(10).Children(func() {
					ui.Box(c).Width(26).Height(24).Radius(8).Center().Shrink(0).
						Background(ink.tint).Children(func() {
						text(c, fmt.Sprintf("%02d", qi+1), 10, 700, ink.text(tk))
					})
					text(c, q.Prompt, design.SizeBody, 600, tk.Text).Grow(1).Basis(0)
				})
				ui.Column(c).FillWidth().Gap(6).PaddingLeft(36).Children(func() {
					for ci, choice := range q.Choices {
						ci, choice := ci, choice
						row := ui.ButtonBase(c).Key(fmt.Sprintf("readq:%d:%d", qi, ci)).
							FillWidth().Height(42).PaddingX(12).Radius(10).
							Row().AlignItems(ui.Center).Gap(10).Cursor(ui.CursorPointer)
						row.Label(choice)
						chosen := sel == ci
						bg := tk.Well
						border := ui.Transparent
						fg := tk.Text
						mark := ""
						switch {
						case a.readChecked && ci == q.Correct:
							bg, border, fg = tk.SuccessTint, tk.Success, tk.Text
							mark = "correct"
						case a.readChecked && chosen && ci != q.Correct:
							bg, border, fg = tk.ErrorTint, tk.Error, tk.Text
							mark = "wrong"
						case chosen:
							bg, border = withAlpha(ink.bright, 0.16), ink.bright
						case row.Hovered() && !a.readChecked:
							bg = hoverWash(tk)
						}
						row.Background(row.AnimateColor("bg", bg, design.Cross))
						row.BorderColor(row.AnimateColor("border", border, design.Cross))
						row.Border(1, ui.Transparent)
						if tk.Sketch {
							col := withAlpha(tk.Ink, 0.38)
							switch {
							case a.readChecked && ci == q.Correct:
								col = withAlpha(tk.Success, 0.78)
							case a.readChecked && chosen:
								col = withAlpha(tk.Error, 0.78)
							case chosen:
								col = withAlpha(ink.bright, 0.75)
							}
							skOutline(row, 10, col, 1.35, skSeed("readq:"+itoa(qi)+":"+itoa(ci))+0.6)
						}
						pressPose(row)
						row.Children(func() {
							ui.Box(c).Size(24, 24).Radius(12).Center().Shrink(0).
								Background(pick(tk.Surface, border, border != ui.Transparent)).
								Children(func() {
									switch mark {
									case "correct":
										ui.Icon(c, lucide.Check()).FontSize(12).TextColor(tk.Success)
									case "wrong":
										ui.Icon(c, lucide.X()).FontSize(12).TextColor(tk.Error)
									default:
										text(c, string(rune('A'+ci)), 10, 700,
											pick(tk.Muted, ink.text(tk), chosen))
									}
								})
							text(c, choice, design.SizeCaption, 500, fg).Grow(1).Basis(0)
						})
						if row.Clicked() && !a.readChecked {
							if qi >= len(a.readAnswers) {
								a.readAnswers = make([]int, len(qs))
								for j := range a.readAnswers {
									a.readAnswers[j] = -1
								}
							}
							a.readAnswers[qi] = ci
							a.touchLiveClock()
							c.Invalidate()
						}
					}
				})
			})
		}

		// Footer
		hairline(c, tk)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			if a.readChecked {
				msg := "答对 " + itoa(right) + " / " + itoa(len(qs))
				if right == len(qs) {
					msg = "全部答对 · 很好"
				}
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, lucide.Sparkles()).FontSize(14).TextColor(tk.Success)
					text(c, msg, design.SizeCallout, 650, tk.Text)
				})
				ui.Spacer(c).Grow(1)
				btn, clicked := tagButton(c, tk, "read-again-quiz", "重新作答", lucide.RotateCcw())
				_ = btn
				if clicked {
					for i := range a.readAnswers {
						a.readAnswers[i] = -1
					}
					a.readChecked = false
					a.readCheckedAt = time.Time{}
					c.Invalidate()
				}
			} else {
				if answered < len(qs) {
					text(c, "还有 "+itoa(len(qs)-answered)+" 题没选，全部选好后再查看答案",
						design.SizeCaption, 500, tk.Faint)
				} else {
					text(c, "全部选好了，可以查看答案", design.SizeCaption, 500, tk.Faint)
				}
				ui.Spacer(c).Grow(1)
				btn, clicked := primary(c, tk, "查看答案", answered == len(qs))
				_ = btn
				if clicked && answered == len(qs) {
					a.readChecked = true
					a.readCheckedAt = time.Now()
					a.touchLiveClock()
					c.Invalidate()
				}
			}
		})
	})
}

// readNextCard offers the next passage in the catalogue and a quiet way
// back to the shelf.
func (a *App) readNextCard(c *ui.Context, tk design.Palette, ink listenInk) {
	prev, next := -1, -1
	for i, l := range a.readCatalog {
		if l.Slug == a.readSlug {
			if i > 0 {
				prev = i - 1
			}
			if i+1 < len(a.readCatalog) {
				next = i + 1
			}
			break
		}
	}
	side := func(open int, key, head, tip string, alignEnd bool, icon *ui.SVG) {
		l := a.readCatalog[open]
		btn := ui.ButtonBase(c).Key(key+":"+l.Slug).Grow(1).Basis(0).Height(52).
			PaddingX(14).Radius(12).Row().AlignItems(ui.Center).Gap(10).
			Cursor(ui.CursorPointer).Background(tk.Surface).Border(1, tk.Border)
		if btn.Hovered() {
			btn.Background(btn.AnimateColor("bg", hoverWash(tk), design.Cross))
		}
		pressPose(btn)
		btn.Label(tip)
		btn.Children(func() {
			if !alignEnd {
				ui.Icon(c, icon).FontSize(16).TextColor(ink.text(tk))
			}
			col := ui.Column(c).Grow(1).Basis(0).Gap(1)
			if alignEnd {
				col.AlignItems(ui.End)
			}
			col.Children(func() {
				text(c, head+" · "+strings.ToUpper(l.Level), design.SizeMicro, 600, tk.Faint)
				text(c, l.Title, design.SizeCaption, 600, tk.Text).MaxLines(1).Ellipsis("…")
			})
			if alignEnd {
				ui.Icon(c, icon).FontSize(16).TextColor(ink.text(tk))
			}
		})
		if btn.Clicked() {
			a.openReadingArticle(open)
			c.Invalidate()
		}
	}
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
		if prev >= 0 {
			side(prev, "read-prev", "上一篇", "上一篇", false, lucide.ChevronLeft())
		} else {
			ui.Spacer(c).Grow(1)
		}
		back, clickedBack := iconButton(c, tk, lucide.BookOpen(), 15, 40, tk.Muted)
		smallTip(c, tk, back, "返回文章列表")
		if clickedBack {
			a.readBack()
		}
		if next >= 0 {
			side(next, "read-next", "下一篇", "下一篇文章", true, lucide.ChevronRight())
		} else {
			ui.Spacer(c).Grow(1)
		}
	})
}

// debugLoadReadingCatalog fills the reading catalogue synchronously for the
// screenshot harness, so a still frame of the shelf has rows.
func (a *App) debugLoadReadingCatalog() {
	if len(a.readCatalog) > 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	if cat, err := speecher.ReadingLibrary(ctx); err == nil && cat != nil {
		a.readCatalog = cat.Lessons
		a.readCatalogLoaded = true
		if a.readLevel == "" {
			a.readLevel = "a1"
		}
	}
}

// debugOpenReadingPron opens the first article with a sample pronunciation
// verdict painted on it for the screenshot harness.
func (a *App) debugOpenReadingPron() {
	a.debugOpenReading()
	p := &a.readPron
	tokens := strings.Fields(a.readLesson.Body)
	if len(tokens) == 0 {
		return
	}
	p.tokens = tokens
	ops := make([]speecher.PronOp, 0, len(tokens))
	for i, tok := range tokens {
		op := speecher.PronOp{T: "ok", Want: tok, Got: tok}
		switch i {
		case 3:
			op = speecher.PronOp{T: "wrong", Want: tok, Got: "block"}
		case 8:
			op = speecher.PronOp{T: "miss", Want: tok}
		}
		ops = append(ops, op)
	}
	p.ops = ops
	p.marks = buildPronMarks(ops)
	p.res = speecher.PronResult{Total: len(tokens), Correct: len(tokens) - 2, Wrong: 1, Missing: 1, Ops: ops}
	p.hasRes = true
	p.hasScore = true
	p.phase = pronPhaseDone
	p.times = map[int][2]float64{3: {1.2, 1.6}}
	p.takes = []pronTake{{start: 0, dur: 4, from: 0, to: len(tokens)}}
	p.takeSec = 4
}

// debugOpenReading loads the catalogue and the first A1 article
// synchronously, for the screenshot harness so a still frame has content.
func (a *App) debugOpenReading() {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	a.debugLoadReadingCatalog()
	if len(a.readCatalog) == 0 {
		return
	}
	idx := 0
	for i, l := range a.readCatalog {
		if l.Level == "a1" {
			idx = i
			break
		}
	}
	l := a.readCatalog[idx]
	a.readSlug = l.Slug
	a.readView = 1
	a.readDir = 0
	a.readPageKey++
	a.readLesson = speecher.Lesson{Slug: l.Slug, Level: l.Level, Title: l.Title}
	if lesson, err := speecher.FetchLesson(ctx, l.Slug); err == nil {
		a.applyReadLesson(lesson)
	} else {
		a.readLessonErr = err.Error()
	}
}

// ensure audio import is used (the player type is shared with listening).
var _ *audio.Player
