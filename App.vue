<script setup>
import { ref, computed, onMounted, watch, nextTick, onUnmounted } from "vue";
import {
  Cloud,
  CloudDownload,
  LayoutDashboard,
  FolderOpen,
  Link2,
  Globe,
  Github,
  History,
  ChartColumn,
  Settings,
  Sun,
  Moon,
  Search,
  Download,
  UploadCloud,
  Ellipsis,
  ArrowUpRight,
  Grid2x2,
  List,
  FileText,
  FileArchive,
  FileImage,
  File,
  FileCode,
  Lock,
  Copy,
  Trash2,
  RefreshCw,
  X,
  Check,
  Star,
  Menu,
  LogOut,
  ShieldCheck,
  Clock3,
  Flame,
  Layers,
  ArrowRight,
  HardDrive,
  ChevronRight,
  Folder,
  Eye,
  Plus,
  Inbox,
  Megaphone,
  PackageOpen,
  AlertCircle,
  LoaderCircle,
} from "lucide-vue-next";
import { sha256 } from "@noble/hashes/sha2.js";
import { bytesToHex } from "@noble/hashes/utils.js";
import QR from "qrcode";
const storage = localStorage;
const admin = location.pathname == "/admin",
  code = location.pathname.startsWith("/s/")
    ? location.pathname.split("/")[2]
    : "";
const tabs = [
    "仪表盘",
    "文件管理",
    "分享管理",
    "公共下载中心",
    "GitHub 订阅",
    "文件版本",
    "下载统计",
    "系统设置",
    "上传审核",
    "公告板",
  ],
  icons = [
    LayoutDashboard,
    FolderOpen,
    Link2,
    Globe,
    Github,
    History,
    ChartColumn,
    Settings,
    Inbox,
    Megaphone,
  ];
const theme = ref(localStorage.theme === "dark"),
  page = ref(0),
  menu = ref(false),
  data = ref({}),
  busy = ref(true),
  error = ref(""),
  login = ref(false),
  pass = ref(""),
  modal = ref(""),
  form = ref({}),
  notice = ref(""),
  pending = ref(false),
  search = ref(""),
  category = ref(""),
  sort = ref("默认排序"),
  grid = ref(true),
  selected = ref([]),
  drag = ref(false),
  progress = ref(null),
  picker = ref(),
  folder = ref(""),
  version = ref(null),
  qr = ref(""),
  link = ref(""),
  filter = ref("全部文件");
const dialog = ref(null);
const mobileToggle = ref(null);
let returnFocus;
watch(modal, async (title, previous) => {
  if (!previous) returnFocus = document.activeElement;
  await nextTick();
  if (title) dialog.value?.focus({ preventScroll: true });
  else returnFocus?.focus({ preventScroll: true });
});
function escape(e) {
  if (e.key !== "Escape" || e.isComposing) return;
  if (modal.value) modal.value = "";
  else if (menu.value) {
    menu.value = false;
    mobileToggle.value?.focus();
  }
}
onMounted(() => window.addEventListener("keydown", escape));
onUnmounted(() => window.removeEventListener("keydown", escape));
let timer;
function toast(s) {
  notice.value = s;
  clearTimeout(timer);
  timer = setTimeout(() => (notice.value = ""), 3800);
}
function go(i) {
  page.value = i;
  if (i === 8) load();
  menu.value = false;
  search.value = folder.value = category.value = "";
  selected.value = [];
  filter.value = "全部文件";
}
async function api(path, obj) {
  let r = await fetch(
    "/api/" + path,
    obj === undefined
      ? {}
      : {
          method: "POST",
          headers: { "X-Cloud": "1", "Content-Type": "application/json" },
          body: JSON.stringify(obj),
        },
  );
  if (r.status === 401) login.value = true;
  let x = await r.json();
  if (!r.ok) throw Error(x.error || "请求失败");
  return x;
}
async function load() {
  error.value = "";
  try {
    data.value = await (admin
      ? api("admin/state")
      : code
        ? api("share/" + code, { password: pass.value })
        : api("public"));
    login.value = false;
  } catch (e) {
    error.value = e.message;
  } finally {
    busy.value = false;
  }
}
async function enter() {
  pending.value = true;
  try {
    if (admin) {
      await api("login", { password: pass.value });
      pass.value = "";
    }
    await load();
  } catch (e) {
    error.value = e.message;
  } finally {
    pending.value = false;
  }
}
async function logout() {
  await api("logout", {});
  location.reload();
}
onMounted(() => {
  load();
  if (admin)
    setInterval(() => {
      if (
        !login.value &&
        !pending.value &&
        !modal.value &&
        [4, 7, 8].includes(page.value)
      )
        load();
    }, 8000);
});
const files = computed(() => data.value.files || []),
  cats = computed(() => [
    ...new Set(files.value.map((f) => f.category).filter(Boolean)),
  ]),
  folders = computed(() => [
    ...new Set(files.value.map((f) => f.folder).filter(Boolean)),
  ]);
const list = computed(() => {
  let r = files.value.filter(
    (f) =>
      (!category.value || f.category === category.value) &&
      (!folder.value || f.folder === folder.value) &&
      (filter.value != "推荐文件" || f.featured) &&
      [f.name, f.description, f.category]
        .join(" ")
        .toLowerCase()
        .includes(search.value.toLowerCase()),
  );
  return r.sort(
    (a, b) =>
      ({
        文件名称: a.name.localeCompare(b.name),
        文件大小: b.size - a.size,
        热门下载: b.downloads - a.downloads,
        最新更新: b.updated - a.updated,
      })[sort.value] ?? 0,
  );
});
const stats = computed(() => data.value.stats || []),
  today = computed(
    () => stats.value.find((d) => d.day === data.value.today) || {},
  ),
  total = (k) => stats.value.reduce((s, d) => s + d[k], 0);
const active = (s) =>
  s.enabled &&
  (!s.expires || s.expires > Date.now() / 1000) &&
  (!s.maximum || s.starts < s.maximum) &&
  (!s.quota || s.bytes < s.quota * 1048576);
const metrics = computed(() => [
  ["文件总数", files.value.length, Folder],
  ["已用空间", size(data.value.usage), HardDrive],
  ["今日下载", today.value.complete || 0, Download],
  ["累计下载", total("complete"), CloudDownload],
  ["今日流量", size(today.value.bytes), ChartColumn],
  ["活跃分享", data.value.shares?.filter(active).length, Link2],
  ["GitHub 订阅", data.value.subs?.length, Github],
  ["失败请求", total("failed"), AlertCircle],
]);
const versions = (f) =>
  (data.value.versions || []).filter((v) => v.file === f.id);
function size(n = 0) {
  let i = Math.min(4, Math.floor(Math.log(n || 1) / Math.log(1024)));
  return +(n / 1024 ** i).toFixed(2) + " " + ["B", "KB", "MB", "GB", "TB"][i];
}
const date = (t) =>
  t ? new Date(t * 1000).toLocaleString("zh-CN", { hour12: false }) : "—";
const ext = (f) =>
  f.name.includes(".") ? f.name.split(".").pop().toLowerCase() : "";
function icon(f) {
  let e = ext(f);
  return /^(zip|7z|rar|gz|tar)$/.test(e)
    ? FileArchive
    : /^(png|jpg|jpeg|webp|gif)$/.test(e)
      ? FileImage
      : /^(txt|pdf|docx|md|csv|log)$/.test(e)
        ? FileText
        : /^(json|js|go|py)$/.test(e)
          ? FileCode
          : File;
}
function open(m, f = {}) {
  modal.value = m;
  form.value = { ...f };
  for (let k of ["public", "allowed", "featured"]) form.value[k] = !!f[k];
}
function share(ids) {
  open("创建分享", {
    ids,
    resume: true,
    daily: 0,
    maximum: 0,
    speed: 0,
    quota: 0,
    password: "",
  });
}
async function showLink(c, direct = false) {
  link.value = location.origin + (direct ? "/api/direct/" : "/s/") + c;
  qr.value = await QR.toDataURL(link.value, { width: 210 });
  open(direct ? "直链下载" : "分享链接");
}
async function copy(s) {
  try {
    await navigator.clipboard.writeText(s);
    toast("已复制到剪贴板");
  } catch {
    prompt("复制链接", s);
  }
}
async function action(op, x = {}, ask = "") {
  if (pending.value || (ask && !confirm(ask))) return;
  pending.value = true;
  try {
    let r = await api("admin/action/" + op, x);
    modal.value = "";
    await load();
    if (r.code) await showLink(r.code);
    else toast(op == "update" ? "更新请求已提交" : "操作成功");
    selected.value = [];
  } catch (e) {
    toast(e.message);
  } finally {
    pending.value = false;
  }
}
function submit() {
  let f = form.value;
  let op = {
    新建公告: "announce",
    编辑公告: "announce",
    编辑文件: "edit",
    创建分享: "share",
    添加订阅: "subscribe",
    修改密码: "password",
    "GitHub Token": "token",
    热更新: "update",
  }[modal.value];
  if (!op) return;
  if (op == "share")
    f.expires = f.until ? Math.floor(new Date(f.until).getTime() / 1000) : 0;
  if (op == "edit")
    f = {
      id: f.id,
      name: f.name,
      description: f.description,
      folder: f.folder,
      category: f.category,
      cover: f.cover,
      public: f.public,
      featured: f.featured,
      allowed: f.allowed,
      priority: f.priority,
    };
  action(op, f);
}
async function download(id, preview = false, review = false) {
  try {
    let r = await api("ticket", {
      id,
      preview,
      code: review ? "review" : admin ? "admin" : code || "public",
      password: pass.value,
    });
    if (preview) window.open(r.url, "_blank", "noopener");
    else location.assign(r.url);
  } catch (e) {
    toast(e.message);
  }
}
async function guestUpload(file) {
  if (!file || progress.value) return;
  if (!file.size || file.size > 50 * 1024 * 1024) {
    toast("请选择非空且不超过 50 MB 的文件");
    return;
  }
  modal.value = "";
  progress.value = { name: file.name, p: 0 };
  try {
    await new Promise((resolve, reject) => {
      const r = new XMLHttpRequest();
      const q = new URLSearchParams({ name: file.name, size: file.size });
      r.open("POST", "/api/submit?" + q);
      r.setRequestHeader("X-Cloud", "1");
      r.responseType = "json";
      r.upload.onprogress = (e) => {
        progress.value.p = Math.min(
          100,
          Math.floor((e.loaded * 100) / file.size),
        );
      };
      r.onload = () =>
        r.status === 200 && r.response?.ok
          ? resolve()
          : reject(Error(r.response?.error || "提交失败，请稍后重试"));
      r.onerror = () => reject(Error("网络中断，请重新上传"));
      r.send(file);
    });
    toast("文件已提交，等待管理员审核");
  } catch (e) {
    toast(e.message);
  } finally {
    progress.value = null;
  }
}
function pick(v = null) {
  version.value = v;
  picker.value.multiple = !v;
  picker.value.click();
}
async function upload(input, v = null) {
  if (progress.value) return;
  try {
    for (let file of Array.from(input)) {
      progress.value = { name: "校验 · " + file.name, p: 0 };
      let hasher = sha256.create();
      for (let offset = 0; offset < file.size; offset += 4194304) {
        hasher.update(
          new Uint8Array(
            await file.slice(offset, offset + 4194304).arrayBuffer(),
          ),
        );
        progress.value.p = Math.min(
          100,
          Math.floor(((offset + 4194304) / file.size) * 100),
        );
      }
      let checksum = bytesToHex(hasher.digest());
      let id = bytesToHex(
        sha256(
          new TextEncoder().encode(
            JSON.stringify([checksum, file.name, v?.id, folder.value]),
          ),
        ),
      );
      let path = "admin/upload/" + id,
        start = (await api(path)).offset;
      do {
        let chunk = file.slice(start, start + 4 * 1024 * 1024);
        let q = new URLSearchParams({
          checksum,
          offset: start,
          size: file.size,
          name: file.name,
          file: v?.id || 0,
          folder: folder.value,
          tag: v?.newtag || "",
          notes: v?.notes || "",
        });
        progress.value = {
          name: file.name,
          p: Math.floor((start * 100) / (file.size || 1)),
        };
        start = await new Promise((resolve, reject) => {
          let r = new XMLHttpRequest();
          r.open("POST", "/api/" + path + "?" + q);
          r.setRequestHeader("X-Cloud", "1");
          r.responseType = "json";
          r.upload.onprogress = (e) =>
            (progress.value.p = Math.floor(
              (100 * (start + e.loaded)) / (file.size || 1),
            ));
          r.onload = () =>
            r.status == 200
              ? resolve(r.response.offset)
              : reject(Error(r.response?.error || "上传失败"));
          r.onerror = () => reject(Error("网络中断，重新选择文件可续传"));
          r.send(chunk);
        });
      } while (start < file.size);
    }
    toast("上传完成");
    modal.value = "";
  } catch (e) {
    toast(e.message);
  } finally {
    progress.value = null;
    picker.value.value = "";
    await load();
  }
}
function drop(e) {
  drag.value = false;
  upload(e.dataTransfer.files);
}
</script>
<template>
  <div class="shell" :class="{ dark: theme, admin: admin && !login && !busy }">
    <header :inert="!!modal">
      <button
        v-if="admin && !login"
        class="mobile"
        ref="mobileToggle"
        aria-label="导航菜单"
        :aria-expanded="menu"
        @click="menu = !menu"
      >
        <X v-if="menu" /><Menu v-else /></button
      ><a class="brand" href="/"
        ><span><CloudDownload /></span>CloudShare</a
      >
      <nav v-if="!admin && !code">
        <button
          v-for="(n, i) in ['下载中心', '最新更新', '热门下载']"
          :class="{
            on: sort === n || (!i && !['最新更新', '热门下载'].includes(sort)),
          }"
          @click="
            sort = i ? n : '默认排序';
            filter = '全部文件';
          "
        >
          {{ n }}
        </button>
      </nav>
      <div class="flex items-center gap-2 ml-auto">
        <button
          title="切换主题"
          @click="
            theme = !theme;
            storage.theme = theme ? 'dark' : 'light';
          "
        >
          <Sun v-if="theme" /><Moon v-else /></button
        ><a v-if="!admin" class="btn" href="/admin"><ShieldCheck />管理登录</a
        ><button v-else-if="!login" @click="logout"><LogOut />退出</button>
      </div>
    </header>
    <section class="center" v-if="busy">
      <LoaderCircle class="animate-spin" />正在加载…
    </section>
    <form
      v-else-if="login || data.locked"
      @submit.prevent="enter"
      class="panel auth"
    >
      <Lock />
      <h1>{{ admin ? "管理员登录" : "此分享已加密" }}</h1>
      <input
        type="password"
        required
        v-model="pass"
        :placeholder="admin ? '输入管理员密码' : '输入分享密码'"
      />
      <p class="danger">{{ error }}</p>
      <button class="primary" :disabled="pending">
        {{ admin ? "登录" : "查看文件"
        }}<LoaderCircle class="animate-spin" v-if="pending" /><ArrowRight
          v-else
        />
      </button>
    </form>
    <section class="center" v-else-if="error">
      <AlertCircle />{{ error
      }}<button class="btn" @click="load">重新加载</button>
    </section>
    <template v-else>
      <Transition name="veil"
        ><div
          class="menu-shade"
          v-if="admin && menu"
          @click="menu = false"
        ></div
      ></Transition>
      <aside :inert="!!modal" v-if="admin" :class="{ show: menu }">
        <button
          v-for="(t, i) in tabs"
          :class="{ on: page === i }"
          @click="go(i)"
        >
          <component :is="icons[i]" />{{ t
          }}<small class="count" v-if="i === 8 && data.inbox?.length">{{
            data.inbox.length
          }}</small></button
        ><a href="/" target="_blank"><ArrowUpRight />访问下载中心</a>
      </aside>
      <main :key="page" :inert="!!modal">
        <input
          v-if="admin"
          type="file"
          hidden
          ref="picker"
          @change="upload($event.target.files, version)"
        />
        <div v-if="admin" class="row title">
          <h1>{{ tabs[page] }}</h1>
          <button
            v-if="page === 4"
            class="primary"
            @click="open('添加订阅', { publish: false })"
          >
            <Plus />添加订阅</button
          ><button v-if="page === 1 || !page" class="primary" @click="pick()">
            <UploadCloud />上传文件
          </button>
        </div>
        <section v-else-if="!code" class="hero">
          <div class="relative z-10">
            <small
              ><span class="dot"></span> CLOUDSHARE &nbsp; / &nbsp;
              DOWNLOADS</small
            >
            <h1>公共下载中心</h1>
            <p>搜索公开文件，获取最新版本与历史更新。</p>
            <label class="search"
              ><Search /><input
                v-model="search"
                placeholder="搜索文件名称、分类或说明"
                type="search" /><button v-if="search" @click="search = ''">
                <X /></button
            ></label>
          </div>
          <div class="art" aria-hidden="true">
            <div class="orbit"></div>
            <div class="orbit inner"></div>
            <div class="sheet"></div>
            <div class="sheet second"></div>
            <div class="cloud"><CloudDownload /></div>
            <span class="spark">✦</span><span class="spark two">✦</span>
          </div>
        </section>
        <div v-else class="title">
          <h1>分享文件</h1>
          <p>
            {{ data.expires ? "有效期至 " + date(data.expires) : "长期有效" }}
          </p>
        </div>
        <section
          v-if="!admin && data.announcements?.length"
          class="panel board"
        >
          <h3 class="flex items-center gap-2"><Megaphone />公告板</h3>
          <details
            v-for="(a, i) in data.announcements"
            :key="a.id"
            :open="i === 0"
          >
            <summary>
              {{ a.title }} <small>{{ date(a.updated) }}</small>
            </summary>
            <p class="whitespace-pre-wrap">{{ a.content }}</p>
          </details>
        </section>
        <Transition name="transfer"
          ><div class="panel" v-if="progress">
            <p>{{ progress.name }} · {{ progress.p }}%</p>
            <progress :key="progress.name" max="100" :value="progress.p" /></div
        ></Transition>
        <template v-if="admin && [0, 6].includes(page)">
          <div class="metrics">
            <div class="panel" v-for="[n, val, ic] in metrics">
              <component :is="ic" />
              <p>{{ n }}</p>
              <h2>{{ val }}</h2>
            </div>
          </div>
          <div class="split">
            <div class="panel">
              <h3>每日下载趋势</h3>
              <div class="bars">
                <div
                  v-for="d in stats.slice(0, 14).reverse()"
                  :title="d.day + ' · ' + d.complete"
                >
                  <small>{{ d.complete }}</small><i
                    :style="{
                      height:
                        3 +
                        (110 * d.complete) /
                          Math.max(
                            1,
                            ...stats.slice(0, 14).map((x) => x.complete),
                          ) +
                        'px',
                    }"
                  ></i
                  ><small>{{ d.day.slice(5) }}</small>
                </div>
                <p v-if="!stats.length">暂无下载记录</p>
              </div>
            </div>
            <div class="panel">
              <h3>热门文件</h3>
              <div
                v-for="f in [...files]
                  .filter((x) => x.downloads)
                  .sort((a, b) => b.downloads - a.downloads)
                  .slice(0, 5)"
                class="row item"
              >
                {{ f.name }}<b>{{ f.downloads }}</b>
              </div>
              <p v-if="!files.some((x) => x.downloads)">暂无完整下载</p>
            </div>
          </div>
          <div class="panel" v-if="!page">
            <h3>GitHub 更新状态</h3>
            <p v-for="s in data.subs">{{ s.repo }} · {{ s.status }}</p>
            <p v-if="!data.subs.length">尚未添加订阅</p>
          </div>
          <div class="panel" v-if="!page">
            <h3>最近活动</h3>
            <div class="row item" v-for="a in data.activity">
              {{ a.message }}<small>{{ date(a.time) }}</small>
            </div>
            <p v-if="!data.activity.length">暂无活动</p>
          </div>
          <div v-else class="panel">
            <div class="row item" v-for="d in stats">
              {{ d.day
              }}<span
                >开始 {{ d.starts }} · 完成 {{ d.complete }} · 失败
                {{ d.failed }} · {{ size(d.bytes) }}</span
              >
            </div>
            <p>
              累计开始 {{ total("starts") }} 次 · {{ size(total("bytes")) }}
            </p>
          </div>
        </template>
        <template v-if="!admin || [1, 3, 5].includes(page)">
          <button
            v-if="admin && page === 1"
            class="drop"
            :class="{ on: drag }"
            @dragover.prevent="drag = true"
            @dragleave="drag = false"
            @drop.prevent="drop"
            @click="pick()"
          >
            <UploadCloud />拖放文件至此，或点击上传
          </button>
          <div v-if="!code" class="row tools">
            <div class="flex gap-2 flex-wrap items-center">
              <input
                v-if="admin"
                type="search"
                placeholder="搜索文件"
                v-model="search"
              />
              <template v-else
                ><button
                  v-for="(n, i) in ['全部文件', '推荐文件']"
                  :class="{ chip: true, on: filter === n && !category }"
                  @click="
                    filter = n;
                    category = '';
                  "
                >
                  <Star v-if="i" /><Layers v-else />{{ n }}
                </button></template
              >
              <select v-if="folders.length && admin" v-model="folder">
                <option value="">所有文件夹</option>
                <option v-for="n in folders">{{ n }}</option>
              </select>
              <select v-model="category">
                <option value="">所有分类</option>
                <option v-for="n in cats">{{ n }}</option>
              </select>
              <button
                class="primary"
                v-if="selected.length"
                @click="share(selected)"
              >
                分享已选 ({{ selected.length }})
              </button>
            </div>
            <div class="flex gap-2 flex-wrap">
              <button
                v-if="!admin"
                class="primary guest-trigger"
                :disabled="!!progress"
                @click="open('访客上传')"
              >
                <UploadCloud />上传文件
              </button>
              <select v-model="sort">
                <option
                  v-for="n in [
                    '默认排序',
                    '最新更新',
                    '热门下载',
                    '文件大小',
                    '文件名称',
                  ]"
                >
                  {{ n }}
                </option>
              </select>
              <div class="switch" :class="{ linear: !grid }">
                <button
                  title="网格视图"
                  :aria-pressed="grid"
                  :class="{ on: grid }"
                  @click="grid = true"
                >
                  <Grid2x2 /></button
                ><button
                  title="列表视图"
                  :aria-pressed="!grid"
                  :class="{ on: !grid }"
                  @click="grid = false"
                >
                  <List />
                </button>
              </div>
            </div>
          </div>
          <h3 v-if="!admin && !code" class="mb-4">
            {{ category || (sort === "默认排序" ? filter : sort) }}
            <small>{{ list.length }}</small>
          </h3>
          <TransitionGroup
            tag="section"
            name="files"
            :key="grid"
            :class="grid ? 'cards' : 'lines'"
            v-if="list.length"
          >
            <article class="panel" v-for="f in list" :key="f.id">
              <div class="flex items-center gap-3">
                <input
                  v-if="admin && page === 1"
                  type="checkbox"
                  v-model="selected"
                  :value="f.id"
                /><img
                  v-if="f.cover"
                  :src="f.cover"
                  referrerpolicy="no-referrer"
                />
                <div v-else class="type" :class="'ext-' + ext(f)">
                  <component :is="icon(f)" />
                </div>
                <div class="min-w-0 grow">
                  <button class="filename" @click="open('文件详情', f)">
                    {{ f.name }}</button><small
                    >{{ ext(f).toUpperCase() || "文件" }} · {{ size(f.size) }} ·
                    {{ f.tag }}</small
                  >
                </div>
                <Star class="gold" v-if="f.featured" />
              </div>
              <p v-if="f.description" class="line-clamp-2">
                {{ f.description }}
              </p>
              <div class="row mt-auto">
                <small
                  >{{ f.category || "未分类" }} ·
                  {{ date(f.updated).split(" ")[0] }}</small
                >
                <div class="flex gap-1">
                  <template v-if="admin"
                    ><button
                      v-if="page === 3"
                      :class="{ on: f.public }"
                      @click="open('编辑文件', f)"
                    >
                      {{ f.public ? "已公开" : "未公开" }}</button
                    ><button
                      v-else-if="page === 5"
                      @click="open('文件详情', f)"
                    >
                      版本 ({{ versions(f).length }})</button
                    ><button v-else title="分享" @click="share([f.id])">
                      <Link2 /></button
                    ><button title="更多操作" @click="open('文件详情', f)">
                      <Ellipsis /></button
                  ></template>
                  <button
                    v-else
                    class="primary"
                    :disabled="!code && !f.allowed"
                    @click="download(f.current)"
                  >
                    <Download />{{ code || f.allowed ? "下载" : "仅展示" }}
                  </button>
                </div>
              </div>
            </article>
          </TransitionGroup>
          <div v-else class="panel center">
            <div class="empty"><PackageOpen /></div>
            <h3>
              {{
                search || category || filter !== "全部文件"
                  ? "没有匹配的文件"
                  : admin
                    ? "还没有文件"
                    : "暂无公开文件"
              }}
            </h3>
            <p>
              {{
                search || category || filter !== "全部文件"
                  ? "尝试其他关键词或分类"
                  : admin
                    ? "上传第一个文件，开始管理你的云端空间。"
                    : "管理员发布的文件将在这里显示。"
              }}
            </p>
          </div>
        </template>

        <template v-if="admin && page === 9">
          <div class="row mb-4">
            <p>发布后展示在下载中心和所有分享页，密码分享需验证后查看。</p>
            <button
              class="primary"
              @click="open('新建公告', { published: true })"
            >
              <Plus />新建公告
            </button>
          </div>
          <div class="panel center" v-if="!data.announcements.length">
            <Megaphone />暂无公告
          </div>
          <article
            class="panel mb-4"
            v-for="a in data.announcements"
            :key="a.id"
          >
            <h3>{{ a.title }}</h3>
            <p class="whitespace-pre-wrap">{{ a.content }}</p>
            <div class="row">
              <small
                >{{ a.published ? "已发布" : "未发布" }} ·
                {{ date(a.updated) }}</small
              >
              <div class="flex flex-wrap">
                <button
                  @click="open('编辑公告', { ...a, published: !!a.published })"
                >
                  编辑
                </button>
                <button
                  @click="action('announce', { ...a, published: !a.published })"
                >
                  {{ a.published ? "撤下" : "发布" }}
                </button>
                <button
                  class="danger"
                  @click="
                    action('unannounce', { id: a.id }, '确定删除这条公告？')
                  "
                >
                  <Trash2 />删除
                </button>
              </div>
            </div>
          </article></template
        >
        <template v-if="admin && page === 8">
          <section class="panel mb-4">
            <div class="row">
              <h3>待审核 · {{ data.inbox.length }} 个文件</h3>
              <button @click="load"><RefreshCw />刷新</button>
            </div>
            <p>
              临时空间已用 {{ size(data.inboxUsed) }} /
              {{ size(data.inboxMax) }}，含正在上传的文件。
            </p>
            <progress
              :value="data.inboxUsed"
              :max="data.inboxMax"
              aria-label="临时空间用量"
            />
            <p>
              通过后转入「文件管理 →
              访客上传」，默认私有。可在编辑文件时选择公开。请谨慎检查陌生文件。
            </p>
          </section>
          <div v-if="!data.inbox.length" class="panel center">
            <Inbox />
            <h3>暂无待审核文件</h3>
          </div>
          <article class="panel mb-4" v-for="f in data.inbox" :key="f.id">
            <div class="row">
              <div>
                <h3>{{ f.name }}</h3>
                <p>{{ size(f.size) }} · {{ date(f.created) }}</p>
              </div>
              <div class="flex gap-2 flex-wrap">
                <button @click="download(f.id, false, true)">
                  <Download />下载检查
                </button>
                <button
                  class="danger"
                  :disabled="pending"
                  @click="action('reject', { id: f.id }, '拒绝并删除此投稿？')"
                >
                  <X />拒绝
                </button>
                <button
                  class="primary"
                  :disabled="pending"
                  @click="action('approve', { id: f.id })"
                >
                  <Check />通过并私存
                </button>
              </div>
            </div>
            <small>SHA-256 · {{ f.hash }}</small>
          </article>
        </template>
        <template v-if="admin && page === 2"
          ><div class="panel row" v-for="s in data.shares">
            <div>
              <h3>{{ s.names }}</h3>
              <p>
                {{
                  active(s)
                    ? "生效中"
                    : s.enabled
                      ? "已到期或达到限制"
                      : "已禁用"
                }}
                · {{ s.locked ? "密码保护" : "免密" }} · {{ s.starts }} 次 ·
                {{ size(s.bytes || 0) }} ·
                {{ s.expires ? date(s.expires) + " 到期" : "长期有效" }}
              </p>
            </div>
            <div class="flex flex-wrap">
              <button @click="showLink(s.code)">链接与二维码</button
              ><button
                v-if="!s.locked && s.count === 1"
                @click="showLink(s.code, true)"
              >
                直链</button
              ><button
                @click="action('toggle', { code: s.code, enabled: !s.enabled })"
              >
                {{ s.enabled ? "禁用" : "恢复" }}</button
              ><button
                class="danger"
                @click="action('revoke', { code: s.code }, '永久删除此分享？')"
              >
                <Trash2 />
              </button>
            </div>
          </div>
          <div v-if="!data.shares.length" class="panel center">
            <Link2 />暂无分享<button class="btn" @click="go(1)">
              选择文件创建分享
            </button>
          </div></template
        >
        <template v-if="admin && page === 4"
          ><div class="panel row" v-for="s in data.subs">
            <div>
              <h3>{{ s.repo }}</h3>
              <p>
                {{ s.branch || s.tag || "最新 Release" }} ·
                {{ s.asset || "首个附件" }} ·
                {{ s.publish ? "自动公开" : "保留文件权限" }}
              </p>
              <p>{{ s.status }} · {{ date(s.checked) }}</p>
            </div>
            <div class="flex">
              <button
                @click="action('publish', { id: s.id, publish: !s.publish })"
              >
                {{
                  s.publish ? "关闭自动公开" : "开启自动公开"
                }}</button><button @click="action('sync', { id: s.id })">
                <RefreshCw />立即同步</button
              ><button
                @click="
                  action(
                    'unsubscribe',
                    { id: s.id },
                    '取消订阅？已保存文件会保留。',
                  )
                "
              >
                <Trash2 />
              </button>
            </div>
          </div>
          <div class="panel center" v-if="!data.subs.length">
            <Github />暂无订阅
          </div></template
        >
        <template v-if="admin && page === 7"
          ><div class="panel">
            <h3>安全与存储</h3>
            <p>
              每个文件保留 {{ data.keep }} 个版本，全站流量{{
                data.limit ? data.limit + " MB" : "不限"
              }}。
            </p>
            <div class="flex flex-wrap">
              <button @click="open('修改密码')">修改密码</button
              ><button @click="open('GitHub Token')">
                GitHub Token · {{ data.token ? "已配置" : "未配置" }}
              </button>
            </div>
          </div>
          <div class="panel">
            <div class="row">
              <h3>数据库备份</h3>
              <button class="btn" @click="action('backup')">立即备份</button>
            </div>
            <p v-for="b in data.backups">{{ b }}</p>
          </div>
          <div class="panel">
            <h3>GitHub 热更新</h3>
            <p>
              {{
                data.updates
                  ? "从服务器指定的仓库构建，更新时服务会短暂重启。"
                  : "需先在服务器配置可信仓库并启用更新服务。"
              }}
            </p>
            <p>{{ data.status }}</p>
            <button v-if="data.updates" class="primary" @click="open('热更新')">
              <RefreshCw />检查并更新
            </button>
          </div></template
        >
      </main></template
    >
    <Transition name="veil"
      ><div class="overlay" v-if="modal" @mousedown.self="modal = ''">
        <form
          ref="dialog"
          :key="modal"
          tabindex="-1"
          role="dialog"
          aria-modal="true"
          :aria-label="modal"
          @submit.prevent="submit"
          class="panel dialog"
        >
          <div class="row mb-5">
            <h2>{{ modal }}</h2>
            <button type="button" aria-label="关闭" @click="modal = ''">
              <X />
            </button>
          </div>
          <template v-if="modal === '访客上传'">
            <p>每次提交一个文件，最大 50 MB。管理员审核通过后才能选择公开。</p>
            <input
              type="file"
              hidden
              ref="guestPicker"
              @change="
                guestUpload($event.target.files[0]);
                $event.target.value = '';
              "
            />
            <button
              type="button"
              class="drop my-4"
              :class="{ on: drag }"
              @dragover.prevent="drag = true"
              @dragleave="drag = false"
              @drop.prevent="
                drag = false;
                guestUpload($event.dataTransfer.files[0]);
              "
              @click="$refs.guestPicker.click()"
            >
              <UploadCloud />拖放文件或点击选择并提交
            </button>
            <small>请勿上传敏感信息或无权分享的文件。</small>
          </template>
          <template v-else-if="modal === '文件详情'"
            ><h3>{{ form.name }}</h3>
            <p class="whitespace-pre-wrap">{{ form.description }}</p>
            <p>
              {{ size(form.size) }} · {{ date(form.updated) }} ·
              {{ form.category || "未分类" }}
            </p>
            <small>SHA-256 · {{ form.hash }}</small>
            <div class="flex flex-wrap my-3" v-if="admin">
              <button type="button" @click="open('编辑文件', form)">
                编辑 / 公开</button
              ><button type="button" @click="open('上传新版本', form)">
                上传新版本</button
              ><button
                type="button"
                v-if="
                  /^(png|jpg|jpeg|webp|gif|pdf|txt|md|json|csv|log)$/.test(
                    ext(form),
                  )
                "
                @click="download(form.current, true)"
              >
                <Eye />预览</button
              ><button
                type="button"
                class="danger"
                @click="
                  action('delete', { id: form.id }, '删除文件及所有版本？')
                "
              >
                删除文件
              </button>
            </div>
            <button
              v-if="code"
              type="button"
              class="primary mt-4"
              @click="download(form.current)"
            >
              下载
            </button>
            <div class="item" v-for="v in versions(form)">
              <div class="row">
                <b>{{ v.tag }} {{ form.current === v.id ? "· 当前" : "" }}</b>
                <div class="flex">
                  <template v-if="admin && form.current !== v.id"
                    ><button
                      type="button"
                      @click="action('current', { id: v.id })"
                    >
                      设为当前</button
                    ><button
                      type="button"
                      @click="action('remove', { id: v.id }, '删除该版本？')"
                    >
                      <Trash2 /></button></template
                  ><button
                    type="button"
                    v-if="admin || form.allowed"
                    @click="download(v.id)"
                  >
                    <Download />
                  </button>
                </div>
              </div>
              <p>{{ date(v.updated) }} · {{ size(v.size) }}</p>
              <p class="whitespace-pre-wrap">{{ v.notes }}</p>
              <small>{{ v.hash }}</small>
            </div>
          </template>
          <div
            v-else-if="modal.includes('链接') || modal === '直链下载'"
            class="text-center"
          >
            <img class="mx-auto" :src="qr" />
            <p>{{ link }}</p>
            <button
              class="primary mx-auto mt-4"
              type="button"
              @click="copy(link)"
            >
              <Copy />复制链接
            </button>
          </div>
          <template v-else-if="modal === '上传新版本'"
            ><input
              placeholder="版本号（默认使用时间）"
              v-model="form.newtag"
            /><textarea placeholder="更新说明" v-model="form.notes" />
            <p v-if="progress">{{ progress.name }} · {{ progress.p }}%</p>
            <button
              type="button"
              class="primary"
              :disabled="!!progress"
              @click="pick(form)"
            >
              选择文件上传
            </button></template
          >
          <template v-else>
            <template v-if="modal === '新建公告' || modal === '编辑公告'">
              <label
                >公告标题<input required maxlength="80" v-model="form.title"
              /></label>
              <label
                >公告正文<textarea
                  required
                  rows="6"
                  maxlength="3000"
                  v-model="form.content"
                />
              </label>
              <label
                ><input type="checkbox" v-model="form.published" />
                发布到下载中心和分享页</label
              ></template
            >
            <template v-if="modal === '编辑文件'"
              ><label>文件名称<input required v-model="form.name" /></label>
              <div class="pair">
                <label
                  >文件夹<input
                    list="folders"
                    v-model="form.folder"
                    placeholder="输入或选择"
                  /><datalist id="folders">
                    <option v-for="n in folders">{{ n }}</option>
                  </datalist></label
                ><label
                  >分类<input list="cats" v-model="form.category" /><datalist
                    id="cats"
                  >
                    <option v-for="n in cats">{{ n }}</option>
                  </datalist></label
                >
              </div>
              <textarea
                v-model="form.description"
                placeholder="文件说明"
              /><input
                v-model="form.cover"
                type="url"
                placeholder="封面图片 HTTPS 地址"
              /><label
                >排序权重（越大越靠前）<input
                  type="number"
                  required
                  v-model.number="form.priority"
              /></label>
              <div class="flex flex-wrap gap-3">
                <label
                  v-for="(n, k) in {
                    public: '公开文件',
                    allowed: '允许公开下载',
                    featured: '推荐',
                  }"
                  ><input type="checkbox" v-model="form[k]" /> {{ n }}</label
                >
              </div>
              <p>公开后将展示全部保留版本。</p></template
            >
            <template v-if="modal === '创建分享'"
              ><p>已选 {{ form.ids.length }} 个文件 · 各项限制填 0 表示不限</p>
              <input
                placeholder="分享密码（可选）"
                v-model="form.password"
              /><label
                >过期时间（可选）<input
                  type="datetime-local"
                  v-model="form.until"
              /></label>
              <div class="pair">
                <label
                  v-for="(n, k) in {
                    maximum: '总次数',
                    daily: '每日次数',
                    quota: '总流量 (MB)',
                    speed: '速度 (KB/s)',
                  }"
                  >{{ n
                  }}<input
                    required
                    min="0"
                    type="number"
                    v-model.number="form[k]"
                /></label>
              </div>
              <label
                ><input type="checkbox" v-model="form.resume" />
                允许断点续传</label
              ></template
            >
            <template v-if="modal === '添加订阅'"
              ><input
                required
                v-model="form.repo"
                placeholder="GitHub 仓库地址或 owner/repo"
              /><input
                v-model="form.asset"
                placeholder="附件名（默认首个）或分支文件路径"
              /><input
                v-model="form.branch"
                placeholder="分支名（留空使用 Release）"
              /><input
                v-model="form.tag"
                placeholder="指定 Release Tag（可选）"
              /><label
                ><input type="checkbox" v-model="form.publish" />
                更新后自动公开</label
              ></template
            >
            <input
              v-if="modal === 'GitHub Token'"
              type="password"
              v-model="form.token"
              placeholder="新 Token，留空保存可清除"
            />
            <input
              v-if="modal === '修改密码'"
              required
              type="password"
              v-model="form.old"
              placeholder="原密码"
            />
            <input
              v-if="['修改密码', '热更新'].includes(modal)"
              required
              type="password"
              v-model="form.password"
              :placeholder="
                modal === '热更新'
                  ? '输入管理员密码确认执行更新'
                  : '新密码（至少 12 字节）'
              "
            />
            <button class="primary w-full mt-3" :disabled="pending">
              <LoaderCircle class="animate-spin" v-if="pending" />{{
                modal === "热更新" ? "确认更新" : "确定"
              }}
            </button>
          </template>
        </form>
      </div>
    </Transition>
    <Transition name="notice"
      ><div class="toast" role="status" v-if="notice" :key="notice">
        {{ notice }}
      </div></Transition
    >
  </div>
</template>
