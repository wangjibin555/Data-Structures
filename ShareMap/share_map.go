package ShareMap

import (
	"errors"
	"hash/fnv"
	"sync"
)

// 分片哈希表
// 大片区 + 细胞
var (
	defaultSize = 64
)

// 整体表结构
type ShareMap struct {
	buckets []*Bucket
	size    int
}

type Bucket struct {
	data map[string]interface{}
	mu   sync.RWMutex
}

func NewShareMap[K comparable, V any](size int) *ShareMap {
	if size == 0 {
		size = defaultSize
	}
	m := &ShareMap{
		buckets: make([]*Bucket, size),
		size:    size,
	}
	for i := 0; i < size; i++ {
		m.buckets[i] = &Bucket{
			data: make(map[string]interface{}),
		}
	}
	return m
}

// 哈希看被分配到哪个分区中
func (m *ShareMap) getBucket(key string) *Bucket {
	if key == "" {
		return nil
	}
	hash := fnv.New32()
	hash.Write([]byte(key))
	return m.buckets[hash.Sum32()%uint32(m.size)]
}

func (m *ShareMap) Get(key string) (interface{}, error) {
	shard := m.getBucket(key)
	shard.mu.RLock()
	defer shard.mu.RUnlock()
	val, ok := shard.data[key]
	if !ok {
		return nil, errors.New("key not found")
	}
	return val, nil
}

func (m *ShareMap) Set(key string, value interface{}) {
	shard := m.getBucket(key)
	shard.mu.Lock()
	defer shard.mu.Unlock()
	shard.data[key] = value
}
