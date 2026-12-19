import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { runInNewContext } from "node:vm";

const script = ["./size.js", "./receive.js"]
  .map(path => readFileSync(new URL(path, import.meta.url), "utf8")).join("\n");
const file = new File(["data"], "a + b.txt");
const uploadToken = "session-upload-token";

// Drive the page through the file input and independently complete the upload
// and response events, which can arrive well apart on a slow connection.
function selectFile(selected = file) {
  const nodes = new Map();
  function querySelector(selector) {
    if (selector === "#expires-at" || selector === "#countdown") return null;
    if (!nodes.has(selector)) {
      nodes.set(selector, Object.assign(new EventTarget(), {
        removeAttribute() {}, toggleAttribute() {},
      }));
    }
    return nodes.get(selector);
  }
  querySelector("#upload-form").dataset = { maxBytes: "1024", uploadToken };
  const requests = [];
  class Request extends EventTarget {
    upload = new EventTarget();
    headers = new Headers();
    open(method, url) {
      assert.equal(method, "POST");
      this.url = url;
    }
    setRequestHeader(name, value) {
      this.headers.append(name, value);
    }
    send(body) {
      assert.equal(this.headers.get("Content-Type"), "application/octet-stream");
      this.body = body;
      requests.push(this);
    }
    finish(status, response) {
      this.status = status;
      this.response = response;
      this.dispatchEvent(new Event(status ? "load" : "error"));
      this.dispatchEvent(new Event("loadend"));
    }
  }
  runInNewContext(script, {
    document: Object.assign(new EventTarget(), { querySelector }),
    window: Object.assign(new EventTarget(), { location: { pathname: "/r/Test" } }),
    XMLHttpRequest: Request, URLSearchParams, performance,
    setInterval() {}, clearInterval() {}, clearTimeout,
  });
  const input = querySelector("#file");
  input.files = [selected];
  input.dispatchEvent(new Event("change"));
  return { requests, input, status: querySelector("#status"), percent: querySelector("#percent") };
}

test("the check and upload send the page token in a header and keep it out of the URL", () => {
  const { requests } = selectFile();
  requests[0].finish(204);
  assert.equal(requests.length, 2);
  for (const request of requests) {
    assert.equal(request.headers.get("HakoLink-Upload-Token"), uploadToken);
    assert.ok(!request.url.includes(uploadToken));
  }
});

test("a rejected check sends no file", () => {
  const { requests, input, status, percent } = selectFile();
  assert.equal(requests[0].url, "/r/Test?check=a+%2B+b.txt&size=4");
  assert.equal(requests[0].body, null);
  requests[0].finish(403);
  assert.equal(requests.length, 1);
  assert.equal(input.disabled, false);
  assert.match(status.textContent, /403.*刷新.*转发配置/);
  assert.equal(percent.textContent, "0%");
});

test("an empty file still needs its own upload and save receipt", () => {
  const empty = new File([], "empty");
  const { requests, percent } = selectFile(empty);
  assert.equal(requests[0].url, "/r/Test?check=empty&size=0");
  requests[0].finish(204);
  assert.equal(requests[1].body, empty);
  assert.notEqual(percent.textContent, "100%");
  requests[1].finish(201, { name: "empty", sizeBytes: 0 });
  assert.equal(percent.textContent, "100%");
});

test("only a valid save receipt completes the progress bar", () => {
  for (const [code, size, saved] of [[403, 4, false], [201, 2, false], [201, 4, true]]) {
    const { requests, input, status, percent } = selectFile();
    requests[0].finish(204);
    const upload = requests[1];
    assert.equal(upload.url, "/r/Test?name=a+%2B+b.txt");
    assert.equal(upload.body, file);
    assert.equal(input.disabled, true);
    upload.upload.dispatchEvent(Object.assign(new Event("progress"), { loaded: file.size }));
    assert.notEqual(percent.textContent, "100%");
    upload.upload.dispatchEvent(new Event("load"));
    assert.match(status.textContent, /等待/);
    assert.notEqual(percent.textContent, "100%");
    upload.finish(code, { name: "renamed.txt", sizeBytes: size });
    assert.equal(percent.textContent === "100%", saved);
    assert.equal(input.disabled, false);
  }
});

test("a disconnect identifies the failed stage without retrying", () => {
  for (const [step, message] of ["文件未发送", "上传途中", "等待保存回执"].entries()) {
    const { requests, status, percent } = selectFile();
    if (step > 0) requests[0].finish(204);
    if (step === 2) requests[1].upload.dispatchEvent(new Event("load"));
    requests.at(-1).finish(0);
    assert.ok(status.textContent.includes(message));
    assert.notEqual(percent.textContent, "100%");
    assert.equal(requests.length, step === 0 ? 1 : 2);
  }
});
