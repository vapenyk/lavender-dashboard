(() => {
  const { humanName, formatBytes, formatCPU, formatRate, percent, width } = window.Lavender;

  const failedIcons = new Set();

  function iconFor(item, theme) {
    const icon = (theme === "light" ? item.iconLight : item.iconDark) || "/fallback.svg";
    return failedIcons.has(icon) ? "/fallback.svg" : icon;
  }

  function fallbackIcon(event) {
    const icon = event.target.getAttribute("src");
    if (!icon || icon === "/fallback.svg") return;
    failedIcons.add(icon);
    event.target.src = "/fallback.svg";
  }

  const currentHost = window.location.hostname;

  function distinctNames(items) {
    const counts = new Map();
    const services = new Map();
    for (const item of items) {
      const name = item.name.toLowerCase();
      counts.set(name, (counts.get(name) || 0) + 1);
      const service = item.service || item.containerName || item.image.split("/").at(-1).split(":")[0];
      services.set(item.id, service);
    }
    const results = items.map(item => ({
      ...item,
      name: counts.get(item.name.toLowerCase()) > 1 ? humanName(services.get(item.id)) : item.name
    }));
    const duplicates = new Map();
    for (const item of results) {
      const name = item.name.toLowerCase();
      duplicates.set(name, (duplicates.get(name) || 0) + 1);
    }
    return results.map(item => duplicates.get(item.name.toLowerCase()) > 1 && item.containerName
      ? { ...item, name: humanName(item.containerName) } : item);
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
      if (!host || !port.publicPort || (port.type && port.type !== "tcp")) continue;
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
    const ports = (app.ports || []).filter(p => p.publicPort).map(p => (p.type || "tcp").toUpperCase() + " " + p.publicPort);
    return {
      ...app,
      hasEndpoint: unique.length > 0,
      accessText: !running ? "Stopped" : primary ? "Open" : unique.length ? "No link for this access mode" : "Internal service",
      icon: iconFor(app, theme),
      projectText: app.project || app.image.split(":")[0],
      stateText: app.state ? app.state.charAt(0).toUpperCase() + app.state.slice(1) : "Unknown",
      stateClass: running ? "online" : "offline",
      portText: ports.length ? [...new Set(ports)].join(", ") : app.publicUrls?.length ? "Tunnel" : "Internal service",
      cpuText: formatCPU(app.cpu),
      memoryText: formatBytes(app.memory),
      href: primary?.href || "",
      hasLink: !!primary,
      noLink: !primary,
      noLinkText: !running ? "Service is stopped" : "No " + (chosen === "public" ? "public" : chosen === "tailscale" ? "Tailscale" : "LAN") + " link",
      links: running ? unique : []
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

  function managerView(app, snapshot, mode) {
    if (app.state !== "running") return null;
    const detected = detectMode(snapshot);
    const links = [
      ...localLinks(app, snapshot, detected, "lan"),
      ...localLinks(app, snapshot, detected, "tailscale"),
      ...(app.publicUrls || []).map(href => ({ mode: "public", href, label: "Cloudflare", short: href.replace(/^https?:\/\//, "") }))
    ];
    const unique = links.filter((v, index) => links.findIndex(x => x.href === v.href && x.mode === v.mode) === index);
    const chosen = mode === "auto" ? detected : mode;
    const primary = unique.find(x => x.mode === chosen);
    const link = primary || unique[0];
    if (!link) return null;
    const href = appendManagerPath(link.href, app.managerPath);
    return {
      id: app.id,
      name: app.name,
      mode: link.mode,
      fallback: !primary,
      href,
      short: href.replace(/^https?:\/\//, "")
    };
  }

  function resourceView(row, snapshot, theme) {
    const sample = row.sample || {};
    return {
      ...row,
      imageShort: (row.image || "").replace(/(@[a-z0-9]+:[a-f0-9]{12})[a-f0-9]+$/i, "$1…"),
      icon: iconFor(row, theme),
      stateText: row.state ? row.state[0].toUpperCase() + row.state.slice(1) : "Unknown",
      stateClass: row.state === "running" ? "online" : "",
      cpuProgress: Number.isFinite(sample.cpuPercent) ? Math.min(100, sample.cpuPercent) : null,
      memoryPercent: percent(sample.memoryUsageBytes, sample.memoryLimitBytes || snapshot.metrics.memoryTotal),
      cpuText: formatCPU(sample.cpuPercent),
      memoryText: formatBytes(sample.memoryUsageBytes),
      cpuBar: width(sample.cpuPercent),
      memoryBar: width(percent(sample.memoryUsageBytes, sample.memoryLimitBytes || snapshot.metrics.memoryTotal)),
      rx: formatRate(sample.networkRxBytesPerSecond),
      tx: formatRate(sample.networkTxBytesPerSecond),
      read: formatRate(sample.blockReadBytesPerSecond),
      write: formatRate(sample.blockWriteBytesPerSecond),
      pids: Number.isFinite(sample.pids) ? String(sample.pids) : "—"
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


  Object.assign(window.Lavender, { distinctNames, detectMode, viewApp, managerView, resourceView, measurement, fallbackIcon });
})();
