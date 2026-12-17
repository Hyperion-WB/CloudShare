package main

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

func box() cipher.AEAD {
	b, e := aes.NewCipher(key)
	check(e)
	a, e := cipher.NewGCM(b)
	check(e)
	return a
}
func seal(s string) string {
	if s == "" {
		return ""
	}
	a := box()
	n := make([]byte, a.NonceSize())
	_, e := rand.Read(n)
	check(e)
	return base64.StdEncoding.EncodeToString(a.Seal(n, n, []byte(s), nil))
}
func secret(s string) string {
	if s == "" {
		return ""
	}
	b, e := base64.StdEncoding.DecodeString(s)
	check(e)
	a := box()
	n := a.NonceSize()
	p, e := a.Open(nil, b[:n], b[n:], nil)
	check(e)
	return string(p)
}

var allowedHosts = map[string]bool{"api.github.com": true, "release-assets.githubusercontent.com": true, "objects.githubusercontent.com": true, "raw.githubusercontent.com": true, "github-releases.githubusercontent.com": true}

func dial(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, e := net.SplitHostPort(addr)
	if e != nil || !allowedHosts[host] || port != "443" {
		return nil, errors.New("host denied")
	}
	ips, e := net.DefaultResolver.LookupIP(ctx, "ip4", host)
	if e != nil {
		return nil, e
	}
	for _, ip := range ips {
		v := ip.To4()
		if v == nil || !ip.IsGlobalUnicast() || ip.IsPrivate() || v[0] == 0 || v[0] >= 224 || v[0] == 100 && v[1] >= 64 && v[1] <= 127 || v[0] == 198 && (v[1] == 18 || v[1] == 19) {
			continue
		}
		d := net.Dialer{Timeout: 15 * time.Second}
		return d.DialContext(ctx, "tcp", net.JoinHostPort(ip.String(), port))
	}
	return nil, errors.New("address denied")
}

var github = &http.Client{Timeout: 2 * time.Hour, Transport: &http.Transport{DialContext: dial, TLSHandshakeTimeout: 15 * time.Second, ResponseHeaderTimeout: 30 * time.Second}, CheckRedirect: func(r *http.Request, via []*http.Request) error {
	r.Header.Del("Authorization")
	if len(via) > 4 || r.URL.Scheme != "https" || !allowedHosts[r.URL.Host] || r.URL.User != nil {
		return errors.New("redirect denied")
	}
	return nil
}}

func fetch(endpoint, accept, etag, token string) *http.Response {
	r, e := http.NewRequest("GET", "https://api.github.com/repos/"+endpoint, nil)
	check(e)
	r.Header.Set("Accept", accept)
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	if etag != "" {
		r.Header.Set("If-None-Match", etag)
	}
	res, e := github.Do(r)
	require(e == nil, "GitHub 网络连接失败")
	if res.StatusCode != 200 && res.StatusCode != 304 {
		res.Body.Close()
		panic("GitHub HTTP " + str(res.StatusCode))
	}
	return res
}

var tasks = make(chan int64, 100)
var pending = map[int64]bool{}

func queue(id int64) {
	if pending[id] {
		return
	}
	select {
	case tasks <- id:
		pending[id] = true
		run("update subscriptions set status='等待同步' where id=?", id)
	default:
		panic("队列已满")
	}
}
func subscribe(x input) {
	repo := strings.TrimSuffix(strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(x.Repo), "https://github.com/"), "/"), ".git")
	require(regexp.MustCompile("^[a-zA-Z0-9_-]+/[a-zA-Z0-9_-][a-zA-Z0-9._-]*$").MatchString(repo), "仓库格式应为 owner/repo")
	require(x.Branch == "" || x.Asset != "" && x.Tag == "", "分支模式需要文件路径，且不能同时指定 Tag")
	for _, p := range strings.Split(x.Asset, "/") {
		if x.Asset != "" {
			nameOK(p)
		}
	}
	id := run("insert into subscriptions(repo,asset,branch,tag,publish) values(?,?,?,?,?)", repo, x.Asset, x.Branch, x.Tag, x.Publish)
	queue(id)
}
func locked(fn func()) { mu.Lock(); defer mu.Unlock(); fn() }
func syncRepo(id int64) {
	defer func() {
		e := recover()
		locked(func() {
			delete(pending, id)
			if e != nil {
				msg := "同步失败"
				if s, ok := e.(string); ok {
					msg += " · " + s
				} else {
					log.Print(e)
				}
				run("update subscriptions set status=?,checked=? where id=?", msg, now(), id)
			}
		})
	}()
	var m M
	var token string
	locked(func() {
		m = one("select * from subscriptions where id=?", id)
		token = secret(get("github"))
		run("update subscriptions set status='同步中' where id=?", id)
	})
	repo, asset, branch, tag, etag := str(m["repo"]), str(m["asset"]), str(m["branch"]), str(m["tag"]), str(m["etag"])
	if m["file"] == nil {
		etag = ""
	}
	var res *http.Response
	var notes, next string
	if branch != "" {
		parts := strings.Split(asset, "/")
		for i, p := range parts {
			parts[i] = url.PathEscape(p)
		}
		res = fetch(repo+"/contents/"+strings.Join(parts, "/")+"?ref="+url.QueryEscape(branch), "application/vnd.github.raw+json", etag, token)
		next = res.Header.Get("ETag")
		asset = filepath.Base(asset)
		tag = branch + "-" + str(now())
	} else {
		route := "latest"
		if tag != "" {
			route = "tags/" + url.PathEscape(tag)
		}
		res = fetch(repo+"/releases/"+route, "application/vnd.github+json", etag, token)
		next = res.Header.Get("ETag")
		if res.StatusCode == 200 {
			defer res.Body.Close()
			var release struct {
				Tag    string `json:"tag_name"`
				Body   string
				Assets []struct {
					ID   int64
					Name string
				}
			}
			check(json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(&release))
			tag = release.Tag
			notes = release.Body
			var aid int64
			for _, a := range release.Assets {
				if asset == "" || asset == a.Name {
					aid = a.ID
					asset = a.Name
					break
				}
			}
			require(aid > 0, "未找到匹配的 Release 附件")
			res = fetch(repo+"/releases/assets/"+str(aid), "application/octet-stream", "", token)
		}
	}
	defer res.Body.Close()
	if res.StatusCode == 304 {
		locked(func() { run("update subscriptions set checked=?,status='已是最新' where id=?", now(), id) })
		return
	}
	p := path("temp", "github-"+uid())
	defer os.Remove(p)
	f, e := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	check(e)
	defer f.Close()
	var n int64
	for {
		space(8 << 20)
		k, e := io.CopyN(f, res.Body, 8<<20)
		n += k
		if e == io.EOF {
			break
		}
		check(e)
	}
	check(f.Close())
	require(res.ContentLength < 0 || n == res.ContentLength, "文件不完整")
	h := digest(p)
	locked(func() {
		cur := one("select * from subscriptions where id=?", id)
		fid := integer(cur, "file")
		if value("select hash from versions where file=? order by id desc limit 1", fid) != h {
			fid = save(p, h, n, asset, fid, tag, notes, "GitHub", integer(cur, "publish") == 1)
		}
		run("update subscriptions set checked=?,status='已是最新',file=?,etag=? where id=?", now(), fid, next, id)
	})
}
func safe(fn func()) {
	defer func() {
		if e := recover(); e != nil {
			log.Print(fmt.Sprint(e))
		}
	}()
	locked(fn)
}
func jobs() {
	go func() {
		for id := range tasks {
			syncRepo(id)
		}
	}()
	for tick := 0; ; tick++ {
		safe(func() {
			if tick%cfg.Sync == 0 {
				for _, s := range rows("select id from subscriptions order by checked") {
					queue(integer(s, "id"))
				}
			}
			if tick%60 != 0 {
				return
			}
			for k, x := range clients {
				if x.active == 0 && x.start < now()-3600 && x.ban < now() {
					delete(clients, k)
				}
			}
			if get("backup") != day() {
				backup()
				set("backup", day())
			}
			for _, dir := range []string{"temp", "objects"} {
				entries, _ := os.ReadDir(path(dir, ""))
				for _, d := range entries {
					p := path(dir, d.Name())
					i, e := d.Info()
					if e != nil || busy[p] {
						continue
					}
					if dir == "temp" {
						if time.Since(i.ModTime()) > 24*time.Hour {
							os.Remove(p)
						}
						continue
					}
					if value("select 1 from versions where hash=? union all select 1 from inbox where hash=? limit 1", d.Name(), d.Name()) != "" {
						continue
					}
					run("insert or ignore into garbage values(?,?)", d.Name(), now())
					if num(value("select marked from garbage where hash=?", d.Name())) < now()-8*86400 {
						if os.Remove(p) == nil {
							run("delete from garbage where hash=?", d.Name())
						}
					}
				}
			}
		})
		time.Sleep(time.Minute)
	}
}
