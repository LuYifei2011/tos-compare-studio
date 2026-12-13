package main

import (
	"io/fs"
	"net/http"
	"path"
	"sort"
	"strings"
	"sync"

	tosapp "github.com/LuYifei2011/tos-app-kit/go"
	"github.com/LuYifei2011/tos-app-kit/go/files"
)

// The loopback demo has no platform client and never opens a host path.
// Snapshots are immutable. Copy replaces a whole map entry under the lock.
type demoStore struct {
	mu    sync.RWMutex
	nodes map[string]*demoNode
}

type demoNode struct {
	files.Entry
	content string
}

const demoRoot = "/Volume1/项目"

func newDemoStore() *demoStore {
	d := &demoStore{nodes: make(map[string]*demoNode)}
	const current = "2026-12-12T09:24:00Z"
	const previous = "2026-12-06T03:12:00Z"
	const left = demoRoot + "/工作区"
	const right = demoRoot + "/备份"
	d.nodes[demoRoot] = demoDirectory(demoRoot)
	art := demoArtwork()
	for _, root := range []string{left, right} {
		for _, folder := range []string{"", "/配置", "/周报", "/素材"} {
			d.nodes[root+folder] = demoDirectory(root + folder)
		}
		d.addFile(root+"/标识.png", previous, art.mark)
		d.addFile(root+"/时间表.csv", previous, "阶段,负责人,日期\n整理,阿远,12-01\n复核,夏禾,12-12\n交付,许宁,12-18\n")
		d.addFile(root+"/周报/11月.txt", previous, "已收集所有原始录音。\n剪辑版本需另存副本。\n")
	}
	d.addFile(left+"/项目说明.md", current, `# 海岸声音档案

记录冬季海岸的潮汐、鸟鸣与渔港生活。
本轮共收录 48 段现场录音。

## 发布计划

- 12 月 12 日完成复核
- 12 月 15 日上线试听页
- 12 月 18 日归档母带

## 导出设置

采样率：48 kHz
格式：FLAC
保留时间码与采集地点。
`)
	d.addFile(right+"/项目说明.md", previous, `# 海岸声音档案

记录冬季海岸的潮汐、鸟鸣与渔港生活。
本轮共收录 36 段现场录音。

## 发布计划

- 12 月 10 日完成复核
- 等待封面设计

## 导出设置

采样率：44.1 kHz
格式：WAV
保留时间码与采集地点。
`)
	d.addFile(left+"/配置/发布.json", current, "{\n  \"format\": \"flac\",\n  \"rate\": 48000,\n  \"preview\": true\n}\n")
	d.addFile(right+"/配置/发布.json", previous, "{\n  \"format\": \"wav\",\n  \"rate\": 44100\n}\n")
	// Identical size and time, different bytes: exercises the content check.
	d.addFile(left+"/周报/12月.txt", current, "本周录音：12 段\n待复核：03 段\n")
	d.addFile(right+"/周报/12月.txt", current, "本周录音：08 段\n待复核：04 段\n")
	d.addFile(left+"/采集清单.csv", current, "编号,地点\n001,西岸\n002,北港\n")
	d.addFile(right+"/会议纪要.txt", previous, "下次采集增设一台录音机。\n")
	d.addFile(left+"/素材/海岸.png", current, art.current)
	d.addFile(right+"/素材/海岸.png", previous, art.previous)
	d.addFile(left+"/素材/录音索引.txt", current, "潮汐 08:20\n鸟鸣 08:58\n")
	d.addFile(right+"/素材/旧版封面.jpg", previous, art.cover)
	d.nodes[left+"/交付"] = demoDirectory(left + "/交付")
	d.addFile(left+"/交付/验收单.md", current, "- [x] 采样率\n- [ ] 署名\n")
	return d
}

func demoDirectory(name string) *demoNode {
	return &demoNode{Entry: files.Entry{Name: path.Base(name), Path: name, Kind: "directory"}}
}

func (d *demoStore) addFile(name, modified, text string) {
	d.nodes[name] = &demoNode{Entry: files.Entry{Name: path.Base(name), Path: name, Kind: "file", ModifiedAt: modified, Size: new(int64(len(text)))}, content: text}
}

func (d *demoStore) Stat(_ *http.Request, name string) (*files.Entry, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	if node := d.nodes[name]; node != nil {
		return &node.Entry, nil
	}
	if parent := d.nodes[path.Dir(name)]; parent == nil || parent.Kind != "directory" {
		return nil, &apiError{404, "FILE_DIRECTORY_NOT_FOUND"}
	}
	return nil, fs.ErrNotExist
}

func (d *demoStore) Mkdir(_ *http.Request, name string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.nodes[name] != nil {
		return &apiError{409, "FILE_CHANGED"}
	}
	if parent := d.nodes[path.Dir(name)]; parent == nil || parent.Kind != "directory" {
		return &apiError{404, "FILE_DIRECTORY_NOT_FOUND"}
	}
	d.nodes[name] = demoDirectory(name)
	return nil
}

func (d *demoStore) Copy(_ *http.Request, source, directory string, overwrite bool) (bool, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	node := d.nodes[source]
	if node == nil || node.Kind != "file" {
		return false, &apiError{404, "FILE_NOT_FOUND"}
	}
	if parent := d.nodes[directory]; parent == nil || parent.Kind != "directory" {
		return false, &apiError{404, "FILE_DIRECTORY_NOT_FOUND"}
	}
	target := path.Join(directory, node.Name)
	existing := d.nodes[target]
	if overwrite != (existing != nil) || (existing != nil && existing.Kind != "file") {
		return false, &apiError{409, "FILE_CHANGED"}
	}
	d.addFile(target, node.ModifiedAt, node.content)
	return false, nil
}

func (d *demoStore) serveFiles(w http.ResponseWriter, r *http.Request, endpoint string) {
	if !requireMethod(w, r, http.MethodGet) {
		return
	}
	name := r.URL.Query().Get("path")
	if endpoint == "/api/files/stat" {
		entry, err := d.Stat(r, name)
		if err != nil && err != fs.ErrNotExist {
			writeFailure(w, err)
			return
		}
		tosapp.WriteJSON(w, 200, files.StatResult{Entry: entry})
		return
	}
	if name == "" {
		d.mu.RLock()
		root := d.nodes[demoRoot].Entry
		d.mu.RUnlock()
		tosapp.WriteJSON(w, 200, files.Directory{Entries: []files.Entry{root}})
		return
	}
	directory, err := d.Stat(r, name)
	if err != nil || directory.Kind != "directory" {
		writeFailure(w, &apiError{404, "FILE_DIRECTORY_NOT_FOUND"})
		return
	}
	result := files.Directory{Directory: directory, Entries: []files.Entry{}}
	if name != demoRoot {
		result.ParentPath = new(path.Dir(name))
	}
	d.mu.RLock()
	for p, node := range d.nodes {
		if path.Dir(p) == name {
			result.Entries = append(result.Entries, node.Entry)
		}
	}
	d.mu.RUnlock()
	sort.Slice(result.Entries, func(i, j int) bool {
		a, b := result.Entries[i], result.Entries[j]
		if a.Kind != b.Kind {
			return a.Kind == "directory"
		}
		return a.Name < b.Name
	})
	tosapp.WriteJSON(w, 200, result)
}

type demoFile struct {
	*strings.Reader
	store *demoStore
	node  *demoNode
}

func (d *demoStore) open(name string) (*demoFile, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	node := d.nodes[name]
	if node == nil {
		return nil, &apiError{404, "FILE_NOT_FOUND"}
	}
	if node.Kind != "file" {
		return nil, &apiError{409, "FILE_NOT_REGULAR"}
	}
	return &demoFile{strings.NewReader(node.content), d, node}, nil
}

func (f *demoFile) Close() error       { return nil }
func (f *demoFile) Entry() files.Entry { return f.node.Entry }
func (f *demoFile) Verify() error {
	f.store.mu.RLock()
	defer f.store.mu.RUnlock()
	if f.store.nodes[f.node.Path] != f.node {
		return files.ErrFileChanged
	}
	return nil
}
