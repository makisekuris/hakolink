const form = document.querySelector("#upload-form");
const fileInput = document.querySelector("#file");
const dropzone = document.querySelector("#dropzone");
const transfer = document.querySelector("#transfer");
const fileName = document.querySelector("#file-name");
const fileSize = document.querySelector("#file-size");
const cancel = document.querySelector("#cancel");
const progressRow = document.querySelector(".progress-row");
const progress = document.querySelector("#progress");
const percent = document.querySelector("#percent");
const uploadStats = document.querySelector("#upload-stats");
const uploadSpeed = document.querySelector("#upload-speed");
const uploadETA = document.querySelector("#upload-eta");
const statusMessage = document.querySelector("#status");
const deadline = document.querySelector("#expires-at");
const countdown = document.querySelector("#countdown");
const expiresAt = deadline ? new Date(deadline.dateTime) : null;
const clockStart = performance.now();
const wallStart = Date.now();
const responseStart = performance.getEntriesByType("navigation")[0]?.responseStart || clockStart;
const remainingAtLoad = expiresAt
  ? expiresAt.getTime() - Number(form.dataset.serverNowMs) - Math.max(0, clockStart - responseStart)
  : null;
const maxBytes = Number(form.dataset.maxBytes);
const uploadToken = form.dataset.uploadToken;
const sizeFormat = new Intl.NumberFormat("zh-CN", { maximumFractionDigits: 1 });
const uploadErrors = {
  400: "接收端无法读取文件或文件名，请重新选择。",
  403: "上传请求被拒绝（HTTP 403）。请刷新页面后重试。若仍失败，请让接收方检查转发配置。",
  404: "收件链接已失效，请向接收方索要新链接。",
  408: "接收端等待文件数据超时，请检查网络连接后重试。",
  413: "文件超过接收端允许的大小。",
  415: "接收端不支持这次请求的上传格式。",
  429: "当前上传请求较多，请稍后再试。",
  500: "接收端保存失败，请让接收方检查接收目录和可用空间。",
};
let activeRequest = null;
let linkClosed = false;
let countdownTimer;

function closeLink(message) {
  linkClosed = true;
  clearTimeout(countdownTimer);
  fileInput.disabled = true;
  dropzone.removeAttribute("data-dragging");
  const deadlineStatus = countdown ?? document.querySelector("#upload-deadline");
  deadlineStatus.textContent = message;
}

function updateLinkAvailability() {
  if (linkClosed) return false;
  if (remainingAtLoad !== null) {
    // Wall-clock elapsed time includes sleep on systems that pause performance.now().
    const elapsed = Math.max(performance.now() - clockStart, Date.now() - wallStart);
    const remaining = remainingAtLoad - elapsed;
    if (remaining <= 0) {
      closeLink("链接已到期，请向接收方索要新链接。");
      return false;
    }

    const seconds = Math.ceil(remaining / 1000);
    const minutesPart = String(Math.floor(seconds / 60)).padStart(2, "0");
    const secondsPart = String(seconds % 60).padStart(2, "0");
    countdown.textContent = "剩余 " + minutesPart + ":" + secondsPart;
    clearTimeout(countdownTimer);
    countdownTimer = setTimeout(updateLinkAvailability, Math.ceil(remaining - (seconds - 1) * 1000));
  }
  fileInput.disabled = activeRequest !== null;
  return true;
}

function formatSize(bytes) {
  for (const [unit, divisor] of [["GiB", 2 ** 30], ["MiB", 2 ** 20], ["KiB", 2 ** 10]]) {
    if (bytes >= divisor) return sizeFormat.format(bytes / divisor) + " " + unit;
  }
  return sizeFormat.format(bytes) + " B";
}

function showProgress(value) {
  progressRow.hidden = false;
  progress.value = value;
  percent.textContent = value + "%";
}

function formatRemaining(seconds) {
  const minutes = Math.floor(seconds / 60);
  if (minutes >= 60) return Math.floor(minutes / 60) + " 小时 " + minutes % 60 + " 分";
  if (minutes > 0) return minutes + " 分 " + seconds % 60 + " 秒";
  return seconds + " 秒";
}

function trackUpload(request, totalBytes) {
  if (totalBytes === 0) return;
  uploadSpeed.textContent = "测量中…";
  uploadETA.textContent = "估算中…";
  uploadStats.hidden = false;

  let sent = 0;
  const samples = [{ time: performance.now(), bytes: 0 }];
  request.upload.addEventListener("progress", event => {
    // The request body is the selected File, so its exact size is already known.
    sent = event.loaded;
    if (sent < totalBytes) showProgress(Math.floor(100 * sent / totalBytes));
  });

  // Sampling the byte count even without progress events lets a stall age
  // out of the three-second window and removes the obsolete estimate.
  const timer = setInterval(() => {
    const now = performance.now();
    while (samples.length > 1 && samples[1].time <= now - 3000) samples.shift();
    const first = samples[0];
    const rate = (sent - first.bytes) * 1000 / (now - first.time);
    samples.push({ time: now, bytes: sent });
    uploadSpeed.textContent = formatSize(rate) + "/s";
    uploadETA.textContent = rate > 0 ? formatRemaining(Math.ceil((totalBytes - sent) / rate)) : "等待传输";
  }, 500);

  function stop() {
    clearInterval(timer);
    uploadStats.hidden = true;
  }
  request.upload.addEventListener("loadend", stop, { once: true });
  request.addEventListener("loadend", stop, { once: true });
}

function showStatus(message, error = false) {
  statusMessage.toggleAttribute("data-error", error);
  statusMessage.textContent = message;
}

function rejectSelection(message) {
  transfer.hidden = true;
  fileInput.setAttribute("aria-invalid", "true");
  showStatus(message, true);
}

function sendPost(request, params, body = null) {
  activeRequest = request;
  request.addEventListener("abort", () => showStatus("上传已取消。"));
  request.addEventListener("loadend", () => {
    // A successful check starts the file request before the check's loadend.
    if (activeRequest !== request) return;
    activeRequest = null;
    cancel.hidden = true;
    updateLinkAvailability();
  });
  request.open("POST", window.location.pathname + "?" + new URLSearchParams(params));
  request.responseType = "json";
  request.setRequestHeader("Content-Type", "application/octet-stream");
  request.setRequestHeader("HakoLink-Upload-Token", uploadToken);
  request.send(body);
}

function showUploadError(status) {
  if (status === 404) closeLink("链接已失效");
  showStatus(uploadErrors[status] ?? "接收端返回 HTTP " + status + "，请联系接收方。", true);
}

function upload(files, droppedItems = []) {
  if (activeRequest || !updateLinkAvailability()) return;
  if (Array.from(droppedItems).some(item => item.webkitGetAsEntry?.()?.isDirectory)) {
    rejectSelection("请选择一个文件，文件夹需要先压缩。");
    return;
  }
  if (files.length === 0) return;
  if (files.length !== 1) {
    rejectSelection("每次只能上传一个文件。");
    return;
  }
  const file = files[0];
  if (file.size > maxBytes) {
    rejectSelection("文件超过 " + formatSize(maxBytes) + "，请选择较小的文件。");
    return;
  }
  fileInput.removeAttribute("aria-invalid");
  fileInput.disabled = true;
  transfer.hidden = false;
  cancel.hidden = false;
  fileName.textContent = file.name;
  fileSize.textContent = formatSize(file.size);
  showProgress(0);
  showStatus("正在检查接收链接…");

  const check = new XMLHttpRequest();
  check.addEventListener("load", () => {
    if (check.status !== 204) {
      showUploadError(check.status);
      return;
    }
    if (!updateLinkAvailability()) {
      showStatus("链接已到期，文件未发送。", true);
      return;
    }
    sendFile(file);
  });
  check.addEventListener("error", () => showStatus("无法连接接收端，文件未发送。请检查网络和接收链接。", true));
  sendPost(check, { check: file.name, size: file.size });
}

function sendFile(file) {
  const request = new XMLHttpRequest();
  showStatus("正在上传…");

  let waitingForReceipt = false;
  trackUpload(request, file.size);
  request.upload.addEventListener("load", () => {
    waitingForReceipt = true;
    progressRow.hidden = true;
    percent.textContent = "";
    cancel.hidden = true;
    showStatus("文件已发送，等待接收端确认保存…");
  });
  request.addEventListener("load", () => {
    if (request.status !== 201) {
      showUploadError(request.status);
      return;
    }
    const receipt = request.response;
    if (typeof receipt?.name !== "string" || receipt.name.length === 0 || receipt.sizeBytes !== file.size) {
      showStatus("保存回执中的文件信息有误，请向接收方确认。", true);
      return;
    }
    showProgress(100);
    showStatus(receipt.name === file.name ? "接收端已保存文件。" : "接收端已保存为「" + receipt.name + "」。");
  });
  request.addEventListener("error", () => {
    showStatus(waitingForReceipt
      ? "等待保存回执时连接中断。重试前请向接收方确认文件是否已保存。"
      : "上传途中连接中断。请检查网络，并向接收方确认是否收到文件。", true);
  });
  sendPost(request, { name: file.name }, file);
}

fileInput.addEventListener("click", (event) => {
  if (!updateLinkAvailability()) event.preventDefault();
});
fileInput.addEventListener("change", () => {
  upload(fileInput.files);
  fileInput.value = "";
});
form.addEventListener("submit", (event) => {
  event.preventDefault();
  upload(fileInput.files);
  fileInput.value = "";
});
cancel.addEventListener("click", () => {
  activeRequest?.abort();
  fileInput.focus();
});

window.addEventListener("dragover", (event) => {
  if (!event.dataTransfer.types.includes("Files")) return;
  event.preventDefault();
  const canDrop = !fileInput.disabled && dropzone.contains(event.target);
  event.dataTransfer.dropEffect = canDrop ? "copy" : "none";
  dropzone.toggleAttribute("data-dragging", canDrop);
});
window.addEventListener("dragleave", (event) => {
  if (!dropzone.contains(event.relatedTarget)) dropzone.removeAttribute("data-dragging");
});
window.addEventListener("drop", (event) => {
  const data = event.dataTransfer;
  if (!data.types.includes("Files")) return;
  event.preventDefault();
  dropzone.removeAttribute("data-dragging");
  if (dropzone.contains(event.target)) upload(data.files, data.items);
});

if (expiresAt) {
  deadline.textContent = new Intl.DateTimeFormat("zh-CN", {
    month: "long", day: "numeric", hour: "2-digit", minute: "2-digit", second: "2-digit", hourCycle: "h23",
  }).format(expiresAt);
}
document.querySelector("#max-size").textContent = formatSize(maxBytes);
document.addEventListener("visibilitychange", () => {
  if (!document.hidden) updateLinkAvailability();
});
window.addEventListener("pageshow", updateLinkAvailability);
updateLinkAvailability();
