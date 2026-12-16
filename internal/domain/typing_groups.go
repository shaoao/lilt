package domain

import (
	"math/rand"
	"sort"
	"strconv"
	"sync"
	"time"
)

// 整本书打字按组分段。每组多长由学习者选，默认仍是 20 个词。
//
// 分组不再按词书的字母序硬切——那样每一组都是 a 开头的词，看着像没洗牌。
// 基础顺序改用 StudyOrder：先按 WordDifficulty 分成易/中/难三档，再按
// 4:2:1 的节奏发牌。于是每组都同时有简单词和难词，越往后整体越难。
// 每组取出后还会再洗一次并固定下来，重进、续打和「本组词」都读同一顺序。
//
// 它和课程进度完全是两回事：只有「本课」打字会写 Lessons，整本书
// 打字只写这里。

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

// typingBaseCache 缓存每本书按难度分类后的基础顺序。分组在绘制里会反复
// 取用，而 StudyOrder 每次要排整本书，缓存一次就够；词表长度变化时失效，
// 覆盖用户重新导入同名词书的情况。
var (
	typingBaseMu    sync.Mutex
	typingBaseCache = map[string][]string{}
)

// typingBaseOrder 是一本书按难度分类、难度内打散后的基础顺序。
// 盐用「typing:」前缀，让打字分组和课程路径各有自己的洗牌结果，
// 但共享同一套 WordDifficulty 判定，难易分层保持一致。
func typingBaseOrder(book string) []string {
	ids := BookWordIDs(book)
	if len(ids) == 0 {
		return nil
	}
	key := book + "|" + strconv.Itoa(len(ids))
	typingBaseMu.Lock()
	defer typingBaseMu.Unlock()
	if cached, ok := typingBaseCache[key]; ok {
		return append([]string(nil), cached...)
	}
	ordered := StudyOrder(ids, "typing:"+book)
	typingBaseCache[key] = append([]string(nil), ordered...)
	return append([]string(nil), ordered...)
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
// 基础顺序按难度分类（易/中/难混搭），最后一组可能不足一组。
func TypingGroupWords(book string, group, size int) []string {
	total := TypingGroupCount(book, size)
	if group < 0 || group >= total {
		return nil
	}
	ids := typingBaseOrder(book)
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

// sameWordSet 比较两份词 ID 是否是同一批词，顺序无关。分组算法或每组长度
// 变化后，旧缓存虽然还在，词已经不是这一组了，必须重洗。
func sameWordSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	sa, sb := append([]string(nil), a...), append([]string(nil), b...)
	sort.Strings(sa)
	sort.Strings(sb)
	for i := range sa {
		if sa[i] != sb[i] {
			return false
		}
	}
	return true
}

// TypingGroupOrder 返回这一组打乱后固定的词 ID 顺序。第一次取到时洗一次
// 并存起来，之后重进、续打和「本组词」面板都读同一份顺序。缓存里的词和
// 当前分组不一致时（比如从旧的字母序升级过来）自动重洗。
func (p *Progress) TypingGroupOrder(book string, group, size int, rng *rand.Rand) []string {
	ids := TypingGroupWords(book, group, size)
	if len(ids) == 0 {
		return nil
	}
	p.ensureTypingGroups()
	key := typingGroupKey(book, size)
	g := p.Typing.Groups[key]
	if order, ok := g.Orders[group]; ok && sameWordSet(order, ids) {
		return append([]string(nil), order...)
	}
	if rng == nil {
		rng = rand.New(rand.NewSource(time.Now().UnixNano()))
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
