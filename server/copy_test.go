package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/LuYifei2011/tos-app-kit/go/files"
)

func TestCopyOnlySelectedFileAndRejectStalePlans(t *testing.T) {
	const from = "/Volume1/work"
	const to = "/Volume1/backup"
	const name = "/文档/草稿/a.txt"
	const updated = "2026-12-01T00:00:00Z"
	store := &demoStore{nodes: make(map[string]*demoNode)}
	for _, dir := range []string{from, to, from + "/文档", from + "/文档/草稿"} {
		store.nodes[dir] = demoDirectory(dir)
	}
	store.addFile(from+name, updated, "new")
	store.addFile(from+"/文档/草稿/secret.txt", updated, "other file")
	app := application{dev: true, demo: store}
	copyFile := func(fields string, status int, expected string) {
		t.Helper()
		body := `{"fromRoot":"/Volume1/work","toRoot":"/Volume1/backup","relative":"文档/草稿/a.txt",` + fields + `}`
		w := httptest.NewRecorder()
		app.ServeHTTP(w, httptest.NewRequest("POST", "http://127.0.0.1:18947/api/copy", strings.NewReader(body)))
		if w.Code != status || !strings.Contains(w.Body.String(), expected) {
			t.Fatalf("copy %s: got %d %s", fields, w.Code, w.Body.String())
		}
	}
	copyFile(`"source":{"size":3,"modifiedAt":"2026-11-01T00:00:00Z"},"target":null`, 409, "COPY_CHANGED")
	if store.nodes[to+"/文档"] != nil {
		t.Fatal("stale source created an unwanted directory")
	}
	const source = `"source":{"size":3,"modifiedAt":"2026-12-01T00:00:00Z"},`
	copyFile(source+`"target":null,"overwrite":false`, 200, `"queued":false`)
	if store.nodes[to+name].content != "new" || store.nodes[to+"/文档/草稿/secret.txt"] != nil || store.nodes[from+name].content != "new" {
		t.Fatal("expected exactly the selected file at both locations")
	}
	store.addFile(to+name, "2026-12-13T00:00:00Z", "old")
	copyFile(source+`"target":null,"overwrite":false`, 409, "COPY_CHANGED")
	copyFile(source+`"target":null,"overwrite":true`, 400, "COPY_INVALID")
	copyFile(source+`"target":{"size":3,"modifiedAt":"2026-12-01T00:00:00Z"},"overwrite":true`, 409, "COPY_CHANGED")
	const target = `"target":{"size":3,"modifiedAt":"2026-12-13T00:00:00Z"}`
	copyFile(source+target, 400, "COPY_INVALID")
	if store.nodes[to+name].content != "old" {
		t.Fatal("unexpected overwrite")
	}
	copyFile(source+target+`,"overwrite":true`, 200, `"queued":false`)
	if store.nodes[to+name].content != "new" {
		t.Fatal("confirmed overwrite did not reach the destination")
	}
}

func TestCopyRejectsUnsafePairs(t *testing.T) {
	for _, test := range []struct{ from, to, name string }{
		{"/Volume1/a", "/Volume1/b", "../x"},
		{"/Volume1/a", "/Volume1/b", "/x"},
		{"/Volume1/a", "/Volume1/a/sub", "x"},
		{"/Volume1/a/../b", "/Volume1/b", "x"},
		{"/Volume1/homes/demo/a", "/home/demo/a", "x"},
	} {
		p := copyRequest{FromRoot: test.from, ToRoot: test.to, Relative: test.name, Source: &copySnapshot{Size: new(int64)}}
		if _, err := p.execute(httptest.NewRequest("POST", "/api/copy", nil), &application{dev: true, demo: newDemoStore()}); err != copyInvalid {
			t.Fatalf("unsafe plan %#v: %v", test, err)
		}
	}
}

const (
	digestAB = "fb8e20fc2e4c3f248c60c39bd652f3c1347298bb977b8b4d5903b85055620603"
	digestCD = "21e721c35a5823fdb452fa2f9f0a612c74fb952e06927489c6b27a43b817bed4"
)

func TestCheckedOverwrite(t *testing.T) {
	demo := &demoStore{nodes: make(map[string]*demoNode)}
	app := application{dev: true, demo: demo, inspections: make(chan struct{}, 1)}
	demo.nodes["/Volume1/b"] = demoDirectory("/Volume1/b")
	const body = `{"fromRoot":"/Volume1/a","toRoot":"/Volume1/b","relative":"x","overwrite":true,
		"source":{"size":2,"sha256":"` + digestAB + `"},"target":{"size":2,"sha256":"` + digestCD + `"}}`
	submit := func(payload string, status int) {
		t.Helper()
		w := httptest.NewRecorder()
		app.ServeHTTP(w, httptest.NewRequest("POST", "http://127.0.0.1:18947/api/copy", strings.NewReader(payload)))
		if w.Code != status {
			t.Fatalf("got %d %s, expected %d", w.Code, w.Body, status)
		}
	}
	demo.addFile("/Volume1/a/x", "", "ab")
	demo.addFile("/Volume1/b/x", "", "cd")
	submit(strings.Replace(body, `,"sha256":"`+digestCD+`"`, "", 1), 400)
	submit(strings.Replace(body, digestAB, strings.ToUpper(digestAB), 1), 400)
	submit(strings.Replace(body, digestAB, "", 1), 400)
	app.inspections <- struct{}{}
	submit(body, 429)
	<-app.inspections
	demo.addFile("/Volume1/a/x", "", "ef")
	submit(body, 409)
	if demo.nodes["/Volume1/b/x"].content != "cd" {
		t.Fatal("invalid, busy or stale copy overwrote target")
	}
	demo.addFile("/Volume1/a/x", "", "ab")
	submit(body, 200)
	if demo.nodes["/Volume1/b/x"].content != "ab" {
		t.Fatal("confirmed overwrite failed")
	}
}

func TestCopyChecksDestinationBeforeWriting(t *testing.T) {
	// Reject both a failed metadata lookup and a changed file whose size
	// still matches the user's original comparison.
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v2/fileManage/fileDownload" {
			w.Header().Set("Content-Type", "application/octet-stream")
			switch r.URL.Query().Get("paths") {
			case "/Volume1/a/y":
				io.WriteString(w, "ab")
			case "/Volume1/b/y":
				io.WriteString(w, "ef")
			default:
				t.Error("unexpected download")
			}
			return
		}
		switch r.URL.Query().Get("path") {
		case "":
			io.WriteString(w, `{"is_login":true,"code":true,"data":[{"path":"/Volume1/a","f_type":"folder"},{"path":"/Volume1/b","f_type":"folder"}]}`)
		case "/Volume1/a":
			io.WriteString(w, `{"is_login":true,"code":true,"data":{"name":"a","path":"/Volume1/a","f_type":"folder"}}`)
		case "/Volume1/a/x":
			io.WriteString(w, `{"is_login":true,"code":true,"data":{"name":"x","path":"/Volume1/a/x","f_type":"file","size":2}}`)
		case "/Volume1/b":
			io.WriteString(w, `{"is_login":true,"code":true,"data":{"name":"b","path":"/Volume1/b","f_type":"folder"}}`)
		case "/Volume1/b/x":
			io.WriteString(w, `{"is_login":true,"code":false,"code_num":90}`)
		case "/Volume1/a/y", "/Volume1/b/y":
			io.WriteString(w, `{"is_login":true,"code":true,"data":{"name":"y","path":"`+r.URL.Query().Get("path")+`","f_type":"file","size":2}}`)
		default:
			t.Errorf("unexpected lookup %s", r.URL)
		}
	}))
	defer api.Close()
	app := testApp(t)
	app.inspections = make(chan struct{}, 1)
	handler, err := files.NewHandler(files.Options{AppID: app.config.ID, PlatformURL: api.URL})
	if err != nil {
		t.Fatal(err)
	}
	defer handler.Close()
	app.files = handler
	app.client = &http.Client{Transport: roundTripper(func(*http.Request) (*http.Response, error) {
		t.Fatal("write attempted with missing permission or stale digest")
		return nil, nil
	})}
	w := httptest.NewRecorder()
	app.ServeHTTP(w, request("POST", "/api/copy", `{"fromRoot":"/Volume1/a","toRoot":"/Volume1/b","relative":"x","source":{"size":2},"target":null}`))
	if w.Code != 409 || !strings.Contains(w.Body.String(), "FILE_ACCESS_DENIED") {
		t.Fatalf("unexpected response %d %s", w.Code, w.Body)
	}
	w = httptest.NewRecorder()
	app.ServeHTTP(w, request("POST", "/api/copy", `{"fromRoot":"/Volume1/a","toRoot":"/Volume1/b","relative":"y","overwrite":true,
		"source":{"size":2,"sha256":"`+digestAB+`"},"target":{"size":2,"sha256":"`+digestCD+`"}}`))
	if w.Code != 409 || !strings.Contains(w.Body.String(), "COPY_CHANGED") {
		t.Fatalf("target replaced with same-size content: %d %s", w.Code, w.Body)
	}
}

func TestPlatformCopyContract(t *testing.T) {
	r := request("POST", "/api/copy", "")
	r.AddCookie(&http.Cookie{Name: "userName", Value: "guest"})
	for _, test := range []struct {
		overwrite bool
		conflict  int
		reply     string
		queued    bool
		wantErr   error
	}{
		{false, 3, `{"is_login":true,"code":true,"data":"task-001"}`, true, nil},
		{true, 2, `{"is_login":true,"code":true,"data":""}`, false, nil},
		{false, 3, `{"is_login":true,"code":true,"data":null}`, false, copyUnconfirmed},
		{true, 2, `{"is_login":true,"code":false,"code_num":118}`, false, copyChanged},
	} {
		calls := 0
		backend := platformCopy{client: &http.Client{Transport: roundTripper(func(req *http.Request) (*http.Response, error) {
			calls++
			if req.Method != "POST" || req.URL.String() != "http://127.0.0.1:8181/v2/fileManage/moveFiles" ||
				req.Header.Get("Cookie") != "TMSESSNAME=session; X-Csrf-Token=csrf; userName=guest" || req.Header.Get("X-Csrf-Token") != "csrf" {
				t.Fatal("unexpected endpoint or credentials")
			}
			var body struct {
				Type       int
				Paths      []string
				ToPath     string `json:"to_path"`
				OnConflict int    `json:"on_conflict"`
			}
			if json.NewDecoder(req.Body).Decode(&body) != nil || body.Type != 1 || body.OnConflict != test.conflict ||
				len(body.Paths) != 1 || body.Paths[0] != "/Volume1/Work/a" || body.ToPath != "/Volume1/Archive" {
				t.Fatalf("unsafe copy payload %#v", body)
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(test.reply))}, nil
		})}}
		queued, err := backend.Copy(r, "/Volume1/Work/a", "/Volume1/Archive", test.overwrite)
		if calls != 1 || queued != test.queued || err != test.wantErr {
			t.Fatalf("reply %s: calls %d queued %t error %v", test.reply, calls, queued, err)
		}
	}
}
