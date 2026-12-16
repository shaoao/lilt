package domain

import (
	"math/rand"
	"sort"
	"strconv"
	"time"
)

// 整本书打字按组分段。每组多长由学习者选，默认仍是 20 个词；词按词书
// 自己的顺序切，一组打完就记下来。每组的词会打乱一次并固定下来，之后
// 这一组都照那个顺序打。它和课程进度完全是两回事：只有「本课」打字会
// 写 Lessons，整本书打字只写这里。

// TypingGroupDefaultSize 是旧记录沿用的每组长度，也是新用户的起点。
const TypingGroupDefaultSize = 20

// TypingBookGroup 是一本书在某一个每组长度下的整本打字进度。
// Done 是已经打完的组号（从 0 起），Next 是下一次接着打的组号，
// Orders 是每组打乱后固定下来的词 ID 顺序。
type TypingBookGroup struct {
	Size   int              `json:"size,omitempty"`
	Done   []int            `json:"done,omitempty"`
	Next   int              `json:"next,omitempty"`
	Orders map[int][]string `json:"orders,omitempty"`
}

// normalizeTypingGroupSize 把异常长度收回默认值，避免零长度或负长度。
func normalizeTypingGroupSize(size int) int {
	if size <= 0 {
		return TypingGroupDefaultSize
	}
	return size
}

// typingGroupKey 让同一本书在不同每组长度下各有自己的进度。旧记录以
// 书名直接作键，等价于默认 20 词一组，所以老数据不用迁移也能读回来。
func typingGroupKey(book string, size int) string {
	size = normalizeTypingGroupSize(size)
	if size == TypingGroupDefaultSize {
		return book
	}
	return book + "#" + strconv.Itoa(size)
}

// ensureTypingGroups 建好按书与每组长度分格的进度表。
func (p *Progress) ensureTypingGroups() {
	if p.Typing.Groups == nil {
		p.Typing.Groups = map[string]TypingBookGroup{}
	}
}

// TypingGroupCount 是一本书按当前每组长度能分成几组，向上取整；
// 空书返回 0。
func TypingGroupCount(book string, size int) int {
	ids := BookWordIDs(book)
	if len(ids) == 0 {
		return 0
	}
	size = normalizeTypingGroupSize(size)
	return (len(ids) + size - 1) / size
}

// TypingGroupWords 是一本书某一组的词 ID，越界的组返回空。
// 最后一组可能不足一组，照原样返回剩下的词。
func TypingGroupWords(book string, group, size int) []string {
	total := TypingGroupCount(book, size)
	if group < 0 || group >= total {
		return nil
	}
	ids := BookWordIDs(book)
	size = normalizeTypingGroupSize(size)
	start := group * size
	end := start + size
	if end > len(ids) {
		end = len(ids)
	}
	return ids[start:end]
}

// TypingGroupOf 读取一本书在某个每组长度下的分组进度，没打过就是零值。
func (p *Progress) TypingGroupOf(book string, size int) TypingBookGroup {
	g, ok := p.Typing.Groups[typingGroupKey(book, size)]
	if !ok {
		return TypingBookGroup{Size: normalizeTypingGroupSize(size)}
	}
	g.Size = normalizeTypingGroupSize(size)
	return g
}

// TypingNextGroup 是下一次接着打的组号，夹在合法范围内。
func (p *Progress) TypingNextGroup(book string, size int) int {
	total := TypingGroupCount(book, size)
	if total == 0 {
		return 0
	}
	g := p.TypingGroupOf(book, size).Next
	if g < 0 || g >= total {
		return 0
	}
	return g
}

// TypingGroupDone 报告某组是否已经打完。
func (p *Progress) TypingGroupDone(book string, group, size int) bool {
	for _, g := range p.TypingGroupOf(book, size).Done {
		if g == group {
			return true
		}
	}
	return false
}

// SelectTypingGroup 把下一组设为指定的组，让学习者可以回去重打或跳着打。
func (p *Progress) SelectTypingGroup(book string, group, size int) {
	total := TypingGroupCount(book, size)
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
	key := typingGroupKey(book, size)
	g := p.Typing.Groups[key]
	g.Size = normalizeTypingGroupSize(size)
	g.Next = group
	p.Typing.Groups[key] = g
	p.touch()
}

// FinishTypingGroup 记下一组已打完，并把「接着打」指向后面第一个还没打完
// 的组。重复打一组不会重复记账。
func (p *Progress) FinishTypingGroup(book string, group, size int) {
	total := TypingGroupCount(book, size)
	if group < 0 || group >= total {
		return
	}
	p.ensureTypingGroups()
	key := typingGroupKey(book, size)
	g := p.Typing.Groups[key]
	g.Size = normalizeTypingGroupSize(size)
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
	p.Typing.Groups[key] = g
	p.touch()
}

// TypingGroupDoneCount 是这本书在这个每组长度下已经打完的组数。
func (p *Progress) TypingGroupDoneCount(book string, size int) int {
	return len(p.TypingGroupOf(book, size).Done)
}

// TypingGroupOrder 返回这一组打乱后固定的词 ID 顺序。第一次取到时洗一次
// 并存起来，之后重进、续打和「本组词」面板都读同一份顺序。
func (p *Progress) TypingGroupOrder(book string, group, size int, rng *rand.Rand) []string {
	ids := TypingGroupWords(book, group, size)
	if len(ids) == 0 {
		return nil
	}
	if rng == nil {
		rng = rand.New(rand.NewSource(time.Now().UnixNano()))
	}
	p.ensureTypingGroups()
	key := typingGroupKey(book, size)
	g := p.Typing.Groups[key]
	if order, ok := g.Orders[group]; ok && len(order) > 0 {
		return append([]string(nil), order...)
	}
	order := append([]string(nil), ids...)
	rng.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
	if g.Orders == nil {
		g.Orders = map[int][]string{}
	}
	g.Orders[group] = order
	g.Size = normalizeTypingGroupSize(size)
	p.Typing.Groups[key] = g
	p.touch()
	return append([]string(nil), order...)
}

func containsInt(xs []int, v int) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}
