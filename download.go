package main

import (
	"crypto/hmac"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func day() string { return time.Now().Format("2006-01-02") }
func share(code string) M {
	return one("select * from shares where code=? and enabled=1 and (expires=0 or expires>?)", code, now())
}
func unlock(c *C, s M, p string) {
	if s["password"] != "" && !valid(str(s["password"]), p) {
		wrong(c)
	}
}
func viewShare(c *C) {
	var x input
	body(c, &x)
	s := share(c.Param("code"))
	if s["password"] != "" && x.Password == "" {
		c.JSON(200, M{"locked": true, "expires": s["expires"]})
		return
	}
	unlock(c, s, x.Password)
	fs := rows(listing+"join links l on f.id=l.file where code=?", s["code"])
	for _, f := range fs {
		delete(f, "folder")
	}
	c.JSON(200, M{"announcements": board(), "files": fs, "expires": s["expires"]})
}

type grant struct {
	ID          int64
	Code, Nonce string
	Until       int64
	Preview     bool
}

func authorize(c *C, g grant) (M, M) {
	if g.Code == "review" {
		require(admin(c), "请先登录")
		return one("select name,size,hash,-id as id from inbox where id=?", g.ID), nil
	}
	f := one("select f.name,f.allowed,f.public,f.id,f.current,v.hash,v.size from files f join versions v on f.id=v.file where v.id=?", g.ID)
	switch g.Code {
	case "admin":
		require(admin(c), "请先登录")
	case "public":
		require(f["public"] == int64(1) && f["allowed"] == int64(1), "文件未开放下载")
	default:
		s := share(g.Code)
		require(f["current"] == g.ID && value("select file from links where code=? and file=?", g.Code, f["id"]) != "", "无权下载")
		return f, s
	}
	return f, nil
}
func issue(c *C, g grant, p string) string {
	_, s := authorize(c, g)
	if s != nil {
		unlock(c, s, p)
	}
	g.Nonce = uid()
	g.Until = now() + 900
	b, _ := json.Marshal(g)
	t := base64.RawURLEncoding.EncodeToString(b)
	return "/api/download/" + t + "." + mac(t)
}
func ticket(c *C) {
	var x struct {
		grant
		Password string
	}
	body(c, &x)
	require(!x.Preview || x.Code == "admin", "仅管理员可预览")
	c.JSON(200, M{"url": issue(c, x.grant, x.Password)})
}
func direct(c *C) {
	code := c.Param("code")
	s := share(code)
	if s["password"] != "" {
		c.Redirect(302, "/s/"+code)
		return
	}
	r := rows("select current from files join links on file=id where code=?", code)
	require(len(r) == 1, "请通过分享页下载")
	c.Redirect(302, issue(c, grant{ID: r[0]["current"].(int64), Code: code}, ""))
}

var live = map[string]int{}
var reserved = map[string]int64{}

func integer(m M, k string) int64 { return num(str(m[k])) }
func span(header string, size int64) (int64, int64, bool) {
	if header == "" {
		return 0, size, true
	}
	a, b, ok := strings.Cut(strings.TrimPrefix(header, "bytes="), "-")
	if !strings.HasPrefix(header, "bytes=") || !ok || strings.Trim(a+b, "0123456789") != "" {
		return 0, 0, false
	}
	l, r := num(a), size
	if a == "" {
		l = max(0, size-num(b))
	} else if b != "" {
		r = min(size, num(b)+1)
	}
	return l, r, l >= 0 && l < r
}
func record(g grant, start, n, size int64, failed bool) {
	var ranges [][2]int64
	check(json.Unmarshal([]byte(value("select spans from hits where ticket=?", g.Nonce)), &ranges))
	ranges = append(ranges, [2]int64{start, start + n})
	sort.Slice(ranges, func(i, j int) bool { return ranges[i][0] < ranges[j][0] })
	merged := [][2]int64{}
	for _, r := range ranges {
		i := len(merged) - 1
		if i < 0 || merged[i][1] < r[0] {
			merged = append(merged, r)
		} else {
			merged[i][1] = max(merged[i][1], r[1])
		}
	}
	b, _ := json.Marshal(merged)
	run("update hits set spans=?,bytes=bytes+?,complete=?,failed=failed+? where ticket=?", string(b), n, !failed && merged[0] == [2]int64{0, size}, failed, g.Nonce)
}
func download(c *C) {
	t, sig, _ := strings.Cut(c.Param("token"), ".")
	require(hmac.Equal([]byte(sig), []byte(mac(t))), "无效签名")
	b, e := base64.RawURLEncoding.DecodeString(t)
	check(e)
	var g grant
	check(json.Unmarshal(b, &g))
	require(g.Until > now(), "下载链接已过期，请重新获取")
	f, s := authorize(c, g)
	code := g.Code
	size := integer(f, "size")
	ip := clients[c.ClientIP()]
	require(ip.active < cfg.IP && live["*"] < cfg.Downloads && (s == nil || live[code] < cfg.Share) && live[g.Nonce] == 0, "并发已达上限")
	header := c.GetHeader("Range")
	if s != nil && integer(s, "resume") == 0 {
		require(header == "", "此分享不允许续传")
	} else {
		c.Header("Accept-Ranges", "bytes")
	}
	start, end, good := span(header, size)
	if !good {
		c.Header("Content-Range", "bytes */"+str(size))
		c.Status(416)
		return
	}
	count := end - start
	if cfg.Site > 0 {
		require(num(value("select sum(bytes) from hits"))+reserved["*"]+count <= cfg.Site<<20, "站点流量已用尽")
	}
	if s != nil {
		if limit := integer(s, "quota"); limit > 0 {
			require(num(value("select sum(bytes) from hits where code=?", code))+reserved[code]+count <= limit<<20, "分享流量已用尽")
		}
	}
	file, e := os.Open(path("objects", str(f["hash"])))
	check(e)
	defer file.Close()
	name := str(f["name"])
	kind, typ := "attachment", "application/octet-stream"
	if g.Preview {
		kind = "inline"
		switch ext := strings.ToLower(filepath.Ext(name)); ext {
		case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".pdf":
			typ = mime.TypeByExtension(ext)
		case ".txt", ".md", ".json", ".csv", ".log":
			typ = "text/plain; charset=utf-8"
		default:
			panic("不支持此格式预览")
		}
		c.Header("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	}
	existing := value("select complete from hits where ticket=?", g.Nonce)
	if existing == "" {
		if limit := integer(s, "maximum"); limit > 0 {
			require(num(value("select count(*) from hits where code=?", code)) < limit, "已达到下载次数上限")
		}
		if limit := integer(s, "daily"); limit > 0 {
			require(num(value("select count(*) from hits where code=? and day=?", code, day())) < limit, "今日次数已用尽")
		}
		run("insert into hits(ticket,code,file,name,day) values(?,?,?,?,?)", g.Nonce, code, f["id"], name, day())
	} else {
		require(header != "" && (existing != "1" || g.Preview), "请重新获取下载链接")
	}
	ip.active++
	for _, k := range []string{"*", code, g.Nonce} {
		live[k]++
		reserved[k] += count
	}
	var sent int64
	mu.Unlock()
	defer func() {
		mu.Lock()
		ip.active--
		for _, k := range []string{"*", code, g.Nonce} {
			live[k]--
			reserved[k] -= count
			if live[k] == 0 {
				delete(live, k)
				delete(reserved, k)
			}
		}
		record(g, start, sent, size, sent != count)
	}()
	c.Header("Content-Disposition", mime.FormatMediaType(kind, map[string]string{"filename": name}))
	c.Header("Content-Type", typ)
	c.Header("Content-Length", str(count))
	c.Header("X-Accel-Buffering", "no")
	if header != "" {
		c.Header("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end-1, size))
		c.Status(206)
	}
	r := io.NewSectionReader(file, start, count)
	speed := integer(s, "speed") * 1024
	begin := time.Now()
	for sent < count {
		block := min(int64(128<<10), count-sent)
		if speed > 0 {
			block = min(block, max(1, speed/4))
			select {
			case <-c.Request.Context().Done():
				return
			case <-time.After(time.Duration(float64(sent+block)/float64(speed)*1e9) - time.Since(begin)):
			}
		}
		http.NewResponseController(c.Writer).SetWriteDeadline(time.Now().Add(90 * time.Second))
		n, e := io.CopyN(c.Writer, r, block)
		sent += n
		if e != nil {
			return
		}
	}
}
