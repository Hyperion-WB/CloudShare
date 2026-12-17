package main

import (
	"crypto/sha256"
	"encoding/hex"
	"github.com/shirou/gopsutil/v4/disk"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var busy = map[string]bool{}
var idPattern = regexp.MustCompile("^[a-f0-9]{64}$")

func temp(c *C) string {
	id := c.Param("id")
	require(idPattern.MatchString(id), "上传标识无效")
	return path("temp", id)
}
func length(p string) int64 {
	s, e := os.Stat(p)
	if os.IsNotExist(e) {
		return 0
	}
	check(e)
	return s.Size()
}
func offset(c *C) { c.JSON(200, M{"offset": length(temp(c))}) }
func space(n int64) {
	s, e := disk.Usage(cfg.Storage)
	check(e)
	require(s.Free > uint64((int64(cfg.Reserve)<<20)+n), "磁盘剩余空间不足")
}
func upload(c *C) {
	p := temp(c)
	require(!busy[p], "上传进行中")
	select {
	case uploads <- true:
	default:
		panic("上传繁忙，请重试")
	}
	busy[p] = true
	defer func() { delete(busy, p); <-uploads }()
	start := length(p)
	total := num(c.Query("size"))
	require(start == num(c.Query("offset")) && total >= start, "请重新选择文件续传")
	space(8 << 20)
	mu.Unlock()
	defer mu.Lock()
	func() {
		f, e := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
		check(e)
		defer f.Close()
		_, e = io.Copy(f, io.LimitReader(c.Request.Body, total-start))
		check(e)
	}()
	n := length(p)
	if n == total {
		h := digest(p)
		if expected := c.Query("checksum"); expected != "" && expected != h {
			os.Remove(p)
			panic("校验失败，请重新上传")
		}
		mu.Lock()
		defer mu.Unlock()
		save(p, h, n, c.Query("name"), num(c.Query("file")), c.Query("tag"), c.Query("notes"), c.Query("folder"), false)
	}
	c.JSON(200, M{"offset": n})
}
func digest(p string) string {
	f, e := os.Open(p)
	check(e)
	defer f.Close()
	h := sha256.New()
	_, e = io.Copy(h, f)
	check(e)
	return hex.EncodeToString(h.Sum(nil))
}
func nameOK(s string) {
	require(strings.TrimSpace(s) != "" && len(s) <= 255 && !strings.ContainsAny(s, "/\\\r\n\x00") && s != "." && s != "..", "文件名无效")
}
func save(p, h string, n int64, name string, id int64, tag, notes, folder string, publish bool) int64 {
	nameOK(name)
	dest := path("objects", h)
	if _, e := os.Stat(dest); os.IsNotExist(e) {
		check(os.Rename(p, dest))
	} else {
		check(e)
		check(os.Remove(p))
	}
	transaction(func() {
		if id == 0 {
			id = run("insert into files(name,folder) values(?,?)", name, folder)
		}
		if tag == "" {
			tag = time.Now().Format("20060102-150405")
		}
		run("delete from transient where hash=?", h)
		run("delete from garbage where hash=?", h)
		v := run("insert into versions(file,tag,notes,size,hash,updated) values(?,?,?,?,?,?)", id, tag, notes, n, h, now())
		run("update files set current=?,public=max(public,?) where id=?", v, publish, id)
		run("delete from versions where file=? and id not in (select id from versions where file=? order by id desc limit ?)", id, id, cfg.Versions)
		event("保存文件 · " + name)
	})
	return id
}

const listing = "select f.*,v.tag,v.size,v.hash,v.updated,coalesce((select sum(complete) from hits where file=f.id),0) downloads from files f join versions v on f.current=v.id "

func board() []M {
	return rows("select id,title,content,updated from announcements where published=1 order by updated desc,id desc")
}
func public(c *C) {
	fs := rows(listing + "where public=1 order by priority desc,updated desc")
	for _, f := range fs {
		delete(f, "folder")
	}
	c.JSON(200, M{"announcements": board(), "files": fs, "versions": rows("select v.* from versions v join files f on f.id=v.file where public=1 order by v.id desc")})
}
func state(c *C) {
	status, _ := os.ReadFile("data/update.status")
	c.JSON(200, M{"announcements": rows("select * from announcements order by updated desc,id desc"), "inbox": rows("select * from inbox order by id desc"), "inboxUsed": inboxUsage(), "inboxMax": inboxMax, "files": rows(listing + "order by updated desc"), "versions": rows("select * from versions order by id desc"), "shares": rows("select code,password!='' locked,expires,maximum,daily,quota,speed,resume,enabled,created,(select count(*) from links where links.code=s.code) count,(select group_concat(name,'、') from files join links on file=id where links.code=s.code) names,(select count(*) from hits where code=s.code) starts,(select sum(bytes) from hits where code=s.code) bytes from shares s order by created desc"), "subs": rows("select * from subscriptions"), "activity": rows("select * from activity order by id desc limit 12"), "usage": num(value("select sum(size) from (select distinct hash,size from versions)")), "stats": rows("select day,count(*) starts,sum(complete) complete,sum(failed) failed,sum(bytes) bytes from hits group by day order by day desc"), "today": day(), "token": get("github") != "", "updates": cfg.Updates, "status": string(status), "limit": cfg.Site, "keep": cfg.Versions, "backups": backups()})
}

type input struct {
	Title, Content                                                                                   string
	Published                                                                                        bool
	ID, File, Expires, Maximum, Daily, Quota, Speed                                                  int64
	Priority                                                                                         int
	Name, Folder, Category, Description, Cover, Code, Password, Old, Repo, Asset, Branch, Tag, Token string
	Public, Allowed, Featured, Enabled, Resume, Publish                                              bool
	IDs                                                                                              []int64
}

func action(c *C) {
	var x input
	body(c, &x)
	switch c.Param("op") {
	case "announce":
		title, content := strings.TrimSpace(x.Title), strings.TrimSpace(x.Content)
		require(title != "" && content != "" && len([]rune(title)) <= 80 && len([]rune(content)) <= 3000, "请填写公告标题和正文，最多 80 和 3000 字")
		if x.ID == 0 {
			run("insert into announcements(title,content,published,updated) values(?,?,?,?)", title, content, x.Published, now())
		} else {
			run("update announcements set title=?,content=?,published=?,updated=? where id=?", title, content, x.Published, now(), x.ID)
		}
	case "unannounce":
		run("delete from announcements where id=?", x.ID)
	case "approve", "reject":
		review(x.ID, c.Param("op") == "approve")
	case "edit":
		nameOK(x.Name)
		require(x.Cover == "" || strings.HasPrefix(x.Cover, "https://"), "请输入 HTTPS 封面地址")
		run("update files set name=?,folder=?,category=?,description=?,cover=?,featured=?,public=?,allowed=?,priority=? where id=?", x.Name, x.Folder, x.Category, x.Description, x.Cover, x.Featured, x.Public, x.Allowed, x.Priority, x.ID)
	case "delete":
		run("delete from files where id=?", x.ID)
		run("delete from shares where not exists(select 1 from links where links.code=shares.code)")
	case "current":
		run("update files set current=? where id=(select file from versions where id=?)", x.ID, x.ID)
	case "remove":
		require(value("select id from files where current=?", x.ID) == "", "不能删除当前版本")
		run("delete from versions where id=?", x.ID)
	case "share":
		require(len(x.IDs) > 0 && x.Maximum >= 0 && x.Daily >= 0 && x.Speed >= 0 && x.Quota >= 0 && x.Quota < 1<<40 && x.Speed < 1<<30, "请检查分享参数")
		code := uid()
		transaction(func() {
			run("insert into shares values(?,?,?,?,?,?,?,?,1,?)", code, hash(x.Password), x.Expires, x.Maximum, x.Daily, x.Quota, x.Speed, x.Resume, now())
			for _, id := range x.IDs {
				run("insert into links values(?,?)", code, id)
			}
		})
		c.JSON(200, M{"code": code})
		return
	case "toggle":
		run("update shares set enabled=? where code=?", x.Enabled, x.Code)
	case "revoke":
		run("delete from shares where code=?", x.Code)
	case "password":
		if !valid(get("admin"), x.Old) {
			wrong(c)
		}
		require(len(x.Password) >= 12, "新密码至少 12 字节")
		set("admin", hash(x.Password))
	case "subscribe":
		subscribe(x)
	case "publish":
		run("update subscriptions set publish=? where id=?", x.Publish, x.ID)
	case "sync":
		queue(x.ID)
	case "unsubscribe":
		run("delete from subscriptions where id=?", x.ID)
	case "token":
		set("github", seal(x.Token))
	case "backup":
		backup()
	case "update":
		require(cfg.Updates && valid(get("admin"), x.Password), "更新未启用或密码错误")
		check(os.WriteFile("data/update.request", []byte("update"), 0600))
	default:
		panic("未知操作")
	}
	event("管理操作 · " + c.Param("op") + " " + str(x.ID))
	ok(c)
}
func backups() []string { ps, _ := filepath.Glob("data/backups/*.db"); return ps }
func backup() {
	p := "data/backups/" + time.Now().Format("20060102-150405.000000") + ".db"
	run("vacuum into ?", p)
	ps, _ := filepath.Glob("data/backups/[0-9]*.db")
	for len(ps) > 7 {
		os.Remove(ps[0])
		ps = ps[1:]
	}
}
