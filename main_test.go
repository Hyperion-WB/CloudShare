package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestLifecycle(t *testing.T) {
	t.Chdir(t.TempDir())
	var err error
	db, err = sql.Open("sqlite", "test.db")
	check(err)
	defer db.Close()
	db.SetMaxOpenConns(1)
	run(schema)
	for _, p := range []string{"storage/temp", "storage/objects", "data/backups"} {
		check(os.MkdirAll(p, 0700))
	}
	key = make([]byte, 32)
	uploads = make(chan bool, 2)
	set("admin", hash("long-test-secret"))
	r := router()
	cookie := ""
	req := func(path, body, header string, want int) string {
		t.Helper()
		method := "GET"
		if body != "" {
			method = "POST"
		}
		q := httptest.NewRequest(method, path, strings.NewReader(body))
		q.Header.Set("X-Cloud", "1")
		q.Header.Set("Cookie", cookie)
		q.Header.Set("Range", header)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, q)
		if w.Code != want {
			t.Fatalf("%s got %d %s", path, w.Code, w.Body.String())
		}
		if c := w.Header().Get("Set-Cookie"); c != "" {
			cookie = strings.Split(c, ";")[0]
		}
		return w.Body.String()
	}
	post := func(path, body string) M {
		var m M
		check(json.Unmarshal([]byte(req("/api/"+path, body, "", 200)), &m))
		return m
	}
	req("/api/admin/state", "", "", 401)
	post("login", `{"password":"long-test-secret"}`)
	up := "/api/admin/upload/" + strings.Repeat("a", 64) + "?name=a.txt&size=6&offset="
	req(up+"0", "abc", "", 200)
	req(up+"3", "def", "", 200)
	req(up+"0", "abcdef", "", 200)
	entries, _ := os.ReadDir("storage/objects")
	if len(entries) != 1 {
		t.Fatal("dedup")
	}
	if strings.Contains(req("/api/public", "", "", 200), "a.txt") {
		t.Fatal("private data")
	}
	req("/api/ticket", `{"code":"public","id":1}`, "", 400)
	s := post("admin/action/share", `{"ids":[1],"password":"abc","resume":true,"maximum":1}`)
	code := str(s["code"])
	adminCookie := cookie
	cookie = ""
	req("/api/ticket", fmt.Sprintf(`{"id":1,"code":"%s","password":"bad"}`, code), "", 400)
	ticket := func() string {
		return str(post("ticket", fmt.Sprintf(`{"id":1,"code":"%s","password":"abc"}`, code))["url"])
	}
	url := ticket()
	req(url+"x", "", "", 400)
	req(url, "", "bytes=9-", 416)
	if req(url, "", "bytes=2-5", 206) != "cdef" || req(url, "", "bytes=0-2", 206) != "abc" {
		t.Fatal("invalid range")
	}
	req(url, "", "bytes=0-2", 400)
	req(ticket(), "", "", 400)
	if value("select sum(complete)||':'||sum(bytes) from hits") != "1:7" {
		t.Fatal("stats")
	}
	cookie = adminCookie
	post("admin/action/revoke", fmt.Sprintf(`{"code":"%s"}`, code))
	req(url, "", "bytes=0-1", 400)
	post("admin/action/edit", `{"id":1,"allowed":true,"name":"test","public":true}`)
	public := str(post("ticket", `{"id":1,"code":"public"}`)["url"])
	post("admin/action/edit", `{"id":1,"name":"test"}`)
	req(public, "", "", 400)
	for i := 0; i < 6; i++ {
		req(up+"0&file=1", "abcdef", "", 200)
	}
	if value("select count(*) from versions where file=1") != "5" {
		t.Fatal("retention")
	}
	backup()
	if len(backups()) != 1 {
		t.Fatal("backup")
	}
	if secret(seal("test")) != "test" {
		t.Fatal("encryption")
	}
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestSync(t *testing.T) {
	t.Chdir(t.TempDir())
	var err error
	db, err = sql.Open("sqlite", "test.db")
	check(err)
	defer db.Close()
	db.SetMaxOpenConns(1)
	run(schema)
	for _, p := range []string{"storage/temp", "storage/objects"} {
		check(os.MkdirAll(p, 0700))
	}
	key = make([]byte, 32)
	original := github.Transport
	defer func() { github.Transport = original }()
	rev := "v1"
	github.Transport = transport(func(r *http.Request) (*http.Response, error) {
		res := &http.Response{StatusCode: 200, Header: http.Header{}, ContentLength: -1}
		body := rev
		switch r.URL.Path {
		case "/repos/org/app/releases/latest":
			res.Header.Set("ETag", rev)
			if r.Header.Get("If-None-Match") == rev {
				res.StatusCode = 304
			}
			body = fmt.Sprintf(`{"tag_name":"%s","body":"notes","assets":[{"id":1,"name":"app.zip"}]}`, rev)
		case "/repos/org/app/releases/assets/1":
		case "/repos/org/app/contents/dir/test.txt":
			if r.URL.Query().Get("ref") != "main" {
				t.Error("branch")
			}
		default:
			t.Error(r.URL)
		}
		res.Body = io.NopCloser(strings.NewReader(body))
		return res, nil
	})
	subscribe(input{Repo: "https://github.com/org/app", Publish: true})
	id := <-tasks
	syncRepo(id)
	syncRepo(id)
	rev = "v2"
	syncRepo(id)
	if value("select count(*) from versions") != "2" || value("select public from files") != "1" {
		t.Fatal(rows("select * from subscriptions"))
	}
	subscribe(input{Repo: "org/app", Branch: "main", Asset: "dir/test.txt"})
	syncRepo(<-tasks)
	if value("select count(*) from files where public=0") != "1" {
		t.Fatal("branch")
	}
	r, _ := http.NewRequest("GET", "https://example.org/file", nil)
	if github.CheckRedirect(r, nil) == nil {
		t.Fatal("redirect")
	}
}
