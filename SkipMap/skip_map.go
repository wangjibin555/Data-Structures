package SkipMap

import (
	"errors"
	"math/rand"
	"sync"
	"time"
)

// 设置默认层级和默认向上跳转P
var (
	defaultLevel = 16
	defaultUpP   = 0.25
)

// 节点
type Node[K, V any] struct {
	Key      K
	Value    V
	NextNode []*Node[K, V]
}

// 层级链表
type SkipList[K, V any] struct {
	upP   float64
	level int
	head  *Node[K, V]
	mu    sync.RWMutex
	cmp   cmp[K]
	size  int
	rnd   *rand.Rand
}

// 比较函数
type cmp[K any] func(a, b K) int

// 初始化跳表节点
func newNode[K, V any](level int, key K, value V) *Node[K, V] {
	return &Node[K, V]{
		Key:      key,
		Value:    value,
		NextNode: make([]*Node[K, V], level),
	}
}

// 初始化跳表
func NewSkipMap[K, V any](level int, p float64, cmp cmp[K]) *SkipList[K, V] {
	if level <= 0 {
		level = defaultLevel
	}
	if p <= 0 {
		p = defaultUpP
	}
	return &SkipList[K, V]{
		upP:   p,
		level: level,
		head:  newNode[K, V](level, *new(K), *new(V)),
		cmp:   cmp,
		size:  0,
		rnd:   rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

// 随机层级
func (s *SkipList[K, V]) randomLevel() int {
	level := 1
	for level < s.level && s.rnd.Float64() < s.upP {
		level++
	}
	return level
}

// 跳表内部插入节点(如果是更新行为，返回旧节点值)
func (s *SkipList[K, V]) InsertNode(key K, value V) (old V, err error) {
	//插入元素必须要组织用户读
	s.mu.Lock()
	defer s.mu.Unlock()

	//查找对应位置
	cur := s.head
	update := make([]*Node[K, V], s.level)
	for i := s.level - 1; i > 0; i-- {
		if s.cmp(key, cur.Key) < 0 && cur.NextNode[i] != nil {
			cur = cur.NextNode[i]
		}
		update[i] = cur
	}

	//更新操作
	if cur.NextNode[0] != nil && s.cmp(cur.Key, key) == 0 {
		old = cur.Value
		cur.Value = value
		return old, nil
	}

	//更新level
	level := s.randomLevel()
	if level > s.level {
		//层级往上升
		for i := s.level; i < level; i++ {
			update[i] = s.head
		}
		//新高度
		s.level = level
	}

	//如果没有值则插入
	n := newNode(level, key, value)
	for i := 0; i < level; i++ {
		n.NextNode[i] = update[i].NextNode[i]
		update[i].NextNode[i] = n
	}

	s.size++
	return *new(V), nil
}

func (s *SkipList[K, V]) Get(key K) (old V, err error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	cur := s.head
	for i := s.level - 1; i > 0; i-- {
		if cur.NextNode[i] != nil && s.cmp(cur.Key, key) < 0 {
			cur = cur.NextNode[i]
		}
	}

	//进行比较
	if cur.NextNode[0] != nil && s.cmp(cur.Key, key) == 0 {
		return cur.Value, nil
	}

	return *new(V), errors.New("error get value")
}

func (s *SkipList[K, V]) Delete(key K) (old V, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	//找到要删除的点
	cur := s.head
	update := make([]*Node[K, V], s.level)
	for i := s.level - 1; i >= 0; i-- {
		if cur.NextNode[i] != nil && s.cmp(cur.Key, key) < 0 {
			cur = cur.NextNode[i]
		}
		update[i] = cur
	}

	//找到对应key，删除
	if cur.NextNode[0] != nil && s.cmp(cur.Key, key) == 0 {
		for i := 0; i < s.level; i++ {
			if update[i].NextNode[i] == cur {
				update[i].NextNode[i] = cur.NextNode[i]
			}
		}
		//更新level
		for s.level > 1 && s.head.NextNode[s.level-1] == nil {
			s.level--
		}
		s.size--
		return cur.Value, nil
	}
	return *new(V), errors.New("error delete value")
}

// 获取跳表大小
func (s *SkipList[K, V]) Size() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.size
}

// 清空
func (s *SkipList[K, V]) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.head = newNode(s.level, *new(K), *new(V))
	s.level = 1
	s.size = 0
}

func IntCompartor(a, b int) int {
	return a - b
}

func StringCompartor(a, b string) int {
	if a > b {
		return 1
	}
	if a < b {
		return -1
	}
	return 0
}

// 迭代器加快查询速度
type Iterator[K, V any] struct {
	curr *Node[K, V]
	c    *SkipList[K, V]
}

func (s *SkipList[K, V]) NewIterator() *Iterator[K, V] {
	s.mu.Lock()
	defer s.mu.Unlock()
	return &Iterator[K, V]{
		curr: s.head,
		c:    s,
	}
}

func (it *Iterator[K, V]) Next() bool {
	it.c.mu.RLock()
	defer it.c.mu.RUnlock()
	if it.curr == nil {
		return false
	}
	it.curr = it.curr.NextNode[0]
	return it.curr != nil
}

func (it *Iterator[K, V]) Key() K {
	return it.curr.Key
}

func (it *Iterator[K, V]) Value() V {
	return it.curr.Value
}

// 范围操作处理
func (s *SkipList[K, V]) Range(start, end K, fn func(key K, Value V) bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cur := s.head
	for i := s.level - 1; i > 0; i-- {
		if cur.NextNode[i] != nil && s.cmp(cur.Key, start) < 0 {
			cur = cur.NextNode[i]
		}
	}
	if cur.NextNode[0] != nil && s.cmp(cur.Key, start) >= 0 {
		for cur != nil && s.cmp(cur.Key, end) <= 0 {
			if !fn(cur.Key, cur.Value) {
				return
			}
			cur = cur.NextNode[0]
		}
	}
}

// 找到最大小于等于给定值的对象
func (s *SkipList[K, V]) FindGreateOrEqual(key K) (K, V, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur := s.head
	for i := s.level - 1; i > 0; i-- {
		if cur.NextNode[i] != nil && s.cmp(cur.Key, key) < 0 {
			cur = cur.NextNode[i]
		}
	}
	if cur.NextNode[0] != nil {
		return cur.Key, cur.Value, true
	}
	return *new(K), *new(V), false
}
