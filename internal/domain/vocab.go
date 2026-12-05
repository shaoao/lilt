package domain

import (
	_ "embed"
	"encoding/json"
)

// The course's vocabulary comes from two places, and they are kept apart on
// purpose.
//
// A hand-written opening of a hundred words — the ones a first lesson needs,
// each with a sentence and that sentence in Chinese — is in content.go. The
// rest is a dictionary core built from ECDICT (MIT), embedded here as JSON:
// headword, transcription, a short Chinese gloss, part of speech, frequency
// rank, and the word books the entry belongs to.
//
// The hand-written words win where the two overlap, because a word with a
// sentence can be asked in ways a dictionary entry cannot.
//
//go:embed vocab.json
var vocabJSON []byte

// vocabFile is the shape of vocab.json.
type vocabFile struct {
	Source string    `json:"source"`
	Words  []rawWord `json:"words"`
}

// rawWord is one dictionary entry as the generator writes it.
type rawWord struct {
	EN    string   `json:"en"`
	IPA   string   `json:"ipa"`
	ZH    string   `json:"zh"`
	POS   string   `json:"pos"`
	LV    int      `json:"lv"`
	RANK  int      `json:"rank"`
	BOOKS []string `json:"books"`
	EX    string   `json:"ex"`
	EXZH  string   `json:"exzh"`
}

// loadVocab reads the embedded dictionary core. A parse failure is not worth
// stopping the app for: the hand-written lessons still work, which is the
// point of keeping them.
func loadVocab() []Word {
	if len(vocabJSON) == 0 {
		return nil
	}
	var f vocabFile
	if err := json.Unmarshal(vocabJSON, &f); err != nil {
		return nil
	}
	out := make([]Word, 0, len(f.Words))
	for _, r := range f.Words {
		if r.EN == "" || r.ZH == "" {
			continue
		}
		lv := r.LV
		if lv < 1 || lv > 6 {
			lv = 6
		}
		out = append(out, Word{
			EN:        r.EN,
			IPA:       r.IPA,
			ZH:        r.ZH,
			POS:       r.POS,
			Level:     lv,
			Example:   r.EX,
			ExampleZH: r.EXZH,
		})
		wordBooks[r.EN] = r.BOOKS
		wordRank[r.EN] = r.RANK
	}
	return out
}

// VocabSource says where the dictionary core came from, for the about line
// in settings.
func VocabSource() string {
	var f vocabFile
	if err := json.Unmarshal(vocabJSON, &f); err != nil {
		return ""
	}
	return f.Source
}
