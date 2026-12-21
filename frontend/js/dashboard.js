document.addEventListener("alpine:init", () => {
  const pages = ["overview", "resources", "power", "sensors"];
  const initial = {
    name: "Lavender", lanHost: "lavender.local", tailscaleHost: "",
    apps: [], managers: [], resources: [], hardware: {}, metrics: {}, power: {}, gpus: [], sensors: [], docker: "connecting", cloudflare: "not configured"
  };

  const {
    storage, formatBytes, unit, formatCPU, textPercent, width, percent, humanName,
    distinctNames, detectMode, viewApp, managerView, resourceView, measurement,
    sensorChip, chartStats, loadChartLibraries, clearHistoryCharts, renderHistoryCharts, dismissChartTooltips
  } = window.Lavender;

  Alpine.data("dashboard", () => ({
    snapshot: initial,
    query: "",
    overviewMetric: "",
    overviewMetricDetail: "",
    appScope: storage.get("lavender-app-scope", "apps"),
    dockHidden: false,
    dockScroll: 0,
    dockScrollDelta: 0,
    mode: storage.get("lavender-mode", "auto"),
    theme: storage.get("lavender-theme", "dark"),
    lastManager: storage.get("lavender-manager", ""),
    appDetailID: "",
    appPress: null,
    appPressTimer: null,
    appLongPressed: false,
    swipeStart: null,
    suppressNavClick: 0,
    connected: false,
    page: "overview",
    resourceQuery: "",
    sensorQuery: "",
    sortBy: "cpu",
    resourceOrder: [],
    selectedID: "",
    historyPanelID: "",
    historyCloseTimer: null,
    appDialogCloseTimer: null,
    historyRange: "1h",
    history: null,
    historyError: "",
    historyLoading: false,
    historyRequest: 0,
    historyTimer: null,
    eventSource: null,

    init() {
      this.applyTheme();
      const sidebar = document.getElementById("dashboard-sidebar");
      if (storage.get("lavender-sidebar", "open") === "closed") {
        sidebar.dataset.initialOpen = "false";
        if (sidebar.dataset.sidebarInitialized && matchMedia("(min-width: 801px)").matches) sidebar.close();
      }
      this.navigateFromHash();
      this.$watch("mode", value => storage.set("lavender-mode", value));
      this.$watch("appScope", value => storage.set("lavender-app-scope", value));
      this.$watch("sortBy", () => this.sortResources());
      this.$watch("historyRange", () => { if (this.selectedID) this.loadHistory(); });
      this.$watch("resourceQuery", () => {
        if (this.selectedID && !this.resourceRows.some(row => row.id === this.selectedID)) this.closeResource("", true);
      });
      this.historyTimer = setInterval(() => { if (this.selectedID && this.page === "resources" && !document.hidden) this.loadHistory(); }, 30000);
      fetch("/api/snapshot", { cache: "no-store" }).then(r => r.json()).then(data => { this.acceptSnapshot(data); }).catch(() => {});
      this.eventSource = new EventSource("/api/events");
      this.eventSource.onmessage = event => {
        try {
          this.acceptSnapshot(JSON.parse(event.data));
          if (this.selectedID && !this.resourceRows.some(row => row.id === this.selectedID)) this.closeResource("", true);
          this.connected = true;
        } catch {}
      };
      this.eventSource.onerror = () => { this.connected = false; };
    },
    destroy() {
      this.eventSource?.close();
      clearInterval(this.historyTimer);
      clearTimeout(this.historyCloseTimer);
      clearTimeout(this.appDialogCloseTimer);
      this.endAppPress();
      clearHistoryCharts();
    },
    acceptSnapshot(data) {
      this.snapshot = data;
      const present = new Set(data.resources.map(row => row.id));
      const current = this.resourceOrder.filter(id => present.has(id));
      const known = new Set(current);
      const added = this.sortedResources().filter(row => !known.has(row.id)).map(row => row.id);
      const order = [...current, ...added];
      if (order.length !== this.resourceOrder.length || order.some((id, index) => id !== this.resourceOrder[index])) {
        this.resourceOrder = order;
      }
    },
    sortedResources() {
      return this.snapshot.resources.slice().sort((a, b) => this.sortBy === "name"
        ? a.name.localeCompare(b.name) : measurement(b, this.sortBy) - measurement(a, this.sortBy) || a.name.localeCompare(b.name));
    },
    sortResources() { this.resourceOrder = this.sortedResources().map(row => row.id); },
    trackDockScroll() {
      if (!matchMedia("(max-width: 800px)").matches) return;
      const position = Math.max(0, window.scrollY);
      const delta = position - this.dockScroll;
      this.dockScroll = position;
      if (!position || Math.sign(delta) !== Math.sign(this.dockScrollDelta)) this.dockScrollDelta = 0;
      this.dockScrollDelta += delta;
      if (position < 70 || this.dockScrollDelta < -18) {
        this.dockHidden = false;
        this.dockScrollDelta = 0;
      } else if (this.dockScrollDelta > 28) {
        this.dockHidden = true;
        this.dockScrollDelta = 0;
      }
    },
    initializeSelect(element, value) {
      const apply = () => { if (element.value !== value) element.value = value; };
      if (element.dataset.selectInitialized) apply();
      else {
        element.querySelector('input[type="hidden"]').value = value;
        element.addEventListener("basecoat:initialized", apply, { once: true });
      }
    },
    updateSelect(model, event) {
      if (["mode", "sortBy", "historyRange"].includes(model) && typeof event.detail?.value === "string") {
        this[model] = event.detail.value;
      }
    },
    applyTheme() {
      document.documentElement.dataset.theme = this.theme;
      window.basecoat.theme.set(this.theme);
    },
    toggleTheme() {
      this.theme = this.theme === "dark" ? "light" : "dark";
      this.applyTheme();
      storage.set("lavender-theme", this.theme);
      if (this.selectedID && this.history && window.basecoat.chart) {
        this.$nextTick(() => renderHistoryCharts(this.history, this.historyRange, true));
      }
    },
    fallbackIcon(event) {
      if (!event.target.src.endsWith("/fallback.svg")) event.target.src = "/fallback.svg";
    },
    rememberManager(id) {
      if (!id) return;
      this.lastManager = id;
      storage.set("lavender-manager", id);
    },
    rememberPrimaryManager() { this.rememberManager(this.primaryManager?.id); },
    chooseManager(id) { this.rememberManager(id); },
    toggleSidebar() {
      const sidebar = document.getElementById("dashboard-sidebar");
      if (!sidebar.toggle) return;
      sidebar.toggle();
      storage.set("lavender-sidebar", sidebar.getAttribute("aria-hidden") === "true" ? "closed" : "open");
    },
    toggleOverviewMetric(metric) {
      if (this.overviewMetric === metric) this.overviewMetric = "";
      else {
        this.overviewMetricDetail = metric;
        this.overviewMetric = metric;
      }
    },
    navigate(page) {
      if (!pages.includes(page) || this.page === page) return;
      if (this.page === "resources") this.closeResource("", true);
      this.page = page;
      this.dockHidden = false;
      this.dockScrollDelta = 0;
      if (window.location.hash !== "#" + page) window.location.hash = page;
      document.querySelector(".page-content")?.scrollTo(0, 0);
      window.scrollTo(0, 0);
    },
    navigateFromHash() {
      const page = window.location.hash.slice(1);
      this.navigate(pages.includes(page) ? page : "overview");
    },
    showOverview() { if (Date.now() > this.suppressNavClick) this.navigate("overview"); },
    showResources() { if (Date.now() > this.suppressNavClick) this.navigate("resources"); },
    showPower() { if (Date.now() > this.suppressNavClick) this.navigate("power"); },
    showSensors() { if (Date.now() > this.suppressNavClick) this.navigate("sensors"); },
    beginSwipe(event) {
      this.swipeStart = null;
      if (!matchMedia("(max-width: 800px)").matches || event.touches.length !== 1) return;
      const dock = event.currentTarget.classList.contains("mobile-dock");
      if (!dock && event.target.closest("a, button, input, select, summary, .accordion, .chart, dialog")) return;
      const touch = event.touches[0];
      this.swipeStart = { x: touch.clientX, y: touch.clientY };
    },
    cancelSwipe() { this.swipeStart = null; },
    finishSwipe(event) {
      const start = this.swipeStart;
      this.cancelSwipe();
      if (!start || event.changedTouches.length !== 1) return;
      const touch = event.changedTouches[0];
      const dx = touch.clientX - start.x;
      const dy = touch.clientY - start.y;
      if (Math.abs(dx) < 65 || Math.abs(dx) < Math.abs(dy) * 1.5) return;
      const index = pages.indexOf(this.page) + (dx < 0 ? 1 : -1);
      if (!pages[index]) return;
      this.suppressNavClick = Date.now() + 350;
      this.navigate(pages[index]);
    },
    beginAppPress(id, event) {
      this.endAppPress();
      this.appLongPressed = false;
      if (event.pointerType !== "touch" || !event.isPrimary) return;
      this.appPress = { id, x: event.clientX, y: event.clientY };
      this.appPressTimer = setTimeout(() => {
        this.appLongPressed = true;
      }, 500);
    },
    moveAppPress(event) {
      if (this.appPress && Math.hypot(event.clientX - this.appPress.x, event.clientY - this.appPress.y) > 12) {
        this.cancelAppPress();
      }
    },
    finishAppPress() {
      const id = this.appPress?.id;
      const held = this.appLongPressed;
      this.endAppPress();
      if (id && held) setTimeout(() => this.showAppDetails(id), 80);
    },
    cancelAppPress() {
      if (this.appPress) this.appLongPressed = false;
      this.endAppPress();
    },
    appContext(id) {
      if (this.appPress) this.appLongPressed = true;
      else this.showAppDetails(id);
    },
    endAppPress() {
      clearTimeout(this.appPressTimer);
      this.appPressTimer = null;
      this.appPress = null;
    },
    activateApp(id) {
      if (this.$refs.appDialog.open || this.appLongPressed) {
        this.appLongPressed = false;
        return;
      }
      const item = this.snapshot.apps.find(app => app.id === id);
      if (!item) return;
      const app = viewApp(item, this.snapshot, this.mode, this.theme);
      if (app.hasLink) {
        window.open(app.href, "_blank", "noopener,noreferrer");
      } else {
        this.showAppDetails(id);
      }
    },
    showAppDetails(id) {
      clearTimeout(this.appDialogCloseTimer);
      this.appDetailID = id;
      const dialog = this.$refs.appDialog;
      if (!dialog.open) dialog.showModal();
    },
    closeAppDetails() { this.$refs.appDialog.close(); },
    appDialogClosed() {
      this.appDialogCloseTimer = setTimeout(() => {
        if (!this.$refs.appDialog.open) this.appDetailID = "";
      }, 260);
    },
    acceptDialogInteraction() { this.appLongPressed = false; },
    guardDialogClick(event) {
      if (!this.appLongPressed) return;
      event.preventDefault();
      event.stopImmediatePropagation();
    },
    dismissBackdrop(event) {
      if (event.target === this.$refs.appDialog) this.closeAppDetails();
    },
    openSelectedResource() {
      const id = this.appDetailID;
      this.closeAppDetails();
      if (id) this.openResource(id);
    },
    get selectedApp() {
      const app = distinctNames(this.snapshot.apps).find(item => item.id === this.appDetailID);
      return app ? viewApp(app, this.snapshot, this.mode, this.theme) : { links: [] };
    },
    get pageTitle() { return this.page[0].toUpperCase() + this.page.slice(1); },
    get hasSystemPower() { return Number.isFinite(this.snapshot.power?.systemW); },
    get systemPowerText() { return unit(this.snapshot.power?.systemW, "W"); },
    openResource(id) {
      this.navigate("resources");
      this.resourceQuery = "";
      this.selectResource(id);
      this.$nextTick(() => {
        const row = document.querySelector('[data-resource-id="' + CSS.escape(id) + '"]');
        row?.scrollIntoView({ behavior: "smooth", block: "start" });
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
      const finish = () => {
        clearHistoryCharts();
        this.historyPanelID = "";
        this.history = null;
        this.historyError = "";
        this.historyLoading = false;
        if (nextID && this.page === "resources" && this.resourceRows.some(row => row.id === nextID)) {
          this.selectResource(nextID);
        }
      };
      if (immediate || !this.historyPanelID || matchMedia("(prefers-reduced-motion: reduce)").matches) finish();
      else this.historyCloseTimer = setTimeout(finish, 260);
    },
    dismissChartTooltips(event) { dismissChartTooltips(event); },
    async loadHistory() {
      const id = this.selectedID;
      const sequence = ++this.historyRequest;
      this.historyLoading = true;
      try {
        const response = await fetch("/api/history/" + encodeURIComponent(id) + "?range=" + encodeURIComponent(this.historyRange), { cache: "no-store" });
        if (!response.ok) throw Error("Container history unavailable (" + response.status + ")");
        const data = await response.json();
        if (sequence !== this.historyRequest) return;
        this.history = data;
        this.historyError = data.enabled ? "" : "Persistent history is unavailable.";
        if (data.points?.length) {
          await loadChartLibraries();
          this.$nextTick(() => {
            if (sequence === this.historyRequest) renderHistoryCharts(data, this.historyRange);
          });
        } else {
          clearHistoryCharts();
        }
      } catch (err) {
        if (sequence === this.historyRequest) this.historyError = err.message;
      } finally {
        if (sequence === this.historyRequest) this.historyLoading = false;
      }
    },
    get onOverview() { return this.page === "overview"; },
    get onResources() { return this.page === "resources"; },
    get onPower() { return this.page === "power"; },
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
      return chips.length + " devices · " + readings.length + " readings · " +
        (alerts.length ? critical + " critical · " + warnings + " warnings" : "No alerts");
    },
    get noSensorChips() { return this.sensorChips.length === 0; },
    get hasSensorChips() { return this.sensorChips.length > 0; },
    get sensorEmptyText() { return this.sensorQuery ? "No matching sensors" : "No readable hardware sensors"; },
    get powerSummary() {
      const p = this.snapshot.power || {};
      return [
        { label: "Input power", value: p.inputW, detail: "External DC input" },
        { label: "Battery charging", value: p.chargeW, detail: "Power into batteries" },
        { label: "Battery discharge", value: p.dischargeW, detail: "Power from batteries" },
        { label: "System power estimate", value: p.systemW, detail: "Input minus net battery charging" },
        { label: "CPU package power", value: p.cpuW, detail: "Measured energy counter rate" }
      ].filter(metric => Number.isFinite(metric.value)).map(metric => ({ ...metric, value: unit(metric.value, "W") }));
    },
    get powerRows() {
      const kinds = { input: "Power input", battery: "Battery", cpu: "CPU package", domain: "Energy domain", sensor: "Hardware sensor", ups: "UPS" };
      return (this.snapshot.power?.readings || []).map(r => ({
        ...r,
        kindText: kinds[r.kind] || r.kind,
        voltageText: unit(r.voltageV, "V"),
        currentText: unit(r.currentA, "A", 3),
        powerText: unit(r.powerW, "W"),
        capacityText: textPercent(r.capacity),
        statusText: [r.online === true ? "Online" : r.online === false ? "Offline" : "", r.status].filter(Boolean).join(" · ") || "—"
      }));
    },
    get noPowerRows() { return this.powerRows.length === 0; },
    get nutUnavailable() { return this.snapshot.power?.nutStatus === "unavailable"; },
    get gpuNames() { return (this.snapshot.gpus || []).map(g => g.name).join(", "); },
    get hasGPU() { return !!this.gpuNames; },
    get gpuRows() {
      return (this.snapshot.gpus || []).map(g => ({
        ...g, description: [g.driver, g.pci].filter(Boolean).join(" · "),
        usageText: formatCPU(g.usage),
        frequencyText: unit(g.currentMHz, "MHz", 0),
        maxFrequencyText: unit(g.maximumMHz, "MHz", 0),
        temperatureText: unit(g.temperature, "°C", 1),
        memoryText: formatBytes(g.memoryUsed) + " / " + formatBytes(g.memoryTotal),
        powerText: unit(g.powerW, "W"),
        usageBar: width(g.usage)
      }));
    },
    get deviceName() { return this.snapshot.hardware.model || this.snapshot.name; },
    get architectureText() {
      const h = this.snapshot.hardware;
      return [h.architecture, h.cores ? h.cores + " logical cores" : ""].filter(Boolean).join(" · ") || "—";
    },
    get osText() { return this.snapshot.hardware.os || "—"; },
    get kernelText() { return this.snapshot.hardware.kernel || "—"; },
    get hardwareHeading() { return [this.snapshot.hardware.cpuModel, this.snapshot.hardware.architecture].filter(Boolean).join(" · ") || "Host hardware"; },
    get temperatureText() { return Number.isFinite(this.snapshot.metrics.cpuTemperature) ? this.snapshot.metrics.cpuTemperature.toFixed(1) + " °C" : "Unavailable"; },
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
      freq: Number.isFinite(c.currentMHz) ? Math.round(c.currentMHz) + " MHz" + (c.maximumMHz ? " / " + Math.round(c.maximumMHz) : "") : "Frequency unavailable"
    })); },
    get resourceCount() { return this.snapshot.resources.length; },
    get resourceRows() {
      const q = this.resourceQuery.toLowerCase().trim();
      const rows = new Map(distinctNames(this.snapshot.resources).map(row => [row.id, row]));
      return this.resourceOrder.map(id => rows.get(id)).filter(r => r && [r.name, r.image, r.project, r.service, r.containerName].join(" ").toLowerCase().includes(q))
        .map(r => resourceView(r, this.snapshot, this.theme));
    },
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
    get sampleStatus() { return this.measuredRows.some(r => r.sample.source === "live") ? "Live samples" : this.measuredRows.length ? "Recorded samples" : "Waiting for metrics"; },
    get sampleClass() { return this.measuredRows.some(r => r.sample.source === "live") ? "online" : "offline"; },
    get hasHistory() { return (this.history?.points || []).length > 0; },
    get historyCaption() {
      if (this.historyLoading && !this.hasHistory) return "Loading recorded metrics…";
      if (!this.hasHistory) return "No recorded metrics in this time range.";
      const resolution = this.historyRange === "1h" && this.history.hasMinuteAverages
        ? "5s live · 1m averages" : (this.history.bucketSeconds || this.history.sampleIntervalSeconds || 0) + "s intervals";
      return this.history.points.length + " samples · " + resolution;
    },
    get cpuChart() { return chartStats(this.history, "cpuPercent"); },
    get ramChart() { return chartStats(this.history, "memoryUsedBytes"); },
    get historyCPUValue() { return formatCPU(this.cpuChart.latest); },
    get historyCPUAverage() { return "Avg " + formatCPU(this.cpuChart.average); },
    get historyRAMValue() { return formatBytes(this.ramChart.latest); },
    get historyRAMAverage() { return "Avg " + formatBytes(this.ramChart.average); },
    get allApps() {
      return distinctNames(this.snapshot.apps).map(app => viewApp(app, this.snapshot, this.mode, this.theme));
    },
    get launchableCount() { return this.allApps.filter(app => app.hasEndpoint).length; },
    get visibleApps() {
      const term = this.query.trim().toLowerCase();
      return this.allApps.filter(app => (this.appScope === "all" || app.hasEndpoint) &&
        [app.name, app.project, app.service, app.image, app.containerName].join(" ").toLowerCase().includes(term));
    },
    get appGroups() {
      const groups = new Map();
      for (const app of this.visibleApps) {
        if (!app.project) continue;
        if (!groups.has(app.project)) groups.set(app.project, []);
        groups.get(app.project).push(app);
      }
      const grouped = this.appScope === "all" ? [...groups.entries()].filter(([, apps]) => apps.length > 1) : [];
      const groupedIDs = new Set(grouped.flatMap(([, apps]) => apps.map(app => app.id)));
      const standalone = this.visibleApps.filter(app => !groupedIDs.has(app.id));
      return [
        ...(standalone.length ? [{ id: "standalone", name: "", apps: standalone }] : []),
        ...grouped.map(([project, apps]) => ({ id: "project:" + project, name: humanName(project), apps }))
      ];
    },
    get accessLabel() {
      return ({lan: "LAN", tailscale: "Tailscale", public: "Public"})[this.mode === "auto" ? detectMode(this.snapshot) : this.mode];
    },
    get managers() {
      const rows = (this.snapshot.managers || [])
        .map(app => managerView(app, this.snapshot, this.mode))
        .filter(Boolean);
      return rows.sort((a, b) => (a.id === this.lastManager ? -1 : b.id === this.lastManager ? 1 : a.name.localeCompare(b.name)));
    },
    get primaryManager() { return this.managers[0] || null; },
    get hasOneManager() { return this.managers.length === 1; },
    get hasMultipleManagers() { return this.managers.length > 1; },
    get primaryManagerHref() { return this.primaryManager?.href || ""; },
    get primaryManagerLabel() { return this.primaryManager ? "Manage · " + this.primaryManager.name : ""; },
    get dockerError() { return this.snapshot.docker === "unavailable"; },
    get connectionClass() { return this.connected && this.snapshot.docker === "connected" ? "online" : "offline"; },
    get connectionLabel() { return this.connected && this.snapshot.docker === "connected" ? "Connected" : this.dockerError ? "Docker unavailable" : "Connecting"; },
    get summary() { return this.snapshot.resources.filter(a => a.state === "running").length + " running · " + this.snapshot.resources.length + " containers"; },
    get dockerDot() { return this.snapshot.docker === "connected" ? "online" : "offline"; },
    get cloudflareLabel() { return this.snapshot.cloudflareSource && this.snapshot.cloudflare === "connected" ? "connected · " + this.snapshot.cloudflareSource : this.snapshot.cloudflare; },
    get cloudflareDot() { return this.snapshot.cloudflare === "connected" ? "online" : this.snapshot.cloudflare === "unavailable" ? "offline" : ""; },
    get modeLabel() { return "Access: " + this.accessLabel; },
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
    },
    get empty() { return this.visibleApps.length === 0; },
    get emptyTitle() { return this.query ? "No matching applications" : this.snapshot.docker === "connecting" ? "Discovering applications" : "No applications found"; },
    get emptyDescription() {
      if (this.appScope === "apps" && this.snapshot.apps.length) return "Choose All services to include internal containers.";
      return this.query ? "Try a different search." : "Applications will appear here automatically.";
    }
  }));
});
