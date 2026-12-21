document.addEventListener("alpine:init", () => {
  const currentHost = window.location.hostname;
  const initial = {
    name: "Lavender", lanHost: "lavender.local", tailscaleHost: "",
    apps: [], metrics: {}, arcane: "connecting", cloudflare: "not configured"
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

  const percent = (used, total) => total > 0 ? Math.max(0, Math.min(100, used / total * 100)) : 0;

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
      href: primary?.href || "",
      hasLink: !!primary,
      noLink: !primary,
      noLinkText: !running ? "Service is stopped" : "No " + (chosen === "public" ? "public" : chosen === "tailscale" ? "Tailscale" : "LAN") + " link",
      links: running ? unique : [],
      hasAlternates: running && (unique.length > 1 || (!primary && unique.length > 0))
    };
  }

  Alpine.data("dashboard", () => ({
    snapshot: initial,
    query: "",
    mode: storage.get("lavender-mode", "auto"),
    theme: storage.get("lavender-theme", "dark"),
    clock: "",
    connected: false,
    eventSource: null,
    clockTimer: null,

    init() {
      document.documentElement.dataset.theme = this.theme;
      this.tick();
      this.clockTimer = setInterval(() => this.tick(), 30000);
      this.$watch("mode", value => storage.set("lavender-mode", value));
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
    destroy() { this.eventSource?.close(); clearInterval(this.clockTimer); },
    tick() { this.clock = new Intl.DateTimeFormat(undefined, { weekday: "short", month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" }).format(new Date()); },
    toggleTheme() {
      this.theme = this.theme === "dark" ? "light" : "dark";
      document.documentElement.dataset.theme = this.theme;
      storage.set("lavender-theme", this.theme);
    },
    fallbackIcon(event) {
      if (!event.target.src.endsWith("/fallback.svg")) event.target.src = "/fallback.svg";
    },
    get visibleApps() {
      const term = this.query.trim().toLowerCase();
      return this.snapshot.apps.filter(app => [app.name, app.project, app.image].join(" ").toLowerCase().includes(term))
        .map(app => viewApp(app, this.snapshot, this.mode, this.theme));
    },
    get arcaneError() { return this.snapshot.arcane === "unavailable"; },
    get connectionClass() { return this.connected && this.snapshot.arcane === "connected" ? "online" : "offline"; },
    get connectionLabel() { return this.connected && this.snapshot.arcane === "connected" ? "Connected" : "Connecting"; },
    get summary() { return this.snapshot.apps.filter(a => a.state === "running").length + " running · " + this.snapshot.apps.length + " discovered"; },
    get arcaneDot() { return this.snapshot.arcane === "connected" ? "online" : "offline"; },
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
    get emptyTitle() { return this.query ? "No matching applications" : this.snapshot.arcane === "connecting" ? "Discovering applications" : "No applications found"; },
    get emptyDescription() { return this.query ? "Try a different search." : "Applications will appear here automatically."; }
  }));
});
