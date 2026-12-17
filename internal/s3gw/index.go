package s3gw

import (
	"encoding/json"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

// Object is what the gateway remembers about one stored object.
type Object struct {
	Bucket       string    `json:"bucket"`
	Key          string    `json:"key"`
	FileID       string    `json:"file_id"`
	Size         int64     `json:"size"`
	ETag         string    `json:"etag"`
	ContentType  string    `json:"content_type"`
	LastModified time.Time `json:"last_modified"`
}

// Index maps bucket and key to the network's file id. It is a small JSON
// file; the AWS deployment keeps it on the gateway's disk.
type Index struct {
	mu      sync.Mutex
	path    string
	Buckets map[string]time.Time         `json:"buckets"`
	Objects map[string]map[string]Object `json:"objects"`
}

// OpenIndex loads the index at path, or starts an empty one. An empty path
// keeps the index in memory only.
func OpenIndex(path string) (*Index, error) {
	ix := &Index{path: path, Buckets: map[string]time.Time{}, Objects: map[string]map[string]Object{}}
	if path == "" {
		return ix, nil
	}
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return ix, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, ix); err != nil {
		return nil, err
	}
	if ix.Buckets == nil {
		ix.Buckets = map[string]time.Time{}
	}
	if ix.Objects == nil {
		ix.Objects = map[string]map[string]Object{}
	}
	return ix, nil
}

func (ix *Index) saveLocked() error {
	if ix.path == "" {
		return nil
	}
	b, err := json.Marshal(ix)
	if err != nil {
		return err
	}
	tmp := ix.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, ix.path)
}

func (ix *Index) MakeBucket(name string) error {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	if _, ok := ix.Buckets[name]; !ok {
		ix.Buckets[name] = time.Now().UTC()
	}
	return ix.saveLocked()
}

func (ix *Index) HasBucket(name string) bool {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	_, ok := ix.Buckets[name]
	return ok
}

// BucketNames lists buckets and their creation times, by name.
func (ix *Index) BucketNames() (names []string, created map[string]time.Time) {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	created = map[string]time.Time{}
	for n, t := range ix.Buckets {
		names = append(names, n)
		created[n] = t
	}
	sort.Strings(names)
	return
}

// DeleteBucket removes an empty bucket. It reports false if it holds objects.
func (ix *Index) DeleteBucket(name string) (bool, error) {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	if len(ix.Objects[name]) > 0 {
		return false, nil
	}
	delete(ix.Buckets, name)
	delete(ix.Objects, name)
	return true, ix.saveLocked()
}

// Put records an object and returns the one it replaced, if any.
func (ix *Index) Put(o Object) (old Object, replaced bool, err error) {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	m := ix.Objects[o.Bucket]
	if m == nil {
		m = map[string]Object{}
		ix.Objects[o.Bucket] = m
	}
	old, replaced = m[o.Key]
	m[o.Key] = o
	return old, replaced, ix.saveLocked()
}

func (ix *Index) Get(bucket, key string) (Object, bool) {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	o, ok := ix.Objects[bucket][key]
	return o, ok
}

func (ix *Index) Remove(bucket, key string) (Object, bool, error) {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	o, ok := ix.Objects[bucket][key]
	if ok {
		delete(ix.Objects[bucket], key)
	}
	return o, ok, ix.saveLocked()
}

// List returns objects in key order whose key starts with prefix and is
// after startAfter.
func (ix *Index) List(bucket, prefix, startAfter string) []Object {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	var out []Object
	for k, o := range ix.Objects[bucket] {
		if strings.HasPrefix(k, prefix) && k > startAfter {
			out = append(out, o)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}
