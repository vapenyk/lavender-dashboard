const modes = ["lan", "tailscale", "public"];
const modeName = { lan: "LAN", tailscale: "Tailscale", public: "Public" };
const integer = new Intl.NumberFormat("en", { maximumFractionDigits: 0 });
const decimal = new Intl.NumberFormat("en", { maximumFractionDigits: 1 });

function number(value) {
  if (typeof value !== "number" && (typeof value !== "string" || !value.trim())) return null;
  const parsed = Number(value);
  return Number.isFinite(parsed) ? parsed : null;
}

function text(value) {
  return typeof value === "string" ? value.trim() : "";
}

function list(value) {
  return Array.isArray(value) ? value : [];
}

function percent(value) {
  const n = number(value);
  return n === null ? "—" : `${decimal.format(n)}%`;
}

function bytes(value) {
  const n = number(value);
  if (n === null || n < 0) return "—";
  const units = ["B", "KiB", "MiB", "GiB", "TiB", "PiB"];
  const unit = n === 0 ? 0 : Math.max(0, Math.min(units.length - 1, Math.floor(Math.log(n) / Math.log(1024))));
  return `${decimal.format(n / 1024 ** unit)} ${units[unit]}`;
}

function usedOf(used, total) {
  return number(total) === null ? bytes(used) : `${bytes(used)} of ${bytes(total)}`;
}

function available(used, total, reported) {
  const usedBytes = number(used);
  const totalBytes = number(total);
  return number(reported) ?? (usedBytes !== null && totalBytes !== null ?
    Math.max(0, totalBytes - usedBytes) : null);
}

function ratio(used, total) {
  const usedBytes = number(used);
  const totalBytes = number(total);
  return usedBytes === null || totalBytes === null || totalBytes <= 0 ?
    null : usedBytes / totalBytes * 100;
}

function uptime(value) {
  const seconds = number(value);
  if (seconds === null) return text(value) || "—";
  if (seconds < 0) return "—";
  if (seconds < 60) return `${integer.format(Math.floor(seconds))}s`;
  const days = Math.floor(seconds / 86400);
  const hours = Math.floor(seconds / 3600) % 24;
  const minutes = Math.floor(seconds / 60) % 60;
  if (days) return `${days}d ${hours}h`;
  return hours ? `${hours}h ${minutes}m` : `${minutes}m`;
}

function loadAverage(value) {
  const values = list(value).map(number).filter(n => n !== null);
  if (values.length) return values.map(n => n.toFixed(2)).join(" · ");
  const current = number(value);
  return current === null ? text(value) || "—" : current.toFixed(2);
}

function hostname(value) {
  let host = text(value).toLowerCase();
  if (host.startsWith("[") && host.endsWith("]")) host = host.slice(1, -1);
  if (!host || /[\/\\@?#%\s]/.test(host)) return "";
  if (!host.includes(":") && !/^[a-z0-9_.-]+$/i.test(host)) return "";
  try {
    const url = new URL(`http://${host.includes(":") ? `[${host}]` : host}`);
    return url.hostname.replace(/^\[|\]$/g, "").replace(/\.$/, "");
  } catch {
    return "";
  }
}

function ipv4(host) {
  return /^\d+\.\d+\.\d+\.\d+$/.test(host) ? host.split(".").map(Number) : [];
}

function loopback(host) {
  return host === "localhost" || host.endsWith(".localhost") || host === "::1" || ipv4(host)[0] === 127;
}

function hostMode(host, lanHost = "", tailscaleHost = "") {
  if (!host) return "public";
  const [a, b] = ipv4(host);
  if (host === tailscaleHost || host === "ts.net" || host.endsWith(".ts.net") ||
      (a === 100 && b >= 64 && b <= 127)) return "tailscale";
  if (host === lanHost || loopback(host) || host.endsWith(".local") ||
      a === 10 || (a === 192 && b === 168) || (a === 172 && b >= 16 && b <= 31) ||
      /^(fc|fd)[0-9a-f]{2}:/.test(host)) return "lan";
  return "public";
}

function accessNetwork(snapshot, preferredMode, locationHostname = globalThis.location?.hostname) {
  const here = hostname(locationHostname);
  const lanHost = hostname(snapshot?.lanHost);
  const tailscaleHost = hostname(snapshot?.tailscaleHost);
  const inferred = hostMode(here, lanHost, tailscaleHost);
  const accessMode = modes.includes(preferredMode) ? preferredMode : "auto";
  return {
    accessMode,
    mode: accessMode === "auto" ? inferred : accessMode,
    lan: inferred === "lan" ? here : lanHost,
    tailscale: inferred === "tailscale" ? here : tailscaleHost,
  };
}

export function effectiveAccessMode(snapshot, accessMode) {
  return accessNetwork(snapshot, accessMode).mode;
}

function directURL(value) {
  const raw = text(value);
  if (!/^https?:\/\//i.test(raw) || /[\s\\]/.test(raw)) return null;
  try {
    const url = new URL(raw);
    return url.hostname && !url.username && !url.password ? url : null;
  } catch {
    return null;
  }
}

function iconURL(value, base) {
  const raw = text(value);
  if (/^data:image\/(?:png|jpeg|gif|webp|avif);base64,[a-z0-9+/=]+$/i.test(raw)) return raw;
  if (!raw || /^[a-z][a-z0-9+.-]*:/i.test(raw) || raw.startsWith("//")) return directURL(raw)?.href || "";
  try {
    const url = new URL(raw, base);
    return directURL(url.href)?.href || "";
  } catch {
    return "";
  }
}

function portNumber(value) {
  const n = number(value);
  return Number.isInteger(n) && n > 0 && n <= 65535 ? n : null;
}

function tcpPorts(app) {
  return list(app.ports).flatMap(port => {
    if (!port || (port.type && text(port.type).toLowerCase() !== "tcp")) return [];
    const publicPort = portNumber(port.publicPort);
    const privatePort = portNumber(port.privatePort);
    const bind = hostname(port.ip);
    if (!publicPort || (text(port.ip) && !bind) ||
        (bind && !ipv4(bind).length && !bind.includes(":"))) return [];
    return [{ publicPort, privatePort, bind }];
  });
}

function managerURL(url, path) {
  const raw = text(path);
  if (!raw || raw.startsWith("//") || /[\\\u0000-\u001f\u007f]/.test(raw) ||
      /^[a-z][a-z0-9+.-]*:/i.test(raw)) return url;
  const relative = new URL(raw.startsWith("/") ? raw : `/${raw}`, url.origin);
  if (relative.origin !== url.origin) return url;
  const existing = url.pathname.replace(/\/+$/, "");
  const suffix = relative.pathname.replace(/\/+$/, "");
  if (suffix && !existing.endsWith(suffix)) url.pathname = `${existing}${relative.pathname}`;
  if (relative.search) url.search = relative.search;
  if (relative.hash) url.hash = relative.hash;
  return url;
}

function endpoints(app, network, manager = false) {
  const entries = [];
  const ports = tcpPorts(app);
  for (const mode of ["lan", "tailscale"]) {
    for (const port of ports) {
      const host = network[mode];
      if (!host || (port.bind && port.bind !== "0.0.0.0" && port.bind !== "::" && port.bind !== host)) continue;
      const scheme = text(app.scheme).toLowerCase() === "https" || port.privatePort === 443 ? "https" : "http";
      const url = directURL(`${scheme}://${host.includes(":") ? `[${host}]` : host}:${port.publicPort}`);
      if (url) entries.push({ mode, url });
    }
  }
  for (const candidate of list(app.publicUrls)) {
    const url = directURL(candidate);
    if (url) entries.push({ mode: "public", url });
  }
  const distinct = new Map();
  for (const { mode, url } of entries) {
    const href = (manager ? managerURL(url, app.managerPath) : url).href;
    distinct.set(`${mode}:${href}`, { mode, href });
  }
  return [...distinct.values()];
}

function appName(app) {
  return text(app.displayName) || text(app.name) || text(app.service) || text(app.containerName) || String(app.id);
}

function namedApps(items) {
  const apps = identified(items);
  const counts = new Map();
  for (const app of apps) counts.set(appName(app), (counts.get(appName(app)) || 0) + 1);
  return apps.map(app => counts.get(appName(app)) > 1
    ? { ...app, displayName: text(app.service) || text(app.containerName) || appName(app) }
    : app);
}

function isRunning(app) {
  const state = text(app.state).toLowerCase();
  return state ? state === "running" : /^up\b|^running\b/i.test(text(app.status));
}

function appStatus(app) {
  if (text(app.status)) return text(app.status);
  const state = text(app.state);
  return state ? state[0].toUpperCase() + state.slice(1) : "Unknown";
}

function appTone(app) {
  const state = text(app.state).toLowerCase();
  if (/\bunhealthy\b/.test(text(app.status).toLowerCase()) || state === "dead") return "danger";
  if (isRunning(app)) return "good";
  return ["paused", "restarting"].includes(state) ? "warning" : "neutral";
}

function searchText(value) {
  return String(value ?? "").normalize("NFKD").replace(/\p{M}/gu, "")
    .toLowerCase().replace(/[^\p{L}\p{N}]+/gu, " ").trim();
}

function identity(app) {
  return searchText([app.name, app.image, app.project, app.service, app.containerName, app.id].join(" "));
}

function identified(items) {
  return list(items).filter(item => item && item.id != null && !item.hidden);
}

function setText(node, value) {
  if (node.textContent !== value) node.textContent = value;
}

function setAttribute(node, name, value) {
  if (!value) {
    if (node.hasAttribute(name)) node.removeAttribute(name);
  } else if (node.getAttribute(name) !== value) {
    node.setAttribute(name, value);
  }
}

function setProgress(node, value) {
  if (value === null) node.removeAttribute("value");
  else node.value = Math.min(100, Math.max(0, value));
}

function setLink(link, endpoint) {
  setAttribute(link, "href", endpoint?.href);
}

function syncOrder(container, nodes) {
  const keep = new Set(nodes);
  for (const child of [...container.children]) {
    if (!keep.has(child)) child.remove();
  }
  let cursor = container.firstElementChild;
  for (const node of nodes) {
    if (node === cursor) {
      cursor = cursor.nextElementSibling;
    } else {
      const active = container.ownerDocument.activeElement;
      const hadFocus = node.contains(active);
      container.insertBefore(node, cursor);
      if (hadFocus && container.ownerDocument.activeElement !== active) active.focus({ preventScroll: true });
    }
  }
}

export function mountOverview(root, { getPreferences, setPreference, openResource }) {
  const document = root.ownerDocument;
  const window = document.defaultView;
  const find = name => root.querySelector(`[data-overview-${name}]`);
  const search = find("search");
  const scope = find("scope");
  const access = find("access");
  const grid = find("apps");
  const tileTemplate = find("tile");
  const managerChoice = find("manager");
  const sheet = root.querySelector("ui-dialog[data-sheet]");
  const dialog = sheet.querySelector("dialog");
  const sheetHistory = find("sheet-history");
  const tiles = new Map();
  const managerOptions = new Map();
  const detailLinks = new Map();
  const batteryFacts = new Map();
  let current = {};
  let viewState = {};
  let selectedID = null;
  let sheetInvoker = null;
  let pendingPress;
  let consumedPress;
  let lastPointerType;

  function make(tag, className, value) {
    const node = document.createElement(tag);
    if (className) node.className = className;
    if (value !== undefined) node.textContent = value;
    return node;
  }

  function environment() {
    const preferences = getPreferences();
    return { preferences, ...accessNetwork(current, preferences.accessMode, window.location.hostname) };
  }

  function renderSummary() {
    const metrics = current.metrics || {};
    const hardware = current.hardware || {};
    setText(find("hardware"), [hardware.model, hardware.cpuModel, hardware.architecture].map(text).filter(Boolean).join(" · "));
    const cpu = number(metrics.cpu);
    const memory = ratio(metrics.memoryUsed, metrics.memoryTotal);
    const disk = ratio(metrics.diskUsed, metrics.diskTotal);
    for (const [key, value] of [["cpu", cpu], ["memory", memory], ["disk", disk]]) {
      setText(find(key), percent(value));
      setProgress(find(`${key}-bar`), value);
    }
    const temperature = number(metrics.cpuTemperature);
    const temperatureAlert = metrics.cpuTemperatureAlert;
    const temperatureNode = find("temperature");
    setText(temperatureNode, temperature === null ? "—" :
      `${decimal.format(temperature)} °C${temperatureAlert ? " · Temperature alert" : ""}`);
    temperatureNode.classList.toggle("overview-temperature-alert", temperature !== null && Boolean(temperatureAlert));
    setText(find("memory-used"), usedOf(metrics.memoryUsed, metrics.memoryTotal));
    setText(find("disk-used"), usedOf(metrics.diskUsed, metrics.diskTotal));
    setText(find("memory-available"), bytes(available(metrics.memoryUsed, metrics.memoryTotal, metrics.memoryAvailable)));
    setText(find("disk-available"), bytes(available(metrics.diskUsed, metrics.diskTotal, metrics.diskAvailable)));
    setText(find("swap"), usedOf(metrics.swapUsed, metrics.swapTotal));
    setText(find("load"), loadAverage(metrics.load));
    setText(find("uptime"), uptime(metrics.uptime));
    const services = Array.isArray(current.resources) ? identified(current.resources) : identified(current.apps);
    const running = services.filter(isRunning).length;
    setText(find("services"), viewState.hasData ? `${integer.format(running)} of ${integer.format(services.length)} running` : "—");
    for (const [label, field, format] of [["cpu", "cpuPercent", percent], ["ram", "memoryUsageBytes", bytes]]) {
      let top;
      for (const service of services) {
        const value = number(service.sample?.[field]);
        if (value !== null && (!top || value > top.value)) top = { service, value };
      }
      setText(find(`top-${label}`), top ? `${appName(top.service)} · ${format(top.value)}` : "—");
    }
    const power = number(current.power?.systemW);
    find("power-row").hidden = power === null;
    setText(find("power"), power === null ? "—" : `${decimal.format(power)} W`);

    const batteryNodes = [];
    const seen = new Set();
    for (const [index, battery] of list(metrics.batteries).entries()) {
      if (!battery) continue;
      const name = text(battery.name) || "Battery";
      const key = `${name}:${index}`;
      seen.add(key);
      let fact = batteryFacts.get(key);
      if (!fact) {
        const node = make("div");
        const label = make("dt", "", name);
        const value = make("dd");
        node.append(label, value);
        fact = { node, value };
        batteryFacts.set(key, fact);
      }
      const status = text(battery.status);
      setText(fact.value, `${percent(battery.capacity)}${status ? ` · ${status}` : ""}`);
      batteryNodes.push(fact.node);
    }
    for (const key of batteryFacts.keys()) if (!seen.has(key)) batteryFacts.delete(key);
    const batteries = find("batteries");
    syncOrder(batteries, batteryNodes);
    batteries.hidden = !batteryNodes.length;
  }

  function cancelPress() {
    if (!pendingPress) return;
    window.clearTimeout(pendingPress.timer);
    pendingPress = undefined;
  }

  function openSheet(id, invoker) {
    selectedID = id;
    if (!renderSheet(environment())) return;
    if (!dialog.open) {
      sheetInvoker = invoker;
      sheet.show(invoker);
    }
  }

  function createTile(id) {
    const node = tileTemplate.content.firstElementChild.cloneNode(true);
    const primary = node.querySelector(".overview-tile-link");
    const icon = node.querySelector(".overview-tile-icon");
    const initial = icon.querySelector("span");
    const image = icon.querySelector("img");
    image.addEventListener("load", () => { image.hidden = !image.hasAttribute("src"); });
    image.addEventListener("error", () => { image.hidden = true; });
    const name = node.querySelector(".overview-tile-name");
    const status = node.querySelector(".overview-tile-status");
    const action = node.querySelector(".overview-tile-action");
    const tile = { node, primary, initial, image, name, status, action };

    action.addEventListener("click", () => openSheet(id, action));
    node.addEventListener("click", event => {
      if (tile.primary.matches("button") && tile.primary.contains(event.target)) openSheet(id, tile.primary);
    });
    node.addEventListener("contextmenu", event => {
      const pointerType = event.pointerType || lastPointerType;
      if (pointerType === "touch" || pointerType === "pen") {
        if (icon.contains(event.target)) event.preventDefault();
        return;
      }
      event.preventDefault();
      openSheet(id, action.contains(event.target) ? action : tile.primary);
    });
    icon.addEventListener("pointerdown", event => {
      if (!event.isPrimary || !["touch", "pen"].includes(event.pointerType)) return;
      cancelPress();
      const press = { id: event.pointerId, app: id, tile, x: event.clientX, y: event.clientY, held: false };
      press.timer = window.setTimeout(() => { press.held = true; }, 500);
      pendingPress = press;
    });
    return tile;
  }

  function updateTile(tile, app, network) {
    const name = appName(app);
    const running = isRunning(app);
    const links = endpoints(app, network);
    const endpoint = running ? links.find(item => item.mode === network.mode) : null;
    if (Boolean(endpoint) !== tile.primary.matches("a")) {
      const hadFocus = document.activeElement === tile.primary;
      const primary = make(endpoint ? "a" : "button", "overview-tile-link");
      if (endpoint) {
        primary.target = "_blank";
        primary.rel = "noopener noreferrer";
      } else {
        primary.type = "button";
        primary.setAttribute("aria-haspopup", "dialog");
      }
      primary.append(...tile.primary.childNodes);
      tile.primary.replaceWith(primary);
      tile.primary = primary;
      if (hadFocus) primary.focus({ preventScroll: true });
    }
    setText(tile.name, name);
    setAttribute(tile.name, "title", name);
    setText(tile.initial, Array.from(name)[0]?.toUpperCase() || "?");
    const icons = viewState.theme === "dark" ? [app.iconDark, app.iconLight] : [app.iconLight, app.iconDark];
    const url = icons.map(icon => iconURL(icon, window.location.href)).find(Boolean) || "";
    if (tile.image.getAttribute("src") !== (url || null)) {
      tile.image.hidden = true;
      setAttribute(tile.image, "src", url);
    }
    const status = !running ? appStatus(app) :
      endpoint ? (appTone(app) === "danger" ? "Unhealthy" : "Running") :
        links.length ? `No ${modeName[network.mode]} link` : "Internal service";
    setText(tile.status, status);
    tile.status.dataset.tone = running && !endpoint && appTone(app) !== "danger" ? "neutral" : appTone(app);
    setAttribute(tile.status, "title", appStatus(app));
    setAttribute(tile.action, "aria-label", `Actions for ${name}`);
    setAttribute(tile.primary, "aria-label", endpoint ? `Open ${name} via ${modeName[network.mode]}` : `Details for ${name}`);
    if (endpoint) setLink(tile.primary, endpoint);
  }

  function renderManagers(network) {
    const managers = namedApps(current.managers).filter(isRunning).map(app => {
      const links = endpoints(app, network, true);
      return { app, links, primary: links.find(link => link.mode === network.mode) };
    }).filter(manager => manager.links.length);
    const ids = new Set(managers.map(({ app }) => String(app.id)));
    for (const id of managerOptions.keys()) if (!ids.has(id)) managerOptions.delete(id);
    const options = managers.map(({ app }) => {
      const id = String(app.id);
      if (!managerOptions.has(id)) {
        const option = make("option");
        option.value = id;
        managerOptions.set(id, option);
      }
      const option = managerOptions.get(id);
      setText(option, appName(app));
      return option;
    });
    syncOrder(managerChoice, options);
    const chosen = managers.find(({ app }) => String(app.id) === String(network.preferences.manager)) ||
      managers[0];
    find("managers").hidden = !chosen;
    find("manager-choice").hidden = managers.length < 2;
    if (!chosen) return;
    const chosenID = String(chosen.app.id);
    if (managerChoice.value !== chosenID) managerChoice.value = chosenID;
    const link = chosen.primary || chosen.links[0];
    const launch = find("manager-open");
    launch.hidden = false;
    setLink(launch, link);
    setText(find("manager-label"), `Manage · ${appName(chosen.app)}${chosen.primary ? "" : ` (${modeName[link.mode]})`}`);
  }

  function renderApps(network = environment()) {
    const apps = namedApps(current.apps);
    const all = ["all", "all-services"].includes(network.preferences.appScope);
    if (scope.value !== (all ? "all" : "apps")) scope.value = all ? "all" : "apps";
    if (access.value !== network.accessMode) access.value = network.accessMode;
    setText(find("mode"), network.accessMode === "auto" ? `Using ${modeName[network.mode]} access` : "");
    const query = search.value.trim();
    const terms = searchText(query).split(" ").filter(Boolean);
    const ids = new Set(apps.map(app => String(app.id)));
    for (const id of tiles.keys()) if (!ids.has(id)) tiles.delete(id);
    const matching = apps.filter(app => {
      if (!query) return true;
      const searchable = identity(app);
      return terms.length ? terms.every(term => searchable.includes(term)) :
        [app.name, app.image, app.project, app.service, app.containerName, app.id]
          .some(value => String(value ?? "").toLowerCase().includes(query.toLowerCase()));
    });
    const visible = all ? matching : matching.filter(app => endpoints(app, network).length);
    const nodes = [];
    const seen = new Set();
    for (const app of visible) {
      const id = String(app.id);
      if (seen.has(id)) continue;
      seen.add(id);
      if (!tiles.has(id)) tiles.set(id, createTile(id));
      const tile = tiles.get(id);
      updateTile(tile, app, network);
      nodes.push(tile.node);
    }
    syncOrder(grid, nodes);
    const count = find("app-count");
    count.hidden = !viewState.hasData;
    setText(count, String(nodes.length));
    const empty = find("empty");
    empty.hidden = Boolean(nodes.length);
    const dockerUnavailable = current.docker === "unavailable";
    const emptyMessage = query ? `No ${all ? "services" : "apps"} match “${query}”.` :
      dockerUnavailable ? "Docker is unavailable. Check the connection details." :
        all ? "No services found. Containers appear here once Docker discovers them." :
          "No apps with known links. Show all services to see internal containers.";
    setText(find("empty-message"), viewState.hasData ? emptyMessage : "Waiting for service data…");
    find("clear-search").hidden = !query;
    find("show-all").hidden = all || !matching.length;
    const resultCount = nodes.length === 1 ? "1 match." : `${integer.format(nodes.length)} matches.`;
    setText(find("search-results"), query && viewState.hasData ? resultCount : "");
  }

  function renderSheet(network) {
    const app = namedApps(current.apps).find(item => String(item.id) === selectedID);
    if (!app) {
      selectedID = null;
      if (dialog.open) sheet.close();
      return false;
    }
    const name = appName(app);
    setText(find("sheet-name"), name);
    const identityNode = find("sheet-identity");
    const identityLabel = [...new Set([app.project, app.service, app.containerName, app.image].map(text)
      .filter(value => value && value !== name))].join(" · ");
    setText(identityNode, identityLabel);
    identityNode.hidden = !identityLabel;
    const status = find("sheet-status");
    setText(status, appStatus(app));
    status.dataset.tone = appTone(app);
    const resource = identified(current.resources).find(item => String(item.id) === selectedID);
    setText(find("sheet-cpu"), percent(number(app.cpu) ?? resource?.sample?.cpuPercent));
    setText(find("sheet-memory"), bytes(number(app.memory) ?? resource?.sample?.memoryUsageBytes));
    sheetHistory.disabled = !resource;

    const running = isRunning(app);
    const ports = [...new Set(tcpPorts(app).map(port => `TCP ${port.publicPort}`))];
    const connection = ports.join(", ") || (list(app.publicUrls).length ? "Public link" : "Internal service");
    setText(find("sheet-connection"), connection);
    find("sheet-connection-row").hidden = false;
    const links = running ? endpoints(app, network) : [];
    const main = running && links.find(link => link.mode === network.mode);
    const launch = find("sheet-open");
    launch.hidden = !main;
    setLink(launch, main);
    setText(find("sheet-open-label"), main ? `Open via ${modeName[main.mode]}` : "");

    const nodes = [];
    const seen = new Set();
    for (const endpoint of links) {
      const key = `${endpoint.mode}:${endpoint.href}`;
      seen.add(key);
      if (!detailLinks.has(key)) {
        const node = make("li");
        const label = make("span", "ui-badge", modeName[endpoint.mode]);
        const link = make("a");
        link.target = "_blank";
        link.rel = "noopener noreferrer";
        setText(link, endpoint.href);
        node.append(label, link);
        detailLinks.set(key, { node, link });
      }
      const row = detailLinks.get(key);
      setLink(row.link, endpoint);
      nodes.push(row.node);
    }
    for (const key of detailLinks.keys()) if (!seen.has(key)) detailLinks.delete(key);
    syncOrder(find("sheet-links"), nodes);
    const unavailable = find("sheet-unavailable");
    unavailable.hidden = Boolean(main);
    setText(unavailable, running ? (links.length ? `No ${modeName[network.mode]} link. Other access modes are listed above.` :
      "No launch link is available.") : "Launch links are unavailable while this service is stopped.");
    return true;
  }

  search.addEventListener("input", () => renderApps());
  find("clear-search").addEventListener("click", () => {
    search.value = "";
    renderApps();
    search.focus();
  });
  find("show-all").addEventListener("click", () => {
    setPreference("appScope", "all");
    search.focus();
  });
  scope.addEventListener("change", () => setPreference("appScope", scope.value));
  access.addEventListener("change", () => setPreference("accessMode", access.value));
  managerChoice.addEventListener("change", () => setPreference("manager", managerChoice.value));
  sheetHistory.addEventListener("click", () => {
    const resource = identified(current.resources).find(item => String(item.id) === selectedID);
    if (!resource) return;
    const invoker = sheetInvoker;
    sheet.close();
    openResource(resource.id, invoker);
  });
  dialog.addEventListener("close", () => {
    if (!dialog.open) {
      selectedID = null;
      sheetInvoker = null;
    }
  });

  window.addEventListener("pointermove", event => {
    if (pendingPress?.id === event.pointerId &&
        Math.hypot(event.clientX - pendingPress.x, event.clientY - pendingPress.y) > 10) cancelPress();
  }, { passive: true });
  function endPointer(event) {
    if (pendingPress?.id !== event.pointerId) return;
    const press = pendingPress;
    cancelPress();
    if (event.type !== "pointerup" || !press.held || !press.tile.node.isConnected ||
        Math.hypot(event.clientX - press.x, event.clientY - press.y) > 10) return;
    consumedPress = { ...press, until: window.performance.now() + 750 };
    window.setTimeout(() => {
      if (viewState.active !== false && press.tile.node.isConnected) openSheet(press.app, press.tile.primary);
    }, 0);
  }
  window.addEventListener("pointerup", endPointer, { capture: true, passive: true });
  window.addEventListener("pointercancel", endPointer, { capture: true, passive: true });
  window.addEventListener("scroll", cancelPress, { capture: true, passive: true });
  window.addEventListener("blur", cancelPress);
  document.addEventListener("click", event => {
    if (!consumedPress) return;
    if (window.performance.now() > consumedPress.until) {
      consumedPress = undefined;
      return;
    }
    if (event.detail && (event.pointerId === consumedPress.id ||
        ((event.sourceCapabilities?.firesTouchEvents || event.pointerId == null) &&
          Math.hypot(event.clientX - consumedPress.x, event.clientY - consumedPress.y) <= 15))) {
      event.preventDefault();
      event.stopImmediatePropagation();
      consumedPress = undefined;
    }
  }, true);
  document.addEventListener("pointerdown", event => {
    lastPointerType = event.pointerType;
    consumedPress = undefined;
    cancelPress();
  }, true);
  root.addEventListener("keydown", () => { lastPointerType = ""; });

  return {
    leave() {
      cancelPress();
      viewState = { ...viewState, active: false };
      if (dialog.open) sheet.close();
    },
    render(snapshot, state) {
      viewState = state || {};
      current = viewState.hasData ? snapshot || {} : {};
      const network = environment();
      renderSummary();
      renderManagers(network);
      renderApps(network);
      if (selectedID !== null) {
        if (viewState.active === false && dialog.open) sheet.close();
        else renderSheet(network);
      }
    },
  };
}
