package views

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"lilt/internal/listening"
	"lilt/internal/speecher"
)

// Importing a listening article from a file: the open-file picker and the
// file drop share one path from "the learner chose files" to the stored
// article, so a dropped file and a picked file behave exactly alike.

type listenFilePickResult struct {
	paths []string
	err   error
}

func defaultImportDir() string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		for _, name := range []string{"Downloads", "Documents"} {
			if p := filepath.Join(home, name); dirExists(p) {
				return p
			}
		}
		return home
	}
	return "."
}

func dirExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

// pickImportFiles opens the native picker for article files. The dialog
// blocks its own goroutine, so the answer comes back on listenFileCh and
// pollListenExtras picks it up without freezing the page.
func (a *App) pickImportFiles() {
	if a.listenFilePicking {
		return
	}
	ch := make(chan listenFilePickResult, 1)
	a.listenFilePicking = true
	a.listenFileCh = ch
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title:       "导入文章",
			Message:     "选择文章、字幕、词表，或 Word / Excel / EPUB 文档",
			DefaultPath: defaultImportDir(),
			ButtonLabel: "导入",
			Filters: []mygo.FileFilter{
				{Name: "文章、字幕、词表与文档", Extensions: listening.ImportFilters()},
				{Name: "所有文件", Extensions: []string{"*"}},
			},
			Multiple: true,
		})
		ch <- listenFilePickResult{paths: paths, err: err}
	}()
}

// pollImportFiles takes the picker's answer. With the editor open the first
// file fills the form for a look, and any others import straight away;
// otherwise every file joins the list with the same entrance animation.
func (a *App) pollImportFiles(c *ui.Context) {
	if a.listenFileCh != nil {
		select {
		case r := <-a.listenFileCh:
			a.listenFileCh = nil
			a.listenFilePicking = false
			if r.err != nil {
				a.noteNow("没有完成：" + r.err.Error())
			} else if len(r.paths) > 0 {
				if a.listenImportOpen {
					a.loadImportFilesInSheet(r.paths)
				} else {
					a.importFilePaths(r.paths, false)
				}
				c.Invalidate()
			}
		default:
		}
	}
	if a.listenFilePicking {
		c.After(70 * time.Millisecond)
	}
}

// loadImportFilesInSheet reads files into the editor: the first becomes the
// article being edited, remaining ones are imported directly so a batch
// pick is not lost.
func (a *App) loadImportFilesInSheet(paths []string) {
	if len(paths) == 0 {
		return
	}
	first := paths[0]
	title, body, err := listening.ParseImportFile(first)
	if err != nil {
		a.listenImportErr = err.Error()
		a.listenImportHint = ""
		return
	}
	if strings.TrimSpace(a.listenImportTitle) == "" || a.listenImportTitle == a.listenImportAuto {
		a.listenImportTitle = title
		a.listenImportAuto = title
	}
	a.listenImportBody = body
	a.listenImportSource = filepath.Base(first)
	a.listenImportErr = ""
	a.listenImportHint = "已读取 " + a.listenImportSource + " · " +
		itoa(len(speecher.SplitSentences(body))) + " 句"
	a.listenImportLoadedAt = time.Now()
	a.listenImportFocus = false
	if len(paths) > 1 {
		n, _ := a.importFilePaths(paths[1:], false)
		if n > 0 {
			a.listenImportHint += " · 另外 " + itoa(n) + " 个文件已直接导入"
		}
	}
}

// importFilePaths parses each path and stores it as an imported article.
// One unreadable file never stops the others; the caller reports the
// counts. It returns how many were stored, their titles and the errors.
func (a *App) importFilePaths(paths []string, openFirst bool) (int, []string) {
	n := 0
	firstID := ""
	var titles []string
	var errs []string
	for _, p := range paths {
		info, err := os.Stat(p)
		if err != nil || info.IsDir() {
			continue
		}
		title, body, err := listening.ParseImportFile(p)
		if err != nil {
			errs = append(errs, filepath.Base(p)+"："+err.Error())
			continue
		}
		it, err := listening.AddImportSource(title, body, filepath.Base(p))
		if err != nil {
			errs = append(errs, filepath.Base(p)+"："+err.Error())
			continue
		}
		if firstID == "" {
			firstID = it.ID
		}
		titles = append(titles, it.Title)
		n++
	}
	if n > 0 {
		a.refreshImports()
		a.listenImportAll = false
		a.listenImpQuery = ""
		if openFirst && firstID != "" {
			for i, imp := range a.listenImports {
				if imp.ID == firstID {
					a.listenOpen(listenBookImports, i)
					break
				}
			}
		}
	}
	switch {
	case n == 1:
		a.noteNow("已导入《" + titles[0] + "》")
	case n > 1:
		msg := "已导入 " + itoa(n) + " 篇文章"
		if len(errs) > 0 {
			msg += "，" + itoa(len(errs)) + " 个文件未能导入"
		}
		a.noteNow(msg)
	case len(errs) > 0:
		a.noteNow("导入失败：" + errs[0])
	}
	return n, errs
}

// pasteImportClipboard fills the editor from the clipboard's text.
func (a *App) pasteImportClipboard(c *ui.Context) {
	txt := strings.TrimSpace(c.ReadClipboard())
	if txt == "" {
		a.listenImportErr = "剪贴板里没有文字，请先复制一段英文"
		a.listenImportHint = ""
		return
	}
	a.listenImportBody = txt
	a.listenImportErr = ""
	a.listenImportSource = ""
	a.listenImportAuto = ""
	a.listenImportHint = "已从剪贴板粘贴 · " + itoa(len(speecher.SplitSentences(txt))) + " 句"
	a.listenImportLoadedAt = time.Now()
	a.listenImportFocus = false
}
