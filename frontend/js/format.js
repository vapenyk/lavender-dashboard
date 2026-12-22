(() => {
  const storage = {
    get(key, fallback) { try { return localStorage.getItem(key) || fallback; } catch { return fallback; } },
    set(key, value) { try { localStorage.setItem(key, value); } catch {} }
  };

  const formatBytes = bytes => {
    if (!Number.isFinite(bytes)) return "—";
    if (bytes >= 1073741824) return (bytes / 1073741824).toFixed(1) + " GiB";
    return Math.round(bytes / 1048576) + " MiB";
  };

  const unit = (value, suffix, precision = 2) => Number.isFinite(value) ? value.toFixed(precision) + " " + suffix : "—";
  const formatCPU = value => Number.isFinite(value) ? value.toFixed(1) + "%" : "—";
  const formatRate = value => {
    if (!Number.isFinite(value)) return "—";
    if (value >= 1048576) return (value / 1048576).toFixed(1) + " MiB/s";
    if (value >= 1024) return (value / 1024).toFixed(1) + " KiB/s";
    return Math.round(value) + " B/s";
  };
  const textPercent = value => Number.isFinite(value) ? value.toFixed(0) + "%" : "—";
  const width = value => "width:" + (Number.isFinite(value) ? Math.min(100, Math.max(0, value)) : 0) + "%";
  const percent = (used, total) => Number.isFinite(used) && total > 0 ? Math.max(0, Math.min(100, used / total * 100)) : 0;

  const humanName = value => String(value || "").replace(/[_-]+/g, " ").replace(/\b\w/g, letter => letter.toUpperCase());


  window.Lavender = { storage, formatBytes, unit, formatCPU, formatRate, textPercent, width, percent, humanName };
})();

// Dashboard sections register here; dashboard.js merges them.
window.Lavender.parts = [];
