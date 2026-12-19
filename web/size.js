const sizeFormat = new Intl.NumberFormat("zh-CN", { maximumFractionDigits: 1 });
const sizeUnits = ["B", "KiB", "MiB", "GiB", "TiB", "PiB", "EiB"];

function formatSize(bytes) {
  let unit = 0;
  while (bytes >= 1024 && unit < sizeUnits.length - 1) {
    bytes /= 1024;
    unit++;
  }
  return sizeFormat.format(bytes) + " " + sizeUnits[unit];
}
