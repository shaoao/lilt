package listening

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"
)

func zipOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestParseImportFileFormats(t *testing.T) {
	cases := []struct {
		name  string
		file  string
		data  []byte
		title string
		want  []string
	}{
		{
			name: "txt", file: "My_Story.txt",
			data:  []byte("Last summer I visited a small town.\r\nIt was quiet and green.\n\nI want to go back."),
			title: "My Story",
			want:  []string{"Last summer I visited a small town.", "It was quiet and green.", "I want to go back."},
		},
		{
			name: "markdown", file: "notes.md",
			data:  []byte("# A Walk\n\n**The** sun was _warm_. See [the river](https://example.com).\n\n- First boat.\n- Second boat."),
			title: "notes",
			want:  []string{"A Walk", "The sun was warm. See the river.", "First boat.", "Second boat."},
		},
		{
			name: "html", file: "page.html",
			data:  []byte("<html><head><title>River Page</title><style>.x{color:red}</style></head><body><script>alert(1)</script><h1>River</h1><p>Hello &amp; welcome to the river.</p><div>It is quiet today.</div></body></html>"),
			title: "River Page",
			want:  []string{"River", "Hello & welcome to the river.", "It is quiet today."},
		},
		{
			name: "srt", file: "film.srt",
			data:  []byte("1\n00:00:01,000 --> 00:00:03,000\nHello there.\n\n2\n00:00:04,000 --> 00:00:06,000\nHow are you\n"),
			title: "film",
			want:  []string{"Hello there.", "How are you."},
		},
		{
			name: "vtt", file: "film.vtt",
			data:  []byte("WEBVTT\n\nNOTE a note\nignored text\n\ncue1\n00:00:01.000 --> 00:00:02.000\n<v Anna>Good morning.</v>\n"),
			title: "film",
			want:  []string{"Good morning."},
		},
		{
			name: "lrc", file: "song.lrc",
			data:  []byte("[ti:Morning Song]\n[ar:Someone]\n[00:01.00]Hello world | 你好世界\n[00:04.20]Good morning | 早上好\n"),
			title: "Morning Song",
			want:  []string{"Hello world.", "Good morning."},
		},
		{
			name: "csv", file: "words.csv",
			data:  []byte("word,meaning\nhello,你好\ngood morning,早上好\n"),
			title: "words",
			want:  []string{"hello — 你好", "good morning — 早上好"},
		},
		{
			name: "tsv", file: "words.tsv",
			data:  []byte("hello\t你好\napple\t苹果\n"),
			title: "words",
			want:  []string{"hello — 你好", "apple — 苹果"},
		},
		{
			name: "json words", file: "book.json",
			data:  []byte(`{"title":"My Words","words":[{"en":"hello","zh":"你好"},{"en":"apple","zh":"苹果"}]}`),
			title: "My Words",
			want:  []string{"hello — 你好", "apple — 苹果"},
		},
		{
			name: "json article", file: "a.json",
			data:  []byte(`{"title":"Short","body":"The cat sat on the mat. It was happy."}`),
			title: "Short",
			want:  []string{"The cat sat on the mat.", "It was happy."},
		},
		{
			name: "rtf", file: "note.rtf",
			data:  []byte(`{\rtf1\ansi{\fonttbl{\f0 Arial;}}{\info{\title Ignored}}Hello world.\par Second sentence!}`),
			title: "note",
			want:  []string{"Hello world.", "Second sentence!"},
		},
		{
			name: "unknown text", file: "note.conf",
			data:  []byte("Plain English text works. Yes it does."),
			title: "note",
			want:  []string{"Plain English text works.", "Yes it does."},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			title, body, err := ParseImportData(c.file, c.data)
			if err != nil {
				t.Fatalf("ParseImportData: %v", err)
			}
			if title != c.title {
				t.Fatalf("title = %q, want %q", title, c.title)
			}
			for _, w := range c.want {
				if !strings.Contains(body, w) {
					t.Fatalf("body missing %q: %q", w, body)
				}
			}
		})
	}
}

func TestParseImportFileOfficeAndEPUB(t *testing.T) {
	docx := zipOf(t, map[string]string{
		"word/document.xml": `<w:document xmlns:w="x"><w:body>
<w:p><w:r><w:t>Hello </w:t></w:r><w:r><w:t>world.</w:t></w:r></w:p>
<w:p><w:r><w:t>This is a Word document.</w:t></w:r></w:p>
</w:body></w:document>`,
		"docProps/core.xml": `<cp:coreProperties xmlns:cp="x"><dc:title>Word Title</dc:title></cp:coreProperties>`,
	})
	title, body, err := ParseImportData("doc.docx", docx)
	if err != nil {
		t.Fatal(err)
	}
	if title != "Word Title" || !strings.Contains(body, "Hello world.") || !strings.Contains(body, "This is a Word document.") {
		t.Fatalf("docx = %q / %q", title, body)
	}

	xlsx := zipOf(t, map[string]string{
		"xl/workbook.xml":            `<workbook><sheets><sheet name="Words" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="rId1" Target="worksheets/sheet1.xml"/></Relationships>`,
		"xl/sharedStrings.xml":       `<sst><si><t>word</t></si><si><t>meaning</t></si><si><t>hello</t></si><si><t>你好</t></si><si><t>river</t></si><si><t>河流</t></si></sst>`,
		"xl/worksheets/sheet1.xml": `<worksheet><sheetData>
<row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="s"><v>1</v></c></row>
<row r="2"><c r="A2" t="s"><v>2</v></c><c r="B2" t="s"><v>3</v></c></row>
<row r="3"><c r="A3" t="s"><v>4</v></c><c r="B3" t="s"><v>5</v></c></row>
</sheetData></worksheet>`,
	})
	_, body, err = ParseImportData("words.xlsx", xlsx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, "hello — 你好") || !strings.Contains(body, "river — 河流") {
		t.Fatalf("xlsx body = %q", body)
	}

	epub := zipOf(t, map[string]string{
		"META-INF/container.xml": `<container><rootfiles><rootfile full-path="OEBPS/content.opf"/></rootfiles></container>`,
		"OEBPS/content.opf": `<package xmlns:dc="x"><metadata><dc:title>Book Title</dc:title></metadata>
<manifest><item id="c1" href="ch1.xhtml"/><item id="c2" href="ch2.xhtml"/></manifest>
<spine><itemref idref="c1"/><itemref idref="c2"/></spine></package>`,
		"OEBPS/ch1.xhtml": `<html><body><h1>Chapter One</h1><p>The first chapter begins.</p></body></html>`,
		"OEBPS/ch2.xhtml": `<html><body><p>The second chapter ends.</p></body></html>`,
	})
	title, body, err = ParseImportData("book.epub", epub)
	if err != nil {
		t.Fatal(err)
	}
	if title != "Book Title" || !strings.Contains(body, "The first chapter begins.") || !strings.Contains(body, "The second chapter ends.") {
		t.Fatalf("epub = %q / %q", title, body)
	}
}

func TestParseImportFileEncodingsAndErrors(t *testing.T) {
	gbk, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte("这是一段说明。The river is quiet. Let us walk."))
	if err != nil {
		t.Fatal(err)
	}
	_, body, err := ParseImportData("gbk.txt", gbk)
	if err != nil {
		t.Fatalf("gbk: %v", err)
	}
	if !strings.Contains(body, "The river is quiet.") {
		t.Fatalf("gbk body = %q", body)
	}
	// UTF-16LE with BOM.
	utf16le := []byte{0xFF, 0xFE}
	for _, r := range "Hello UTF16. It works." {
		utf16le = append(utf16le, byte(r), byte(r>>8))
	}
	_, body, err = ParseImportData("u16.txt", utf16le)
	if err != nil || !strings.Contains(body, "Hello UTF16.") {
		t.Fatalf("utf16 = %q, %v", body, err)
	}
	if _, _, err := ParseImportData("a.pdf", []byte("%PDF-1.4")); err == nil {
		t.Fatal("pdf accepted")
	}
	if _, _, err := ParseImportData("a.doc", []byte("junk")); err == nil {
		t.Fatal("doc accepted")
	}
	if _, _, err := ParseImportData("a.txt", []byte("   \n\n  ")); err == nil {
		t.Fatal("empty text accepted")
	}
	if _, _, err := ParseImportData("a.txt", []byte("只有中文没有英文。")); err == nil {
		t.Fatal("Chinese-only text accepted")
	}
	if _, _, err := ParseImportData("a.docx", []byte("not a zip")); err == nil {
		t.Fatal("bad docx accepted")
	}
}

func TestAddImportSourceKeepsFile(t *testing.T) {
	SetCacheDir(t.TempDir())
	defer SetCacheDir("")
	it, err := AddImportSource("", "Hello from a file. It has two sentences.", "story.txt")
	if err != nil {
		t.Fatal(err)
	}
	if it.Source != "story.txt" {
		t.Fatalf("source = %q", it.Source)
	}
	list := Imports()
	if len(list) != 1 || list[0].Source != "story.txt" {
		t.Fatalf("imports = %+v", list)
	}
}
