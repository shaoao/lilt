package domain

import "sort"

// 整本书打字按组分段。词按词书自己的顺序切，一组 TypingGroupSize 个；
// 一组打完就记下来，下次可以直接接着打后面没打的部分。它和课程进度
// 完全是两回事：只有「本课」打字会写 Lessons，整本书打字只写这里。

// TypingGroupSize 是整本书打字一组的词数。
const TypingGroupSize = 20

// TypingBookGroup 是一本书的整本打字进度。Done 是已经打完的组号（从 0
// 起），Next 是下一次该接着打的组号。只记组号，不记每一个词的对错：
// 字键练习按段推进就够，词的对错已经在 TypingRecord 里另有记录。
type TypingBookGroup struct {
	Done []int `json:"done,omitempty"`
	Next int   `json:"next,omitempty"`
}

// TypingGroups 按词书 id 记下每本书打到第几组。
// 存在 Progress 里随其他进度一起写盘。
func (p *Progress) ensureTypingGroups() {
	if p.Typing.Groups == nil {
		p.Typing.Groups = map[string]TypingBookGroup{}
	}
}

// TypingGroupCount 是一本书按当前组大小能分成几组，向上取整；
// 空书返回 0。
func TypingGroupCount(book string) int {
	ids := BookWordIDs(book)
	if len(ids) == 0 {
		return 0
	}
	return (len(ids) + TypingGroupSize - 1) / TypingGroupSize
}

// TypingGroupWords 是一本书某一组的词 ID，越界的组返回空。
// 最后一组可能不足一组，照原样返回剩下的词。
func TypingGroupWords(book string, group int) []string {
	total := TypingGroupCount(book)
	if group < 0 || group >= total {
		return nil
	}
	ids := BookWordIDs(book)
	start := group * TypingGroupSize
	end := start + TypingGroupSize
	if end > len(ids) {
		end = len(ids)
	}
	return ids[start:end]
}

// TypingGroupOf 读取一本书的分组进度，没打过的书是干净的零值。
func (p *Progress) TypingGroupOf(book string) TypingBookGroup {
	if g, ok := p.Typing.Groups[book]; ok {
		return g
	}
	return TypingBookGroup{}
}

// TypingNextGroup 是下一次接着打的组号，夹在合法范围内。
func (p *Progress) TypingNextGroup(book string) int {
	total := TypingGroupCount(book)
	if total == 0 {
		return 0
	}
	g := p.TypingGroupOf(book).Next
	if g < 0 || g >= total {
		return 0
	}
	return g
}

// TypingGroupDone 报告某组是否已经打完。
func (p *Progress) TypingGroupDone(book string, group int) bool {
	for _, g := range p.TypingGroupOf(book).Done {
		if g == group {
			return true
		}
	}
	return false
}

// SelectTypingGroup 把下一组设为指定的组，让学习者可以回去重打或跳着打。
func (p *Progress) SelectTypingGroup(book string, group int) {
	total := TypingGroupCount(book)
	if total == 0 {
		return
	}
	if group < 0 {
		group = 0
	}
	if group >= total {
		group = total - 1
	}
	p.ensureTypingGroups()
	g := p.Typing.Groups[book]
	g.Next = group
	p.Typing.Groups[book] = g
	p.touch()
}

// FinishTypingGroup 记下一组已打完，并把「接着打」指向后面第一个还没打完
// 的组。重复打一组不会重复记账。
func (p *Progress) FinishTypingGroup(book string, group int) {
	total := TypingGroupCount(book)
	if group < 0 || group >= total {
		return
	}
	p.ensureTypingGroups()
	g := p.Typing.Groups[book]
	if !containsInt(g.Done, group) {
		g.Done = append(g.Done, group)
		sort.Ints(g.Done)
	}
	next := group + 1
	for next < total && containsInt(g.Done, next) {
		next++
	}
	if next >= total {
		next = total - 1
	}
	g.Next = next
	p.Typing.Groups[book] = g
	p.touch()
}

// TypingGroupDoneCount 是这本书已经打完的组数。
func (p *Progress) TypingGroupDoneCount(book string) int {
	return len(p.TypingGroupOf(book).Done)
}

func containsInt(xs []int, v int) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}
