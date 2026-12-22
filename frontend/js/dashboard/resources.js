(() => {
  const { formatBytes, formatCPU, width, percent, distinctNames, resourceView, measurement, historyChartViews, clearHistoryCharts, renderHistoryCharts, dismissChartTooltips } = window.Lavender;
  function disclosureDelay(element) {
    if (!element || matchMedia("(prefers-reduced-motion: reduce)").matches) return 0;
    const duration = getComputedStyle(element, "::details-content").transitionDuration;
    return parseFloat(duration) * (duration.endsWith("ms") ? 1 : 1000) + 20;
  }
  window.Lavender.parts.push({
    observeResourceWidth(element) {
      this.resourceWidthObserver?.disconnect();
      this.resourceWidthObserver = new ResizeObserver(([entry]) => {
        if (entry.contentRect.width > 0) {
          this.wideResources = entry.contentRect.width >= 900;
          this.compactResources = entry.contentRect.width < 420;
        }
      });
      this.resourceWidthObserver.observe(element);
    },
    sortedResources() {
      return this.snapshot.resources.slice().sort((a, b) => this.sortBy === "name"
        ? a.name.localeCompare(b.name) : measurement(b, this.sortBy) - measurement(a, this.sortBy) || a.name.localeCompare(b.name));
    },
    sortResources() { this.resourceOrder = this.sortedResources().map(row => row.id); },
    showResources() { if (Date.now() > this.suppressNavClick) this.navigate("resources"); },
    openResource(id) {
      this.navigate("resources");
      const tabs = document.getElementById("resource-tabs");
      tabs?.select?.(document.getElementById("containers-tab"));
      this.resourceQuery = "";
      this.selectResource(id);
      this.$nextTick(() => {
        const row = document.querySelector('[data-resource-id="' + CSS.escape(id) + '"]');
        row?.scrollIntoView({ behavior: matchMedia("(prefers-reduced-motion: reduce)").matches ? "instant" : "smooth", block: "start" });
      });
    },
    toggleResource(id) {
      if (this.selectedID === id) this.closeResource();
      else this.selectResource(id);
    },
    selectResource(id) {
      if (this.selectedID === id) return;
      if (this.historyPanelID && this.historyPanelID !== id) {
        this.closeResource(id);
        return;
      }
      clearTimeout(this.historyCloseTimer);
      this.selectedID = id;
      this.historyPanelID = id;
      this.historyError = "";
      this.loadHistory();
    },
    closeResource(nextID = "", immediate = false) {
      clearTimeout(this.historyCloseTimer);
      this.selectedID = "";
      this.historyRequest++;
      this.historyAbort?.abort();
      const finish = () => {
        clearHistoryCharts();
        this.historyPanelID = "";
        this.history = null;
        this.loadedRange = "";
        this.historyError = "";
        this.historyLoading = false;
        if (nextID && this.page === "resources" && this.resourceRows.some(row => row.id === nextID)) {
          this.selectResource(nextID);
        }
      };
      if (immediate || !this.historyPanelID || matchMedia("(prefers-reduced-motion: reduce)").matches) finish();
      else this.historyCloseTimer = setTimeout(finish, disclosureDelay(document.querySelector(".resource-history-row details")));
    },
    dismissChartTooltips(event) { dismissChartTooltips(event); },
    drawHistory(reset = false) {
      if (this.hasHistory && window.basecoat.chart) renderHistoryCharts(this.history, this.historyRange, this.historyMode, reset, this.historyFit);
    },
    get onResources() { return this.page === "resources"; },
    get resourceCount() { return this.snapshot.resources.length; },
    get resourceRows() {
      const q = this.resourceQuery.toLowerCase().trim();
      const rows = new Map(distinctNames(this.snapshot.resources).map(row => [row.id, row]));
      return this.resourceOrder.map(id => rows.get(id)).filter(r => r && [r.name, r.image, r.project, r.service, r.containerName].join(" ").toLowerCase().includes(q))
        .map(r => resourceView(r, this.snapshot, this.theme));
    },
    sampleStale(row) { return !!row.sample && (!this.dataFresh || Date.parse(row.sample.sampleTime) < this.clockNow - 15000); },
    get noResourceRows() { return this.resourceRows.length === 0; },
    get measuredRows() { return distinctNames(this.snapshot.resources).filter(r => r.sample); },
    get containerMemory() { return this.measuredRows.reduce((sum, r) => sum + (r.sample.memoryUsageBytes || 0), 0); },
    get containerMemoryText() { return this.measuredRows.length ? formatBytes(this.containerMemory) : "—"; },
    get containerMemoryPercent() { return percent(this.containerMemory, this.snapshot.metrics.memoryTotal); },
    get containerMemoryBar() { return width(this.containerMemoryPercent); },
    get containerMemoryCaption() { return this.measuredRows.length + " sampled containers"; },
    get topCPU() { return this.measuredRows.filter(r => Number.isFinite(r.sample.cpuPercent)).sort((a,b) => b.sample.cpuPercent - a.sample.cpuPercent)[0]; },
    get topRAM() { return this.measuredRows.filter(r => Number.isFinite(r.sample.memoryUsageBytes)).sort((a,b) => b.sample.memoryUsageBytes - a.sample.memoryUsageBytes)[0]; },
    get topCPUName() { return this.topCPU?.name || "—"; },
    get topCPUValue() { return formatCPU(this.topCPU?.sample.cpuPercent); },
    get topRAMName() { return this.topRAM?.name || "—"; },
    get topRAMValue() { return formatBytes(this.topRAM?.sample.memoryUsageBytes); },
    get sampleStatus() {
      if (!this.dataFresh) return this.lastSnapshotAt ? "Last recorded values" : "Waiting for metrics";
      return this.measuredRows.some(r => r.sample.source === "live" && Date.parse(r.sample.sampleTime) >= this.clockNow - 15000) ? "Live samples" : this.measuredRows.length ? "Recorded samples" : "Waiting for metrics";
    },
    get sampleClass() { return this.sampleStatus === "Live samples" ? "online" : "offline"; },
    get hasHistory() { return this.loadedRange === this.historyRange && (this.history?.points || []).length > 0; },
    get historyCaption() {
      if (this.historyLoading && !this.hasHistory) return "Loading recorded metrics…";
      if (!this.hasHistory) return this.historyError ? "History unavailable" : "No recorded metrics in this time range.";
      const interval = this.history.bucketSeconds || this.history.sampleIntervalSeconds || 0;
      const resolution = this.loadedRange === "1h" && this.history.hasMinuteAverages
        ? "5s live · 1m averages" : (interval >= 60 ? interval / 60 + "m averages" : interval + "s intervals");
      return (this.history.recordedPoints || this.history.points.length) + " samples · " + resolution;
    },
    get historyCoverage() {
      const points = this.history?.points || [];
      if (!points.length) return "";
      const first = new Date(points[0].timestamp), last = new Date(points.at(-1).timestamp);
      const format = date => date.toLocaleString([], {month:"short", day:"numeric", hour:"2-digit", minute:"2-digit"});
      return "Recorded " + format(first) + " – " + format(last);
    },
    get historyCharts() { return historyChartViews(this.history, this.historyMode); },
    get historyCanFit() {
      const points = this.history?.points || [];
      if (points.length < 2) return false;
      const covered = Date.parse(points.at(-1).timestamp) - Date.parse(points[0].timestamp);
      const requested = Date.parse(this.history.to) - Date.parse(this.history.from);
      return covered < requested * 0.9;
    },
    toggleHistoryFit() { this.historyFit = !this.historyFit; this.drawHistory(); }
  });
})();
