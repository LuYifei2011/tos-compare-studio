package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/LuYifei2011/tos-app-kit/go/files"
)

func TestInspectThroughGateway(t *testing.T) {
	// Mutate the left file while the right is being downloaded. An early
	// verification would publish a stale preview and a misleading digest.
	var mutate, changed atomic.Bool
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, err := r.Cookie("userName")
		if err != nil || user.Value != "reader" || r.Header.Get("X-Csrf-Token") != "csrf" || strings.Contains(r.Header.Get("Cookie"), "extra") {
			t.Error("incorrect session forwarded")
		}
		const root = "/Volume1/demo"
		share := map[string]any{"name": "demo", "path": root, "f_type": "folder"}
		var data any
		switch r.URL.Path {
		case "/v2/fileManage/homeList":
			data = []any{share}
		case "/v2/fileManage/folderInfoAll":
			name := r.URL.Query().Get("path")
			if name == root {
				data = share
			} else {
				timestamp := 1000
				if name == root+"/a" && changed.Load() {
					timestamp++
				}
				data = map[string]any{"name": path.Base(name), "path": name, "f_type": "file", "size": 3, "m_time_stamp": timestamp}
			}
		case "/v2/fileManage/fileDownload":
			w.Header().Set("Content-Type", "application/octet-stream")
			switch r.URL.Query().Get("paths") {
			case root + "/a":
				fmt.Fprint(w, "abc")
			case root + "/b":
				changed.Store(mutate.Load())
				fmt.Fprint(w, "xyz")
			default:
				t.Error("unexpected download")
			}
			return
		default:
			t.Errorf("unexpected endpoint %s", r.URL.Path)
		}
		json.NewEncoder(w).Encode(map[string]any{"is_login": true, "code": true, "data": data})
	}))
	defer upstream.Close()
	app := testApp(t)
	app.inspections = make(chan struct{}, 1)
	handler, err := files.NewHandler(files.Options{AppID: app.config.ID, PlatformURL: upstream.URL})
	if err != nil {
		t.Fatal(err)
	}
	defer handler.Close()
	app.files = handler
	inspect := func() *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := request("POST", "/v2/proxy/other-app/api/inspect", `{"left":"/Volume1/demo/a","right":"/Volume1/demo/b","preview":true}`)
		req.AddCookie(&http.Cookie{Name: "userName", Value: "reader"})
		app.ServeHTTP(w, req)
		return w
	}
	w := inspect()
	var pair map[string]inspection
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &pair) != nil {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	left, right := pair["left"], pair["right"]
	if left.Text == nil || *left.Text != "abc" || right.Text == nil || *right.Text != "xyz" ||
		left.SHA256 != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" ||
		right.SHA256 != "3608bca1e44ea6c4d268eb6db02260269892c0b42b86bbf1e77a6fa16c3c9282" {
		t.Fatalf("incorrect pair %s", w.Body)
	}
	mutate.Store(true)
	w = inspect()
	if w.Code != 409 || !strings.Contains(w.Body.String(), "FILE_CHANGED") || strings.Contains(w.Body.String(), "abc") {
		t.Fatalf("stale result: %d %s", w.Code, w.Body)
	}
}

func TestPreviewBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name, data       string
		preview, include bool
	}{
		{"empty", "", true, true},
		{"unicode", "你好\r\n", true, true},
		{"hash only", "private", false, false},
		{"binary", "a\x00b", true, false},
		{"invalid UTF-8", "a\xff", true, false},
		{"above limit", strings.Repeat("x", 1<<20+1), true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := demoStore{nodes: map[string]*demoNode{}}
			d.addFile("/test", "", tc.data)
			f, err := d.open("/test")
			if err != nil {
				t.Fatal(err)
			}
			got, err := inspectFile(f, tc.preview)
			if err != nil || len(got.SHA256) != 64 || got.Size != int64(len(tc.data)) || (got.Text != nil) != tc.include || (got.Text != nil && *got.Text != tc.data) {
				t.Fatalf("size %d, text included %t, error %v", got.Size, got.Text != nil, err)
			}
		})
	}
}
