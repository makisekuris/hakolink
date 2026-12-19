const group = document.querySelector(".group-card");
const summary = document.querySelector("#summary");
const refresh = document.querySelector(".refresh-link");
const select = document.querySelector("#select");
const selection = document.querySelector("#selection");
const all = document.querySelector("#all");
const batch = document.querySelector("#batch");
const message = document.querySelector("#status");
const rows = Array.from(document.querySelectorAll(".group-file"), element => ({
  element,
  box: element.querySelector("input"),
  link: element.querySelector("a"),
  status: element.querySelector(".file-status"),
}));
let choosing = false;
let active = null;

function selectedRows() {
  return choosing ? rows.filter(row => row.box.checked) : rows;
}

function updateSelection() {
  const items = selectedRows();
  const bytes = items.reduce((total, row) => total + Number(row.box.dataset.size), 0);
  const count = choosing ? "已选 " + items.length + " / " + rows.length : rows.length + " 个文件";
  summary.textContent = count + " · " + formatSize(bytes);
  all.checked = items.length === rows.length;
  all.indeterminate = items.length > 0 && !all.checked;
  batch.disabled = items.length === 0;
}

function updateControls() {
  const picking = choosing && !active;
  refresh.hidden = choosing || !!active;
  select.hidden = !!active;
  select.setAttribute("aria-expanded", String(picking));
  select.querySelector("span").textContent = choosing ? "取消" : "选择";
  selection.hidden = !picking;
  batch.hidden = false;
  batch.querySelector("span").textContent = active ? "停止后续" : choosing ? "下载所选" : "全部下载";
  batch.querySelector("svg").toggleAttribute("hidden", !!active);
  for (const row of rows) {
    row.link.hidden = choosing || !!active;
    row.box.disabled = row.box.hidden = !picking;
  }
  updateSelection();
}

function mark(row, text, error = false) {
  row.status.textContent = text;
  row.status.hidden = !text;
  row.status.toggleAttribute("data-error", error);
}

function toggleSelection() {
  choosing = !choosing;
  message.textContent = "";
  for (const row of rows) {
    row.box.checked = false;
    mark(row, "");
  }
  updateControls();
  if (choosing) all.focus();
  else select.focus();
}

function waitForSlot(seconds, signal) {
  return new Promise((resolve, reject) => {
    const timer = setTimeout(() => {
      signal.removeEventListener("abort", cancel);
      resolve();
    }, seconds * 1000);
    function cancel() {
      clearTimeout(timer);
      reject(signal.reason);
    }
    signal.addEventListener("abort", cancel, { once: true });
  });
}

// The POST carries only the ticket and the sender's final status. The browser
// handles the original file separately, including the filename and save dialog.
async function downloadOriginal(row, signal) {
  const file = new URL(row.link.href);
  const control = new URL("../batch/" + file.pathname.split("/").pop(), file);
  let response;
  for (;;) {
    signal.throwIfAborted();
    response = await fetch(control, {
      method: "POST", headers: { "HakoLink-Batch": "1" }, cache: "no-store", signal,
    });
    signal.throwIfAborted();
    if (response.status !== 429) break;
    mark(row, "等待分享端空闲");
    await waitForSlot(Number(response.headers.get("Retry-After")) || 1, signal);
  }
  if (response.status === 410) return "closed";
  if (response.status === 404) return "failed";
  const ticket = response.headers.get("HakoLink-Batch");
  if (response.status !== 200 || !ticket) throw new Error("Unexpected batch response " + response.status);

  file.searchParams.set("batch", ticket);
  const link = document.createElement("a");
  link.href = file.href;
  link.download = "";
  link.hidden = true;
  document.body.append(link);
  link.click();
  link.remove();
  mark(row, "已发起");
  const result = (await response.text()).trim();
  signal.throwIfAborted();
  if (!["sent", "failed", "blocked"].includes(result)) throw new Error("Invalid batch result");
  return result;
}

async function downloadBatch(items) {
  active = new AbortController();
  const { signal } = active;
  for (const row of rows) mark(row, "");
  for (const row of items) mark(row, "等待中");
  updateControls();
  let sent = 0;
  let failed = 0;
  try {
    for (const row of items) {
      signal.throwIfAborted();
      mark(row, "准备中");
      message.textContent = "正在请求第 " + (sent + failed + 1) + " / " + items.length +
        " 个文件。若浏览器询问，请允许下载多个文件。";
      const result = await downloadOriginal(row, signal);
      if (result === "blocked" || result === "closed") {
        mark(row, "未开始", true);
        message.textContent = result === "blocked"
          ? "未收到下载请求。请允许浏览器下载多个文件，或逐个点击下载。"
          : "分组链接已关闭，已停止后续下载。";
        return;
      }
      if (result === "failed") {
        mark(row, "未能下载", true);
        failed++;
      } else {
        mark(row, "已发送");
        sent++;
      }
    }
    message.textContent = "分享端已发送 " + sent + " 个文件。" +
      (failed ? failed + " 个未能下载，可刷新列表后重试。" : "请在浏览器中查看保存结果。");
  } catch (error) {
    if (signal.aborted) {
      message.textContent = "已停止后续下载，已开始的下载可在浏览器中查看。";
    } else {
      console.error(error);
      message.textContent = "无法获取下载状态，已停止后续下载。请先检查浏览器的下载记录。";
    }
  } finally {
    // Leave individual links available for any files the browser didn't save.
    for (const row of items.slice(sent + failed)) {
      if (!row.status.hasAttribute("data-error")) mark(row, "");
    }
    active = null;
    choosing = false;
    updateControls();
  }
}

select.addEventListener("click", toggleSelection);
all.addEventListener("change", () => {
  for (const row of rows) row.box.checked = all.checked;
  updateSelection();
});
for (const row of rows) {
  row.box.addEventListener("change", updateSelection);
  row.element.addEventListener("click", event => {
    if (!row.box.disabled && event.target !== row.box) row.box.click();
  });
}
batch.addEventListener("click", () => {
  if (active) {
    active.abort();
    return;
  }
  const items = selectedRows();
  if (items.length === 1) {
    toggleSelection();
    items[0].link.click();
  } else if (items.length > 1) {
    downloadBatch(items);
  }
});
document.addEventListener("keydown", event => {
  if (event.key === "Escape" && choosing && !active) toggleSelection();
});
group.classList.add("batch-enabled");
updateControls();
