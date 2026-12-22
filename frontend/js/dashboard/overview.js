(() => {
  const { formatBytes, width, percent } = window.Lavender;
  function disclosureDelay(element) {
    if (!element || matchMedia("(prefers-reduced-motion: reduce)").matches) return 0;
    const duration = getComputedStyle(element, "::details-content").transitionDuration;
    return parseFloat(duration) * (duration.endsWith("ms") ? 1 : 1000) + 20;
  }
  window.Lavender.parts.push({
    toggleOverviewMetric(metric) {
      const previous = this.overviewMetric || this.pendingMetric;
      clearTimeout(this.overviewMetricTimer);
      this.pendingMetric = "";
      if (previous === metric) {
        this.overviewMetric = "";
        return;
      }
      if (!previous || matchMedia("(prefers-reduced-motion: reduce)").matches) {
        this.overviewMetricDetail = this.overviewMetric = metric;
        return;
      }
      this.overviewMetric = "";
      this.pendingMetric = metric;
      const panel = document.getElementById("overview-metric-details");
      const duration = disclosureDelay(panel);
      this.overviewMetricTimer = setTimeout(() => {
        this.overviewMetricDetail = this.overviewMetric = metric;
        this.pendingMetric = "";
      }, duration);
    },
    get summary() { return this.snapshot.resources.filter(a => a.state === "running").length + "/" + this.snapshot.resources.length + " running"; },
    get cpuText() { return Number.isFinite(this.snapshot.metrics.cpu) ? this.snapshot.metrics.cpu.toFixed(0) + "%" : "—"; },
    get cpuBar() { return "width:" + (this.snapshot.metrics.cpu || 0) + "%"; },
    get memoryText() { return formatBytes(this.snapshot.metrics.memoryUsed); },
    get memoryTotal() { return "of " + formatBytes(this.snapshot.metrics.memoryTotal); },
    get memoryPercent() { return percent(this.snapshot.metrics.memoryUsed, this.snapshot.metrics.memoryTotal); },
    get memoryBar() { return width(this.memoryPercent); },
    get storageText() { return formatBytes(this.snapshot.metrics.diskUsed); },
    get storageTotal() { return "of " + formatBytes(this.snapshot.metrics.diskTotal); },
    get storagePercent() { return percent(this.snapshot.metrics.diskUsed, this.snapshot.metrics.diskTotal); },
    get storageBar() { return width(this.storagePercent); },
    get uptimeText() {
      const seconds = this.snapshot.metrics.uptime;
      if (!Number.isFinite(seconds)) return "—";
      const days = Math.floor(seconds / 86400), hours = Math.floor(seconds % 86400 / 3600), minutes = Math.floor(seconds % 3600 / 60);
      return days ? days + "d " + hours + "h" : hours ? hours + "h " + minutes + "m" : minutes + "m";
    }
  });
})();
