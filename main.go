package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/hex"
	"fmt"
	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"gopkg.in/yaml.v3"
	"io"
	"log"
	_ "modernc.org/sqlite"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

//go:embed 001.sql
var schema string
var cfg = struct {
	Listen, Storage              string
	Versions, Uploads, Downloads int
	Reserve                      int   `yaml:"reserve_mb"`
	IP                           int   `yaml:"per_ip"`
	Share                        int   `yaml:"per_share"`
	RPM                          int   `yaml:"requests_per_minute"`
	Site                         int64 `yaml:"site_mb"`
	Sync                         int   `yaml:"sync_minutes"`
	Proxy, Updates               bool
}{"127.0.0.1:8080", "storage", 5, 2, 16, 256, 4, 8, 300, 0, 30, false, false}

type M = map[string]any
type C = gin.Context

var db *sql.DB
var mu sync.Mutex
var key []byte
var uploads chan bool

func check(e error) {
	if e != nil {
		panic(e)
	}
}
func require(ok bool, msg string) {
	if !ok {
		panic(msg)
	}
}
func now() int64 { return time.Now().Unix() }
func uid() string {
	b := make([]byte, 20)
	_, e := rand.Read(b)
	check(e)
	return hex.EncodeToString(b)
}
func mac(s string) string {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(s))
	return hex.EncodeToString(h.Sum(nil))
}
func num(s string) int64 { i, _ := strconv.ParseInt(s, 10, 64); return i }
func str(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}
func run(q string, a ...any) int64 {
	r, e := db.Exec(q, a...)
	check(e)
	id, _ := r.LastInsertId()
	return id
}
func rows(q string, a ...any) []M {
	r, e := db.Query(q, a...)
	check(e)
	defer r.Close()
	cols, e := r.Columns()
	check(e)
	out := []M{}
	for r.Next() {
		m := M{}
		args := make([]any, len(cols))
		for i := range args {
			args[i] = new(any)
		}
		check(r.Scan(args...))
		for i, k := range cols {
			m[k] = *args[i].(*any)
		}
		out = append(out, m)
	}
	check(r.Err())
	return out
}
func one(q string, a ...any) M {
	r := rows(q, a...)
	require(len(r) > 0, "记录不存在或已失效")
	return r[0]
}
func value(q string, a ...any) string {
	var s sql.NullString
	e := db.QueryRow(q, a...).Scan(&s)
	if e != sql.ErrNoRows {
		check(e)
	}
	return s.String
}
func get(k string) string { return value("select v from settings where k=?", k) }
func set(k, v string)     { run("insert or replace into settings values(?,?)", k, v) }
func transaction(f func()) {
	run("begin immediate")
	defer func() {
		if e := recover(); e != nil {
			run("rollback")
			panic(e)
		}
	}()
	f()
	run("commit")
}
func event(s string) {
	run("insert into activity(time,message) values(?,?)", now(), s)
	run("delete from activity where id<(select max(id)-200 from activity)")
}
func hash(p string) string {
	if p == "" {
		return ""
	}
	b, e := bcrypt.GenerateFromPassword([]byte(p), 11)
	check(e)
	return string(b)
}
func valid(h, p string) bool { return bcrypt.CompareHashAndPassword([]byte(h), []byte(p)) == nil }
func admin(c *C) bool {
	s, _ := c.Cookie("session")
	t, sign, _ := strings.Cut(s, ".")
	return num(t) > now() && hmac.Equal([]byte(sign), []byte(mac(t+get("admin"))))
}
func body(c *C, v any) { require(c.ShouldBindJSON(v) == nil, "参数有误") }
func ok(c *C)          { c.JSON(200, M{"ok": true}) }

type client struct {
	submissions           int
	submitting            bool
	start, ban            int64
	requests, bad, active int
}

var clients = map[string]*client{}

func wrong(c *C) {
	x := clients[c.ClientIP()]
	x.bad++
	if x.bad >= 5 {
		x.ban = now() + 900
	}
	panic("密码错误")
}
func guard(c *C) {
	defer func() {
		if e := recover(); e != nil {
			msg, yes := e.(string)
			if !yes {
				log.Print(e)
				msg = "处理失败，请检查服务器日志"
			}
			if !c.Writer.Written() {
				c.AbortWithStatusJSON(400, M{"error": msg})
			}
		}
	}()
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "no-store")
	c.Header("Referrer-Policy", "no-referrer")
	mu.Lock()
	defer mu.Unlock()
	ip := c.ClientIP()
	x := clients[ip]
	if x == nil {
		x = &client{}
		clients[ip] = x
	}
	if now()-x.start >= 60 {
		x.start = now()
		x.requests = 0
		x.bad = 0
		x.submissions = 0
	}
	x.requests++
	if x.requests > cfg.RPM {
		x.ban = now() + 120
	}
	if x.ban > now() {
		c.AbortWithStatusJSON(429, M{"error": "请求过多，请稍后再试"})
		return
	}
	if c.Request.Method == "POST" {
		require(c.GetHeader("X-Cloud") == "1", "无效来源")
		switch c.FullPath() {
		case "/api/admin/upload/:id":
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8<<20)
		case "/api/submit":
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, guestMax)
		default:
			func() {
				mu.Unlock()
				defer mu.Lock()
				controller := http.NewResponseController(c.Writer)
				controller.SetReadDeadline(time.Now().Add(15 * time.Second))
				b, e := io.ReadAll(io.LimitReader(c.Request.Body, 256*1024+1))
				require(e == nil && len(b) <= 256*1024, "请求内容过大或超时")
				c.Request.Body = io.NopCloser(bytes.NewReader(b))
			}()
		}
	}
	if strings.HasPrefix(c.Request.URL.Path, "/api/admin/") && !admin(c) {
		c.AbortWithStatusJSON(401, M{"error": "请登录"})
		return
	}
	c.Next()
}
func router() *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.SetTrustedProxies(nil)
	if cfg.Proxy {
		check(r.SetTrustedProxies([]string{"127.0.0.1", "::1"}))
	}
	r.Static("/assets", "web/assets")
	for _, p := range []string{"/", "/admin", "/s/:code"} {
		r.GET(p, func(c *C) { c.File("web/index.html") })
	}
	a := r.Group("/api", guard)
	a.POST("/login", func(c *C) {
		var p struct{ Password string }
		body(c, &p)
		if !valid(get("admin"), p.Password) {
			wrong(c)
		}
		t := str(now() + 43200)
		c.SetSameSite(http.SameSiteStrictMode)
		c.SetCookie("session", t+"."+mac(t+get("admin")), 43200, "/", "", cfg.Proxy || c.Request.TLS != nil, true)
		ok(c)
	})
	a.POST("/logout", func(c *C) { c.SetCookie("session", "", -1, "/", "", false, true); ok(c) })
	a.GET("/public", public)
	a.POST("/submit", submitGuest)
	a.POST("/share/:code", viewShare)
	a.POST("/ticket", ticket)
	a.GET("/download/:token", download)
	a.GET("/direct/:code", direct)
	g := a.Group("/admin")
	g.GET("/state", state)
	g.POST("/action/:op", action)
	g.GET("/upload/:id", offset)
	g.POST("/upload/:id", upload)
	return r
}
func main() {
	if b, e := os.ReadFile("config.yaml"); e == nil {
		check(yaml.Unmarshal(b, &cfg))
	} else if !os.IsNotExist(e) {
		check(e)
	}
	require(cfg.Sync > 0 && cfg.Versions > 0 && cfg.Uploads > 0, "配置错误")
	uploads = make(chan bool, cfg.Uploads)
	for _, p := range []string{"data/backups", path("objects", ""), path("temp", "")} {
		check(os.MkdirAll(p, 0700))
	}
	var e error
	key, e = os.ReadFile("data/key")
	if os.IsNotExist(e) {
		key = make([]byte, 32)
		_, e = rand.Read(key)
		check(e)
		check(os.WriteFile("data/key", key, 0600))
	} else {
		check(e)
	}
	db, e = sql.Open("sqlite", "data/cloudshare.db")
	check(e)
	db.SetMaxOpenConns(1)
	run(schema)
	require(len(key) == 32, "密钥文件损坏")
	if get("admin") == "" || os.Getenv("RESET_ADMIN") == "1" {
		p := os.Getenv("ADMIN_PASSWORD")
		require(len(p) >= 12, "首次启动请设置 ADMIN_PASSWORD 环境变量（至少 12 字节）")
		set("admin", hash(p))
	}
	if len(os.Args) > 1 && os.Args[1] == "init" {
		check(db.Close())
		return
	}
	go jobs()
	log.Print(cfg.Listen)
	srv := &http.Server{Addr: cfg.Listen, Handler: router(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second, ReadTimeout: 30 * time.Minute, WriteTimeout: 2 * time.Minute}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	go func() {
		if e := srv.ListenAndServe(); e != http.ErrServerClosed {
			log.Fatal(e)
		}
	}()
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if e := srv.Shutdown(ctx); e != nil {
		log.Print(e)
	}
}
func path(dir, name string) string { return filepath.Join(cfg.Storage, dir, name) }
