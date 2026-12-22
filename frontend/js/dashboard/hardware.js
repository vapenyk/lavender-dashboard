(() => {
  const { formatBytes, unit, formatCPU, textPercent, width, sensorChip, powerViews, loadChartLibraries, clearHistoryCharts } = window.Lavender;
  window.Lavender.parts.push({
    showSensors() { if (Date.now() > this.suppressNavClick) this.navigate("sensors"); },
    get hasSystemPower() { return Number.isFinite(this.snapshot.power?.systemW); },
    get systemPowerText() { return unit(this.snapshot.power?.systemW, "W"); },
    async loadHistory() {
      const id = this.selectedID;
      const range = this.historyRange;
      if (!id || document.hidden) return;
      const sequence = ++this.historyRequest;
      this.historyAbort?.abort();
      const controller = new AbortController();
      this.historyAbort = controller;
      if (this.loadedRange !== range) {
        clearHistoryCharts();
        this.history = null;
        this.loadedRange = "";
      }
      this.historyLoading = true;
      this.historyError = "";
      try {
        const response = await fetch("/api/history/" + encodeURIComponent(id) + "?range=" + encodeURIComponent(range) + "&maxPoints=1200", { cache: "no-store", signal: controller.signal });
        if (!response.ok) throw Error("Container history unavailable");
        const data = await response.json();
        if (sequence !== this.historyRequest || controller.signal.aborted) return;
        this.history = data;
        this.loadedRange = range;
        this.lastHistoryAt = Date.now();
        this.historyError = data.enabled ? "" : "Persistent history is unavailable.";
        if (data.points?.length) {
          await loadChartLibraries();
          this.$nextTick(() => {
            if (sequence === this.historyRequest && !controller.signal.aborted) this.drawHistory();
          });
        } else clearHistoryCharts();
      } catch (err) {
        if (sequence === this.historyRequest && !controller.signal.aborted) this.historyError = "Unable to load history. Try again.";
      } finally {
        if (sequence === this.historyRequest) this.historyLoading = false;
      }
    },
    get onSensors() { return this.page === "sensors"; },
    get sensorChips() {
      const query = this.sensorQuery.trim().toLowerCase();
      return (this.snapshot.sensors || []).map(chip => sensorChip(chip,query)).filter(Boolean);
    },
    get sensorSummary() {
      const chips = this.snapshot.sensors || [];
      const readings = chips.flatMap(c => c.readings || []);
      const alerts = readings.flatMap(r => r.alerts || []);
      const critical = alerts.filter(a => a.level === "critical").length;
      const warnings = alerts.length - critical;
      const matching = this.sensorChips;
      const counts = this.sensorQuery.trim() ? matching.length + " of " + chips.length + " devices · " + matching.reduce((sum, chip) => sum + chip.readings.length, 0) + " readings" : chips.length + " devices · " + readings.length + " readings";
      return counts + " · " + (alerts.length ? critical + " critical · " + warnings + " warnings" : "No alerts");
    },
    get noSensorChips() { return this.sensorChips.length === 0; },
    get hasSensorChips() { return this.sensorChips.length > 0; },
    get sensorEmptyText() { return this.sensorQuery ? "No matching sensors" : "No readable hardware sensors"; },
    get powerSummary() {
      const p = this.snapshot.power || {};
      return [
        { label: "System (estimate)", value: p.systemW, detail: "Input minus net battery charging" },
        { label: "Input power", value: p.inputW, detail: "External DC input" },
        { label: "Battery charging", value: p.chargeW, detail: "Power into batteries" },
        { label: "Battery discharge", value: p.dischargeW, detail: "Power from batteries" },
        { label: "CPU package power", value: p.cpuW, detail: "Measured energy counter rate" }
      ].filter(metric => Number.isFinite(metric.value)).map(metric => ({ ...metric, value: unit(metric.value, "W") }));
    },
    get powerRows() { return powerViews(this.snapshot.power?.readings || []); },
    get availablePowerRows() { return this.powerRows.filter(row => row.fields.length || row.offline); },
    get unavailablePowerRows() { return this.powerRows.filter(row => !row.fields.length && !row.offline); },
    get noPowerRows() { return this.powerRows.length === 0; },
    get nutUnavailable() { return this.snapshot.power?.nutStatus === "unavailable"; },
    get gpuNames() { return (this.snapshot.gpus || []).map(g => g.name).join(", "); },
    get hasGPU() { return !!this.gpuNames; },
    get gpuRows() {
      return (this.snapshot.gpus || []).map(g => ({
        ...g, description: [g.driver, g.pci].filter(Boolean).join(" · "),
        usageText: formatCPU(g.usage),
        usageBar: width(g.usage),
        fields: [
          { label: "Frequency", value: Number.isFinite(g.currentMHz) ? unit(g.currentMHz, "MHz", 0) : null },
          { label: "Maximum frequency", value: Number.isFinite(g.maximumMHz) ? unit(g.maximumMHz, "MHz", 0) : null },
          { label: "Temperature", value: Number.isFinite(g.temperature) ? unit(g.temperature, "°C", 1) : null },
          { label: "VRAM", value: Number.isFinite(g.memoryUsed) || Number.isFinite(g.memoryTotal) ? formatBytes(g.memoryUsed) + " / " + formatBytes(g.memoryTotal) : null },
          { label: "GPU power", value: Number.isFinite(g.powerW) ? unit(g.powerW, "W") : null }
        ].filter(field => field.value !== null)
      }));
    },
    get deviceName() {
      const name = this.snapshot.hardware.model || this.snapshot.name;
      const suffix = name.match(/(?:^|\s)([^\s_]+)_\1$/i);
      return suffix ? name.slice(0, -suffix[1].length - 1) : name;
    },
    get architectureText() {
      const h = this.snapshot.hardware;
      return [h.architecture, h.cores ? h.cores + " logical cores" : ""].filter(Boolean).join(" · ") || "—";
    },
    get osText() { return this.snapshot.hardware.os || "—"; },
    get kernelText() { return this.snapshot.hardware.kernel || "—"; },
    get hardwareHeading() { return [this.snapshot.hardware.cpuModel, this.snapshot.hardware.architecture].filter(Boolean).join(" · ") || "Host hardware"; },
    get temperatureText() { return Number.isFinite(this.snapshot.metrics.cpuTemperature) ? this.snapshot.metrics.cpuTemperature.toFixed(1) + " °C" : "Unavailable"; },
    get temperatureClass() {
      const level = this.snapshot.metrics.cpuTemperatureAlert;
      return level === "critical" ? "sensor-critical" : level === "warning" ? "sensor-warning" : "";
    },
    get batteryRows() {
      return (this.snapshot.metrics.batteries || []).map(b => ({
        ...b, label: (Number.isFinite(b.capacity) ? b.capacity.toFixed(0) + "% · " : "") + (b.status || "Unknown")
      }));
    },
    get loadText() { return this.snapshot.metrics.load?.length ? this.snapshot.metrics.load.map(v => v.toFixed(2)).join(" / ") : "—"; },
    get memoryAvailableText() { return formatBytes(this.snapshot.metrics.memoryAvailable); },
    get swapText() { return formatBytes(this.snapshot.metrics.swapUsed) + " / " + formatBytes(this.snapshot.metrics.swapTotal); },
    get diskAvailableText() { return formatBytes(this.snapshot.metrics.diskAvailable); },
    get coreRows() { return (this.snapshot.metrics.cores || []).map(c => ({
      ...c, label: "Core " + c.id, usageText: textPercent(c.usage), bar: width(c.usage),
      freq: Number.isFinite(c.currentMHz) ? Math.round(c.currentMHz) + " MHz" + (c.maximumMHz ? " / " + Math.round(c.maximumMHz) : "") : ""
    })); }
  });
})();
