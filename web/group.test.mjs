import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { setImmediate } from "node:timers/promises";
import { runInNewContext } from "node:vm";

const script = ["./size.js", "./group.js"]
  .map(path => readFileSync(new URL(path, import.meta.url), "utf8")).join("\n");

// Drive the real script through its controls. Download links and control
// responses are separate, just as they are in a browser.
function page(schedule = setTimeout) {
  const requests = [];
  const downloads = [];
  function element() {
    const children = new Map();
    const attrs = new Map();
    return Object.assign(new EventTarget(), {
      classList: { add() {} },
      append() {}, remove() {}, focus() {},
      setAttribute: (name, value) => attrs.set(name, value),
      hasAttribute: name => attrs.has(name),
      toggleAttribute: (name, enabled) => enabled ? attrs.set(name, "") : attrs.delete(name),
      querySelector(selector) {
        if (!children.has(selector)) children.set(selector, element());
        return children.get(selector);
      },
      click() {
        if (this.disabled) return;
        if (this.href) downloads.push(new URL(this.href));
        if (this.dataset) this.checked = !this.checked;
        this.dispatchEvent(new Event(this.dataset ? "change" : "click"));
      },
    });
  }
  const files = ["first", "second", "third"].map((key, i) => {
    const row = element();
    row.querySelector("input").dataset = { size: String(1024 * (i + 1)) };
    row.querySelector("a").href = "http://example.test/g/key/files/" + key;
    return row;
  });
  const document = Object.assign(element(), {
    createElement: element, body: element(), querySelectorAll: () => files,
  });
  const select = document.querySelector("#select");
  const all = document.querySelector("#all");
  all.dataset = {};
  const start = document.querySelector("#batch");
  const summary = document.querySelector("#summary");
  const status = document.querySelector("#status");
  async function fetch(url, options) {
    const response = Promise.withResolvers();
    const result = Promise.withResolvers();
    const reply = (code = 200, headers = {}) => response.resolve({
      status: code, text: () => result.promise,
      headers: new Headers({ "HakoLink-Batch": "ticket-" + url.pathname.split("/").pop(), ...headers }),
    });
    requests.push({ url, options, reply, finish: result.resolve });
    options.signal.addEventListener("abort", () => {
      response.reject(options.signal.reason);
      if (downloads.length) result.resolve("failed");
    });
    return response.promise;
  }
  runInNewContext(script, { document, fetch, URL, AbortController, setTimeout: schedule, clearTimeout, console });
  return { select, all, start, summary, status, requests, downloads, boxes: files.map(row => row.querySelector("input")) };
}

test("selection tracks count and size, including zero, all, cancel and one direct file", () => {
  const { select, all, start, summary, boxes, requests, downloads } = page();
  assert.equal(summary.textContent, "3 个文件 · 6 KiB");
  select.click();
  assert.equal(start.disabled, true);
  boxes[0].click();
  boxes[2].click();
  assert.equal(all.indeterminate, true);
  assert.equal(summary.textContent, "已选 2 / 3 · 4 KiB");
  all.click();
  assert.ok(boxes.every(box => box.checked));
  all.click();
  assert.equal(start.disabled, true);
  boxes[1].click();
  select.click();
  select.click();
  assert.ok(boxes.every(box => !box.checked));
  boxes[1].click();
  start.click();
  assert.equal(requests.length, 0);
  assert.deepEqual(downloads.map(url => url.pathname + url.search), ["/g/key/files/second"]);
});

test("only chosen members are requested, in page order, one send at a time", async () => {
  const { select, boxes, start, downloads, requests, status } = page();
  select.click();
  boxes[2].click();
  boxes[0].click();
  start.click();
  assert.equal(requests.length, 1);
  assert.equal(requests[0].url.pathname, "/g/key/batch/first");
  assert.equal(requests[0].options.method, "POST");
  assert.equal(requests[0].options.headers["HakoLink-Batch"], "1");
  requests[0].reply();
  await setImmediate();
  assert.equal(downloads[0].href, "http://example.test/g/key/files/first?batch=ticket-first");
  assert.equal(requests.length, 1);
  requests[0].finish("\nsent");
  await setImmediate();
  assert.equal(requests[1].url.pathname, "/g/key/batch/third");
  requests[1].reply();
  await setImmediate();
  requests[1].finish("sent");
  await setImmediate();
  assert.deepEqual(downloads.map(url => url.pathname), ["/g/key/files/first", "/g/key/files/third"]);
  assert.match(status.textContent, /已发送 2/);
});

test("a busy sender delays only the control request for the current file", async () => {
  let timer;
  const { start, requests, downloads } = page((resolve, delay) => { timer = { resolve, delay }; });
  start.click();
  requests[0].reply(429, { "Retry-After": "2" });
  await setImmediate();
  assert.equal(timer.delay, 2000);
  assert.equal(requests.length, 1);
  assert.equal(downloads.length, 0);
  timer.resolve();
  await setImmediate();
  assert.equal(requests[1].url.href, requests[0].url.href);
  requests[1].reply();
  await setImmediate();
  assert.deepEqual(downloads.map(url => url.pathname), ["/g/key/files/first"]);
  start.click();
  await setImmediate();
  assert.equal(requests.length, 2);
});

test("all skips missing members and failed sends without retrying the file", async () => {
  const { start, downloads, requests, status } = page();
  start.click();
  requests[0].reply(404);
  await setImmediate();
  requests[1].reply();
  await setImmediate();
  requests[1].finish("failed");
  await setImmediate();
  requests[2].reply();
  await setImmediate();
  requests[2].finish("sent");
  await setImmediate();
  assert.equal(downloads.length, 2);
  assert.equal(requests.length, 3);
  assert.match(status.textContent, /2 个未能下载/);
});

test("blocked and closed queues stop, with individual links available again", async () => {
  for (const code of [200, 410]) {
    const { start, requests, downloads, status, select } = page();
    start.click();
    requests[0].reply(code);
    requests[0].finish("blocked");
    await setImmediate();
    assert.equal(requests.length, 1);
    assert.equal(downloads.length, code === 200 ? 1 : 0);
    assert.match(status.textContent, code === 200 ? /允许浏览器/ : /链接已关闭/);
    assert.equal(select.hidden, false);
  }
});

test("stop cancels pending actions before a ticket, while busy, or after a native download", async () => {
  for (const code of [null, 429, 200]) {
    const { start, requests, downloads, status } = page();
    start.click();
    if (code) requests[0].reply(code);
    await setImmediate();
    start.click();
    await setImmediate();
    assert.equal(requests[0].options.signal.aborted, true);
    assert.equal(requests.length, 1);
    assert.equal(downloads.length, code === 200 ? 1 : 0);
    assert.match(status.textContent, /已停止后续/);
  }
});
