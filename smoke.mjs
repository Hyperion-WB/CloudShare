import { chromium } from "@playwright/test";
import { spawn } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import os from "node:os";
import { randomUUID } from "node:crypto";
import assert from "node:assert/strict";
const cwd = fs.mkdtempSync(path.join(os.tmpdir(), "cloudshare-test-")),
  password = randomUUID(),
  base = "http://127.0.0.1:18837";
fs.cpSync("web", path.join(cwd, "web"), { recursive: true });
fs.writeFileSync(path.join(cwd, "config.yaml"), "listen: 127.0.0.1:18837\n");
let child = spawn(
  path.resolve(process.platform === "win32" ? "cloudshare.exe" : "cloudshare"),
  [],
  { cwd, env: { ...process.env, ADMIN_PASSWORD: password }, stdio: "inherit" },
);
let browser;
try {
  browser = await chromium.launch(
    process.platform === "win32" ? { channel: "msedge" } : {},
  );
  let page = await browser.newPage();
  page.setDefaultTimeout(5000);
  const errors = [];
  page.on("pageerror", (e) => {
    errors.push(e);
    console.log(e);
  });
  page.on("console", (m) => {
    if (m.type() === "error") console.log(m.text());
  });
  await page.goto(base);
  await page.getByText("暂无公开文件").waitFor();
  await page.getByRole("button", { name: "上传文件" }).click();
  await page.locator(".dialog input[type=file]").setInputFiles({
    name: "访客.txt",
    mimeType: "text/plain",
    buffer: Buffer.from("guest"),
  });
  await page.getByText("文件已提交，等待管理员审核").waitFor();
  await page.getByText("暂无公开文件").waitFor();
  await page.getByTitle("切换主题").click();
  await page.getByTitle("切换主题").click();
  await page.goto(base + "/admin");
  await page.locator("input[type=password]").fill(password);
  await page.locator("form button").click();
  await page.getByText("文件管理", { exact: true }).click();
  await page.locator("input[type=file]").setInputFiles({
    name: "中文.txt",
    mimeType: "text/plain",
    buffer: Buffer.from("abcdef"),
  });
  await page.locator(".filename").waitFor();
  async function api(p, x) {
    const res = await page.request.fetch(base + "/api/" + p, {
      method: x ? "POST" : "GET",
      headers: { "X-Cloud": "1" },
      data: x,
    });
    assert.ok(res.ok(), await res.text());
    return res.json();
  }
  let f = (await api("admin/state")).files[0];
  assert.equal((await api("public")).files.length, 0);
  for (const title of ["列表视图", "网格视图", "列表视图"]) {
    const toggle = page.getByTitle(title);
    await toggle.click();
    assert.equal(await toggle.getAttribute("aria-pressed"), "true");
  }
  await page.locator(".lines .filename").click();
  await page.getByRole("dialog").waitFor();
  await page.keyboard.press("Escape");
  await page.locator(".overlay").waitFor({ state: "detached" });
  assert.ok(
    await page
      .locator(".filename")
      .evaluate((el) => el === document.activeElement),
  );
  await page.locator(".filename").click();
  await page.getByText("编辑 / 公开").click();
  await page.getByText("公开文件").click();
  await page.locator(".dialog .primary").click();
  await page.locator(".dialog").waitFor({ state: "hidden" });
  assert.equal((await api("public")).files.length, 1);
  await page.locator("aside").getByText("上传审核").click();
  await page.getByText("访客.txt").waitFor();
  await page.getByText("通过并私存").click();
  await page.getByText("暂无待审核文件").waitFor();
  await page.locator("aside").getByText("公告板").click();
  await page.getByText("新建公告").click();
  await page.getByLabel("公告标题").fill("测试通知");
  await page.getByLabel("公告正文").fill("<b>纯文本</b>");
  await page.locator(".dialog .primary").click();
  await page.getByText("测试通知").waitFor();
  const share = await api("admin/action/share", {
    ids: [f.id],
    password: "secret",
  });
  const tab = await browser.newPage();
  await tab.goto(base + "/s/" + share.code);
  await tab.getByPlaceholder("输入分享密码").fill("secret");
  assert.equal(await tab.locator(".board").count(), 0);
  await tab.getByText("查看文件").click();
  await tab.getByText("<b>纯文本</b>").waitFor({ timeout: 5000 });
  await tab.close();
  await page.getByText("撤下", { exact: true }).click();
  await page.getByText("发布", { exact: true }).waitFor();
  assert.equal((await api("public")).announcements.length, 0);
  assert.equal((await api("public")).files.length, 1);
  assert.equal(
    (await api("admin/state")).files.find((item) => item.name === "访客.txt")
      .public,
    0,
  );
  for (let i of [
    "分享管理",
    "公共下载中心",
    "GitHub 订阅",
    "文件版本",
    "下载统计",
    "系统设置",
  ])
    await page.locator("aside").getByText(i).click();
  await page.setViewportSize({ width: 375, height: 780 });
  const menu = page.getByRole("button", { name: "导航菜单" });
  await menu.click();
  await page.locator("aside.show").waitFor();
  await page.keyboard.press("Escape");
  await page.locator("aside").waitFor({ state: "hidden" });
  await menu.click();
  await page.locator(".menu-shade").click({ position: { x: 308, y: 110 } });
  await page.locator("aside").waitFor({ state: "hidden" });
  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.goto(base);
  await page.locator(".filename").waitFor();
  await page.locator(".filename").click();
  assert.equal(
    await page
      .locator(".dialog")
      .evaluate((el) => getComputedStyle(el).animationName),
    "none",
  );
  await page.getByRole("button", { name: "关闭" }).click();
  await page.locator(".overlay").waitFor({ state: "detached" });
  assert.ok(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  );
  assert.equal(errors.length, 0);
  console.log("Browser smoke OK");
} finally {
  if (browser) await browser.close();
  child.kill();
  await new Promise((r) => setTimeout(r, 400));
  fs.rmSync(cwd, { recursive: true, force: true });
}
