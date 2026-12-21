document.addEventListener("alpine:init", () => {
  const currentHost = window.location.hostname;
  const pages = ["overview", "resources", "power", "sensors"];
  const initial = {
    name: "Lavender", lanHost: "lavender.local", tailscaleHost: "",
    apps: [], managers: [], resources: [], hardware: {}, metrics: {}, power: {}, gpus: [], sensors: [], docker: "connecting", cloudflare: "not configured"
  };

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

  const sensorKinds = {
    temperature: "Temperature", fan: "Fan speed", voltage: "Voltage", current: "Current",
    power: "Power", energy: "Energy", humidity: "Humidity", pwm: "Fan duty",
    frequency: "Frequency", intrusion: "Chassis intrusion"
  };

  function sensorValue(reading, value = reading.value) {
    if (reading.kind === "intrusion") return Number.isFinite(value) ? value ? "Opened" : "Closed" : "—";
    const precision = { "°C": 1, RPM: 0, V: 3, A: 3, W: 2, J: 1, "%": 1, MHz: 0 }[reading.unit] ?? 2;
    return unit(value, reading.unit || "", precision).trim();
  }

  function sensorChip(chip, query) {
    const matchesChip = [chip.name, chip.device, chip.source].join(" ").toLowerCase().includes(query);
    const readings = (chip.readings || []).filter(r => matchesChip || [r.name, r.kind, r.attribute, sensorKinds[r.kind]].join(" ").toLowerCase().includes(query));
    if (!readings.length) return null;
    const categories = new Map();
    const alerts = readings.flatMap(r => r.alerts || []);
    for (const r of readings) {
      if (!categories.has(r.kind)) categories.set(r.kind, []);
      categories.get(r.kind).push(r);
    }
    const summary = [...categories.entries()].map(([kind, rows]) => {
      const measured = rows.filter(r => Number.isFinite(r.value));
      const values = measured.map(r => r.value);
      let value = "—";
      if (values.length) {
        const min = Math.min(...values), max = Math.max(...values);
        value = kind === "intrusion" ? sensorValue(rows[0], max) :
          min === max ? sensorValue(rows[0], max) : sensorValue(rows[0], min) + " – " + sensorValue(rows[0], max);
      }
      return { kind, label: sensorKinds[kind] || kind, value };
    });
    const critical = alerts.some(a => a.level === "critical");
    return {
      ...chip, summary,
      deviceText: chip.device ? chip.device.split("/").at(-1) + " · hwmon" : chip.source === "thermal" ? "Linux thermal" : "Linux hwmon",
      countText: readings.length + (readings.length === 1 ? " reading" : " readings"),
      statusText: alerts.length ? alerts.length + (alerts.length === 1 ? " alert" : " alerts") : "No alerts",
      statusClass: critical ? "sensor-critical" : alerts.length ? "sensor-warning" : "sensor-ok",
      readings: readings.map(r => ({
        ...r,
        categoryText: [sensorKinds[r.kind] || r.kind, r.attribute].filter(Boolean).join(" · "),
        valueText: sensorValue(r),
        limitText: (r.limits || []).map(l => l.name + " " + sensorValue(r,l.value)).join(" · "),
        alertText: (r.alerts || []).map(a => a.message).join(" · "),
        alertClass: r.alerts?.some(a => a.level === "critical") ? "sensor-critical" : "sensor-warning"
      }))
    };
  }

  function detectMode(snapshot) {
    const host = currentHost.toLowerCase().replace(/^\[|\]$/g, "");
    const ip = host.split(".").map(Number);
    if (host.endsWith(".ts.net") || host === snapshot.tailscaleHost?.toLowerCase() ||
      (ip.length === 4 && ip[0] === 100 && ip[1] >= 64 && ip[1] <= 127)) return "tailscale";
    if (host === "localhost" || host.endsWith(".local") || host === snapshot.lanHost?.toLowerCase() ||
      (ip.length === 4 && (ip[0] === 10 || ip[0] === 127 || ip[0] === 192 && ip[1] === 168 || ip[0] === 172 && ip[1] >= 16 && ip[1] <= 31)) ||
      host === "::1" || /^f[cd][0-9a-f]{2}:/i.test(host)) return "lan";
    return "public";
  }

  function hostPort(host, port, scheme) {
    if (!host) return "";
    const formatted = host.includes(":") && !host.startsWith("[") ? "[" + host + "]" : host;
    try {
      const url = new URL(scheme + "://" + formatted + ":" + port);
      return url.href;
    } catch { return ""; }
  }

  function localLinks(app, snapshot, detected, target) {
    const host = target === detected ? currentHost : target === "lan" ? snapshot.lanHost : snapshot.tailscaleHost;
    const links = [];
    for (const port of app.ports || []) {
      if (!host || !port.publicPort) continue;
      const bind = port.ip || "";
      if (bind && bind !== "0.0.0.0" && bind !== "::" && bind !== host.replace(/^\[|\]$/g, "")) continue;
      const protocol = app.scheme === "https" || port.privatePort === 443 ? "https" : "http";
      const href = hostPort(host, port.publicPort, protocol);
      if (href) links.push({ mode: target, href, label: (target === "lan" ? "LAN" : "Tailscale") + " · " + port.publicPort, short: href.replace(/^https?:\/\//, "") });
    }
    return links;
  }

  function viewApp(app, snapshot, mode, theme) {
    const detected = detectMode(snapshot);
    const links = [
      ...localLinks(app, snapshot, detected, "lan"),
      ...localLinks(app, snapshot, detected, "tailscale"),
      ...(app.publicUrls || []).map(href => ({ mode: "public", href, label: "Cloudflare", short: href.replace(/^https?:\/\//, "") }))
    ];
    const unique = links.filter((v, index) => links.findIndex(x => x.href === v.href && x.mode === v.mode) === index);
    const chosen = mode === "auto" ? detected : mode;
    const running = app.state === "running";
    const primary = running ? unique.find(x => x.mode === chosen) : null;
    const resources = [];
    if (Number.isFinite(app.cpu)) resources.push(app.cpu.toFixed(1) + "% CPU");
    if (Number.isFinite(app.memory)) resources.push(formatBytes(app.memory));
    const ports = (app.ports || []).map(p => p.publicPort);
    return {
      ...app,
      icon: (theme === "light" ? app.iconLight : app.iconDark) || "/fallback.svg",
      iconAlt: app.name + " icon",
      projectText: app.project || app.image.split(":")[0],
      stateText: app.state ? app.state.charAt(0).toUpperCase() + app.state.slice(1) : "Unknown",
      stateClass: running ? "online" : "offline",
      portText: ports.length ? "TCP " + [...new Set(ports)].join(", ") : app.publicUrls?.length ? "Tunnel" : "Internal service",
      resourceText: resources.join(" · "),
      cpuText: formatCPU(app.cpu),
      memoryText: formatBytes(app.memory),
      href: primary?.href || "",
      hasLink: !!primary,
      noLink: !primary,
      noLinkText: !running ? "Service is stopped" : "No " + (chosen === "public" ? "public" : chosen === "tailscale" ? "Tailscale" : "LAN") + " link",
      links: running ? unique : [],
      hasAlternates: running && (unique.length > 1 || (!primary && unique.length > 0))
    };
  }

  function appendManagerPath(href, path) {
    if (!href || !path) return href;
    try {
      const url = new URL(href);
      const base = url.pathname === "/" ? "" : url.pathname.replace(/\/+$/, "");
      url.pathname = base + (path.startsWith("/") ? path : "/" + path);
      return url.href;
    } catch { return href; }
  }

  function managerView(app, snapshot, mode, lastID) {
    if (app.state !== "running") return null;
    const detected = detectMode(snapshot);
    const links = [
      ...localLinks(app, snapshot, detected, "lan"),
      ...localLinks(app, snapshot, detected, "tailscale"),
      ...(app.publicUrls || []).map(href => ({ mode: "public", href, label: "Cloudflare", short: href.replace(/^https?:\/\//, "") }))
    ];
    const unique = links.filter((v, index) => links.findIndex(x => x.href === v.href && x.mode === v.mode) === index);
    const chosen = mode === "auto" ? detected : mode;
    const primary = unique.find(x => x.mode === chosen) || unique[0];
    if (!primary) return null;
    const href = appendManagerPath(primary.href, app.managerPath);
    return {
      id: app.id,
      name: app.name,
      href,
      short: href.replace(/^https?:\/\//, ""),
      itemClass: app.id === lastID ? "active-manager" : ""
    };
  }

  function resourceView(row, snapshot, selected) {
    const sample = row.sample || {};
    const cores = snapshot.hardware.cores || snapshot.metrics.cores?.length;
    return {
      ...row,
      stateText: row.state ? row.state[0].toUpperCase() + row.state.slice(1) : "Unknown",
      stateClass: row.state === "running" ? "online" : "",
      rowClass: row.id === selected ? "selected" : "",
      cpuText: formatCPU(sample.cpuPercent),
      memoryText: formatBytes(sample.memoryUsageBytes),
      cpuBar: width(cores ? sample.cpuPercent / cores : NaN),
      memoryBar: width(percent(sample.memoryUsageBytes, sample.memoryLimitBytes || snapshot.metrics.memoryTotal)),
      rx: formatRate(sample.networkRxBytesPerSecond),
      tx: formatRate(sample.networkTxBytesPerSecond),
      read: formatRate(sample.blockReadBytesPerSecond),
      write: formatRate(sample.blockWriteBytesPerSecond),
      pids: Number.isFinite(sample.pids) ? String(sample.pids) : "—",
      detailsLabel: "View metrics for " + row.name
    };
  }

  const measurement = (row, key) => {
    const s = row.sample || {};
    if (key === "cpu") return s.cpuPercent ?? -1;
    if (key === "memory") return s.memoryUsageBytes ?? -1;
    if (key === "network") return s.networkRxBytesPerSecond == null && s.networkTxBytesPerSecond == null ? -1 : (s.networkRxBytesPerSecond || 0) + (s.networkTxBytesPerSecond || 0);
    if (key === "disk") return s.blockReadBytesPerSecond == null && s.blockWriteBytesPerSecond == null ? -1 : (s.blockReadBytesPerSecond || 0) + (s.blockWriteBytesPerSecond || 0);
    return -1;
  };

  function chart(history, key) {
    const records = history?.points || [];
    const valid = records.filter(p => Number.isFinite(p[key]) && Number.isFinite(Date.parse(p.timestamp)));
    if (!valid.length) return { points: "", max: 0, average: null, latest: null };
    const values = valid.map(p => p[key]);
    const max = Math.max(key === "cpuPercent" ? 1 : 1048576, Math.ceil(Math.max(...values) * 1.12));
    const start = Date.parse(history.from) || Date.parse(valid[0].timestamp);
    const end = Date.parse(history.to) || Date.parse(valid[valid.length - 1].timestamp);
    const range = Math.max(1, end - start);
    const points = valid.map(p => {
      const x = Math.min(320, Math.max(0, (Date.parse(p.timestamp) - start) / range * 320));
      const y = 111 - p[key] / max * 97;
      return x.toFixed(2) + "," + y.toFixed(2);
    }).join(" ");
    return { points, max, average: values.reduce((a, b) => a + b, 0) / values.length, latest: values[values.length - 1] };
  }

  Alpine.data("dashboard", () => ({
    snapshot: initial,
    query: "",
    mode: storage.get("lavender-mode", "auto"),
    theme: storage.get("lavender-theme", "dark"),
    lastManager: storage.get("lavender-manager", ""),
    clock: "",
    greeting: "",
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
    selectedID: "",
    historyRange: "1h",
    history: null,
    historyError: "",
    historyLoading: false,
    historyRequest: 0,
    historyTimer: null,
    eventSource: null,
    clockTimer: null,

    init() {
      this.applyTheme();
      this.navigateFromHash();
      this.tick();
      this.clockTimer = setInterval(() => this.tick(), 30000);
      this.$watch("mode", value => storage.set("lavender-mode", value));
      this.$watch("historyRange", () => { if (this.selectedID) this.loadHistory(); });
      this.historyTimer = setInterval(() => { if (this.selectedID && this.page === "resources") this.loadHistory(); }, 30000);
      fetch("/api/snapshot", { cache: "no-store" }).then(r => r.json()).then(data => { this.snapshot = data; }).catch(() => {});
      this.eventSource = new EventSource("/api/events");
      this.eventSource.onmessage = event => {
        try {
          this.snapshot = JSON.parse(event.data);
          this.connected = true;
        } catch {}
      };
      this.eventSource.onerror = () => { this.connected = false; };
    },
    destroy() {
      this.eventSource?.close();
      clearInterval(this.clockTimer);
      clearInterval(this.historyTimer);
      this.endAppPress();
    },
    tick() {
      const now = new Date();
      this.clock = new Intl.DateTimeFormat(undefined, {
        weekday: "long", month: "short", day: "numeric", hour: "2-digit", minute: "2-digit"
      }).format(now);
      const hour = now.getHours();
      this.greeting = hour < 12 ? "Good morning" : hour < 18 ? "Good afternoon" : "Good evening";
    },
    applyTheme() {
      document.documentElement.dataset.theme = this.theme;
      document.documentElement.classList.toggle("dark", this.theme === "dark");
    },
    toggleTheme() {
      this.theme = this.theme === "dark" ? "light" : "dark";
      this.applyTheme();
      storage.set("lavender-theme", this.theme);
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
    chooseManager(id, event) {
      this.rememberManager(id);
      event?.target?.closest("details")?.removeAttribute("open");
    },
    navigate(page) {
      if (!pages.includes(page) || this.page === page) return;
      this.page = page;
      if (window.location.hash !== "#" + page) window.location.hash = page;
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
      if (!dock && event.target.closest("a, button, input, select, summary, .table-wrap, .history-chart, dialog")) return;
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
      this.appDetailID = id;
      const dialog = this.$refs.appDialog;
      if (!dialog.open) dialog.showModal();
    },
    closeAppDetails() { this.$refs.appDialog.close(); },
    appDialogClosed() { this.appDetailID = ""; },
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
      const app = this.snapshot.apps.find(item => item.id === this.appDetailID);
      return app ? viewApp(app, this.snapshot, this.mode, this.theme) : { links: [] };
    },
    get pageTitle() { return this.page[0].toUpperCase() + this.page.slice(1); },
    get hasSystemPower() { return Number.isFinite(this.snapshot.power?.systemW); },
    get systemPowerText() { return unit(this.snapshot.power?.systemW, "W"); },
    openResource(id) {
      this.navigate("resources");
      this.selectedID = id;
      this.history = null;
      this.historyError = "";
      this.loadHistory();
      this.$nextTick(() => document.querySelector(".history-panel")?.scrollIntoView({ behavior: "smooth", block: "nearest" }));
    },
    closeResource() { this.selectedID = ""; this.history = null; this.historyError = ""; this.historyRequest++; },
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
      } catch (err) {
        if (sequence === this.historyRequest) this.historyError = err.message;
      } finally {
        if (sequence === this.historyRequest) this.historyLoading = false;
      }
    },
    get onOverview() { return this.page === "overview"; },
    get onResources() { return this.page === "resources"; },
    get onPower() { return this.page === "power"; },
    get powerTabClass() { return this.onPower ? "active" : ""; },
    get onSensors() { return this.page === "sensors"; },
    get sensorsTabClass() { return this.onSensors ? "active" : ""; },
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
    get overviewTabClass() { return this.onOverview ? "active" : ""; },
    get resourcesTabClass() { return this.onResources ? "active" : ""; },
    get deviceName() { return this.snapshot.hardware.model || this.snapshot.name; },
    get architectureText() {
      const h = this.snapshot.hardware;
      return [h.architecture, h.cores ? h.cores + " logical cores" : ""].filter(Boolean).join(" · ") || "—";
    },
    get osText() { return this.snapshot.hardware.os || "—"; },
    get kernelText() { return this.snapshot.hardware.kernel || "—"; },
    get hardwareHeading() { return [this.snapshot.hardware.cpuModel, this.snapshot.hardware.architecture].filter(Boolean).join(" · ") || "Host hardware"; },
    get temperatureText() { return Number.isFinite(this.snapshot.metrics.cpuTemperature) ? this.snapshot.metrics.cpuTemperature.toFixed(1) + " °C" : "Unavailable"; },
    get cpuSubtext() {
      return Number.isFinite(this.snapshot.metrics.cpuTemperature) ? this.temperatureText + " · " + (this.snapshot.hardware.cores || this.snapshot.metrics.cores?.length || 0) + " cores" : "Processor usage";
    },
    get uptimeSubtext() { return this.snapshot.hardware.os || "Since last boot"; },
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
      return this.snapshot.resources.filter(r => [r.name, r.image, r.project].join(" ").toLowerCase().includes(q))
        .sort((a, b) => this.sortBy === "name" ? a.name.localeCompare(b.name) : measurement(b, this.sortBy) - measurement(a, this.sortBy) || a.name.localeCompare(b.name))
        .map(r => resourceView(r, this.snapshot, this.selectedID));
    },
    get noResourceRows() { return this.resourceRows.length === 0; },
    get measuredRows() { return this.snapshot.resources.filter(r => r.sample); },
    get containerMemory() { return this.measuredRows.reduce((sum, r) => sum + (r.sample.memoryUsageBytes || 0), 0); },
    get containerMemoryText() { return this.measuredRows.length ? formatBytes(this.containerMemory) : "—"; },
    get containerMemoryBar() { return width(percent(this.containerMemory, this.snapshot.metrics.memoryTotal)); },
    get containerMemoryCaption() { return this.measuredRows.length + " sampled containers"; },
    get topCPU() { return this.measuredRows.filter(r => Number.isFinite(r.sample.cpuPercent)).sort((a,b) => b.sample.cpuPercent - a.sample.cpuPercent)[0]; },
    get topRAM() { return this.measuredRows.filter(r => Number.isFinite(r.sample.memoryUsageBytes)).sort((a,b) => b.sample.memoryUsageBytes - a.sample.memoryUsageBytes)[0]; },
    get topCPUName() { return this.topCPU?.name || "—"; },
    get topCPUValue() { return formatCPU(this.topCPU?.sample.cpuPercent); },
    get topRAMName() { return this.topRAM?.name || "—"; },
    get topRAMValue() { return formatBytes(this.topRAM?.sample.memoryUsageBytes); },
    get sampleStatus() { return this.measuredRows.some(r => r.sample.source === "live") ? "Live samples" : this.measuredRows.length ? "Recorded samples" : "Waiting for metrics"; },
    get sampleClass() { return this.measuredRows.some(r => r.sample.source === "live") ? "online" : "offline"; },
    get hasSelection() { return !!this.selectedID; },
    get selectedName() { return this.snapshot.resources.find(r => r.id === this.selectedID)?.name || "Container history"; },
    get hasHistory() { return (this.history?.points || []).length > 0; },
    get historyCaption() {
      if (this.historyLoading && !this.hasHistory) return "Loading recorded metrics…";
      if (!this.hasHistory) return "No recorded metrics in this time range.";
      return this.history.points.length + " recorded samples · " + (this.history.bucketSeconds || this.history.sampleIntervalSeconds || 0) + "s intervals";
    },
    get cpuChart() { return chart(this.history, "cpuPercent"); },
    get ramChart() { return chart(this.history, "memoryUsedBytes"); },
    get cpuChartPoints() { return this.cpuChart.points; },
    get ramChartPoints() { return this.ramChart.points; },
    get cpuChartMax() { return formatCPU(this.cpuChart.max); },
    get ramChartMax() { return formatBytes(this.ramChart.max); },
    get historyCPUValue() { return formatCPU(this.cpuChart.latest); },
    get historyCPUAverage() { return "Avg " + formatCPU(this.cpuChart.average); },
    get historyRAMValue() { return formatBytes(this.ramChart.latest); },
    get historyRAMAverage() { return "Avg " + formatBytes(this.ramChart.average); },
    get historyStart() { return this.history?.from ? new Date(this.history.from).toLocaleTimeString([], {hour:"2-digit",minute:"2-digit"}) : ""; },
    get historyEnd() { return this.history?.to ? new Date(this.history.to).toLocaleTimeString([], {hour:"2-digit",minute:"2-digit"}) : ""; },
    get visibleApps() {
      const term = this.query.trim().toLowerCase();
      return this.snapshot.apps.filter(app => [app.name, app.project, app.image].join(" ").toLowerCase().includes(term))
        .map(app => viewApp(app, this.snapshot, this.mode, this.theme));
    },
    get managers() {
      const rows = (this.snapshot.managers || [])
        .map(app => managerView(app, this.snapshot, this.mode, this.lastManager))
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
    get summary() { return this.snapshot.apps.filter(a => a.state === "running").length + " running · " + this.snapshot.apps.length + " discovered"; },
    get dockerDot() { return this.snapshot.docker === "connected" ? "online" : "offline"; },
    get cloudflareLabel() { return this.snapshot.cloudflareSource && this.snapshot.cloudflare === "connected" ? "connected · " + this.snapshot.cloudflareSource : this.snapshot.cloudflare; },
    get cloudflareDot() { return this.snapshot.cloudflare === "connected" ? "online" : this.snapshot.cloudflare === "unavailable" ? "offline" : ""; },
    get modeLabel() { return "Access: " + (this.mode === "auto" ? detectMode(this.snapshot) : this.mode); },
    get cpuText() { return Number.isFinite(this.snapshot.metrics.cpu) ? this.snapshot.metrics.cpu.toFixed(0) + "%" : "—"; },
    get cpuBar() { return "width:" + (this.snapshot.metrics.cpu || 0) + "%"; },
    get memoryText() { return formatBytes(this.snapshot.metrics.memoryUsed); },
    get memoryTotal() { return "of " + formatBytes(this.snapshot.metrics.memoryTotal); },
    get memoryBar() { return "width:" + percent(this.snapshot.metrics.memoryUsed, this.snapshot.metrics.memoryTotal) + "%"; },
    get storageText() { return formatBytes(this.snapshot.metrics.diskUsed); },
    get storageTotal() { return "of " + formatBytes(this.snapshot.metrics.diskTotal); },
    get storageBar() { return "width:" + percent(this.snapshot.metrics.diskUsed, this.snapshot.metrics.diskTotal) + "%"; },
    get uptimeText() {
      const seconds = this.snapshot.metrics.uptime;
      if (!Number.isFinite(seconds)) return "—";
      const days = Math.floor(seconds / 86400), hours = Math.floor(seconds % 86400 / 3600), minutes = Math.floor(seconds % 3600 / 60);
      return days ? days + "d " + hours + "h" : hours ? hours + "h " + minutes + "m" : minutes + "m";
    },
    get empty() { return this.visibleApps.length === 0; },
    get emptyTitle() { return this.query ? "No matching applications" : this.snapshot.docker === "connecting" ? "Discovering applications" : "No applications found"; },
    get emptyDescription() { return this.query ? "Try a different search." : "Applications will appear here automatically."; }
  }));
});
