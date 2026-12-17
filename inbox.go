package main

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"time"
)

const guestMax int64 = 50 << 20
const inboxMax int64 = 5 << 30

// guard holds mu across quota checks and metadata changes. Only the stream
// runs unlocked. Reserve the entire declared length before accepting bytes.
var inboxReserved int64

func inboxUsage() int64 { return inboxReserved + num(value("select sum(size) from inbox")) }

func submitGuest(c *C) {
	name := c.Query("name")
	nameOK(name)
	n := num(c.Query("size"))
	require(n > 0 && n <= guestMax, "文件不能为空，且不能超过 50 MB")
	require(c.Request.ContentLength < 0 || c.Request.ContentLength == n, "文件大小不符")
	ip := clients[c.ClientIP()]
	require(ip.submissions < 10 && !ip.submitting, "上传过于频繁，请稍后再试")
	require(n <= inboxMax-inboxUsage(), "待审核空间不足，请稍后再试")
	space(n + inboxReserved)
	select {
	case uploads <- true:
	default:
		panic("上传繁忙，请稍后再试")
	}
	inboxReserved += n
	ip.submitting = true
	ip.submissions++
	defer func() { inboxReserved -= n; ip.submitting = false; <-uploads }()
	f, e := os.CreateTemp(path("temp", ""), "guest-")
	check(e)
	p := f.Name()
	defer os.Remove(p)
	h := sha256.New()
	func() {
		mu.Unlock()
		defer mu.Lock()
		defer f.Close()
		ctl := http.NewResponseController(c.Writer)
		ctl.SetReadDeadline(time.Now().Add(10 * time.Minute))
		ctl.SetWriteDeadline(time.Now().Add(11 * time.Minute))
		written, err := io.CopyN(io.MultiWriter(f, h), c.Request.Body, n)
		require(err == nil && written == n, "上传中断或文件大小不符")
		var extra [1]byte
		_, err = io.ReadFull(c.Request.Body, extra[:])
		require(err == io.EOF, "文件超过申报大小")
	}()
	sum := hex.EncodeToString(h.Sum(nil))
	dest := path("objects", sum)
	_, err := os.Stat(dest)
	fresh := os.IsNotExist(err)
	if fresh {
		check(os.Rename(p, dest))
	} else {
		check(err)
	}
	transaction(func() {
		// Only objects first created by the inbox can be purged immediately.
		if fresh {
			run("insert or ignore into transient values(?)", sum)
		}
		run("insert into inbox(name,size,hash,created) values(?,?,?,?)", name, n, sum, now())
	})
	ok(c)
}

func review(id int64, approve bool) {
	item := one("select * from inbox where id=?", id)
	h := str(item["hash"])
	name := str(item["name"])
	require(idPattern.MatchString(h), "无效的文件摘要")
	purge := false
	transaction(func() {
		run("delete from inbox where id=?", id)
		if approve {
			require(length(path("objects", h)) == integer(item, "size"), "文件缺失或大小异常")
			fid := run("insert into files(name,folder,public) values(?,'访客上传',0)", name)
			v := run("insert into versions(file,tag,notes,size,hash,updated) values(?,'v1','',?,?,?)", fid, item["size"], h, now())
			run("update files set current=? where id=?", v, fid)
			run("delete from transient where hash=?", h)
			run("delete from garbage where hash=?", h)
			event("审核通过 · " + name)
		} else {
			purge = value("select 1 from transient where hash=? and not exists(select 1 from inbox where hash=?) and not exists(select 1 from versions where hash=?)", h, h, h) != ""
			if purge {
				run("delete from transient where hash=?", h)
			}
			event("拒绝上传 · " + name)
		}
	})
	if purge {
		os.Remove(path("objects", h))
	}
}
