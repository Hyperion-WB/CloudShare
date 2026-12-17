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
  await page.getByTitle("切换主题").click();
  await page.getByTitle("切换主题").click();
  await page.goto(base + "/admin");
  await page.locator("input[type=password]").fill(password);
  await page.locator("form button").click();
  await page.getByText("文件管理", { exact: true }).click();
  await page
    .locator("input[type=file]")
    .setInputFiles({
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
  await page.locator(".filename").click();
  await page.getByText("编辑 / 公开").click();
  await page.getByText("公开文件").click();
  await page.locator(".dialog .primary").click();
  await page.locator(".dialog").waitFor({ state: "hidden" });
  assert.equal((await api("public")).files.length, 1);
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
  await page.goto(base);
  await page.locator(".filename").waitFor();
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
