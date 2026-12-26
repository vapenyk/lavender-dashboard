const missing = "—";
const staleAfter = 15_000;
const svgNamespace = "http://www.w3.org/2000/svg";
const integer = new Intl.NumberFormat(undefined, { maximumFractionDigits: 0 });
const decimal = new Intl.NumberFormat(undefined, { maximumFractionDigits: 1 });
const loadFormat = new Intl.NumberFormat(undefined, { minimumFractionDigits: 2, maximumFractionDigits: 2 });
const collator = new Intl.Collator(undefined, { numeric: true, sensitivity: "base" });
const sampleTimeFormat = new Intl.DateTimeFormat(undefined, {
  month: "short", day: "numeric", hour: "numeric", minute: "2-digit", second: "2-digit",
});

function text(element, value) {
  if (element.textContent !== value) element.textContent = value;
}

function timestamp(value) {
  if (typeof value === "number") return value;
  if (value instanceof Date) return value.getTime();
  return Date.parse(value);
}

function bytes(value, suffix = "") {
  if (!Number.isFinite(value)) return missing;
  const units = ["B", "KiB", "MiB", "GiB", "TiB", "PiB"];
  const unit = Math.max(0, Math.min(units.length - 1, Math.floor(Math.log(Math.abs(value)) / Math.log(1024))));
  return `${decimal.format(value / 1024 ** unit)} ${units[unit]}${suffix}`;
}

const percent = (value) => Number.isFinite(value) ? `${decimal.format(value)}%` : missing;
const rate = (value) => bytes(value, "/s");
const count = (value) => Number.isFinite(value) ? integer.format(value) : missing;
const temperature = (value) => Number.isFinite(value) ? `${decimal.format(value)} °C` : missing;
const frequency = (value) => Number.isFinite(value) ? `${integer.format(value)} MHz` : missing;
const power = (value) => Number.isFinite(value) ? `${decimal.format(value)} W` : missing;
const firstLetter = (value) => value ? value.charAt(0).toUpperCase() + value.slice(1) : missing;

function pair(first, second, format) {
  if (!Number.isFinite(first) && !Number.isFinite(second)) return missing;
  return `${format(first)} / ${format(second)}`;
}

function combined(first, second) {
  if (!Number.isFinite(first) && !Number.isFinite(second)) return undefined;
  return (Number.isFinite(first) ? first : 0) + (Number.isFinite(second) ? second : 0);
}

const sortValue = {
  cpu: (sample) => sample?.cpuPercent,
  ram: (sample) => sample?.memoryUsageBytes,
  network: (sample) => combined(sample?.networkRxBytesPerSecond, sample?.networkTxBytesPerSecond),
  disk: (sample) => combined(sample?.blockReadBytesPerSecond, sample?.blockWriteBytesPerSecond),
};

function nameOf(row) {
  return row.name || row.containerName || row.id;
}

function fieldsByKey(root, attribute) {
  return new Map(Array.from(root.querySelectorAll(`[${attribute}]`), (node) => [node.getAttribute(attribute), node]));
}

function factFields(list, facts) {
  return new Map(facts.map(([key, label]) => {
    const fact = document.createElement("div");
    const term = document.createElement("dt");
    const value = document.createElement("dd");
    term.textContent = label;
    fact.append(term, value);
    list.append(fact);
    return [key, value];
  }));
}

const rowControl = [
  "a[href]", "area[href]", "button", "input", "select", "textarea", "label", "summary", "audio[controls]", "video[controls]",
  "[tabindex]", "[contenteditable]:not([contenteditable='false'])",
  "[role='button']", "[role='link']", "[role='checkbox']", "[role='radio']", "[role='switch']",
].join(", ");

function createRow(id, panelId, toggle) {
  const tr = document.createElement("tr");
  tr.className = "ui-resources-row";
  const identity = document.createElement("th");
  identity.scope = "row";
  const button = document.createElement("button");
  button.type = "button";
  button.className = "ui-resources-container";
  button.setAttribute("aria-expanded", "false");
  tr.addEventListener("click", (event) => {
    if (event.defaultPrevented || event.button !== 0 || event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
    const selection = window.getSelection();
    if (event.detail && selection && !selection.isCollapsed && selection.containsNode(tr, true)) return;
    if (!button.contains(event.target)) {
      if (tr.contains(event.target.closest(rowControl))) return;
      button.focus({ preventScroll: true });
    }
    toggle(id);
  });
  const caret = document.createElementNS(svgNamespace, "svg");
  caret.setAttribute("class", "ui-icon ui-resources-caret");
  caret.setAttribute("viewBox", "0 0 16 16");
  caret.setAttribute("aria-hidden", "true");
  caret.setAttribute("focusable", "false");
  for (const direction of ["right", "down"]) {
    const icon = document.createElementNS(svgNamespace, "use");
    icon.setAttribute("href", `/ui/icons.svg#chevron-${direction}`);
    icon.setAttribute("class", `ui-resources-caret-${direction}`);
    caret.append(icon);
  }
  const icon = document.createElement("img");
  icon.alt = "";
  icon.className = "ui-resources-icon";
  icon.hidden = true;
  icon.addEventListener("load", () => { icon.hidden = false; });
  icon.addEventListener("error", () => { icon.hidden = true; });
  const name = document.createElement("span");
  name.className = "ui-resources-name";
  const meta = document.createElement("small");
  meta.className = "ui-meta";
  name.append(meta);
  const label = document.createTextNode("");
  name.prepend(label);
  button.append(caret, icon, name);
  identity.append(button);
  tr.append(identity);
  const stateCell = tr.insertCell();
  const state = document.createElement("span");
  const freshness = document.createElement("small");
  state.className = "ui-status";
  freshness.className = "ui-meta ui-resources-freshness";
  stateCell.append(state, freshness);
  const cells = [];
  for (const classes of ["ui-resources-cpu", "", "ui-resources-wide ui-resources-network", "ui-resources-wide ui-resources-disk", "ui-resources-wide"]) {
    const cell = tr.insertCell();
    cell.className = "ui-resources-number";
    if (classes) cell.className += ` ${classes}`;
    cells.push(cell);
  }
  const ramUsed = document.createElement("span");
  const ramLimit = document.createElement("span");
  ramLimit.className = "ui-resources-desktop";
  cells[1].append(ramUsed, ramLimit);

  const throughput = [cells[2], cells[3]].map((cell) => {
    const pair = document.createElement("span");
    const total = document.createElement("span");
    pair.className = "ui-resources-desktop";
    total.className = "ui-resources-mobile";
    cell.append(pair, total);
    return { pair, total };
  });

  const details = document.createElement("tr");
  details.className = "ui-resources-details";
  details.id = panelId;
  details.hidden = true;
  const detailCell = details.insertCell();
  detailCell.colSpan = 7;
  const facts = document.createElement("dl");
  facts.className = "ui-facts ui-resources-detail-facts";
  const detailValues = factFields(facts, [
    ["containerName", "Container"], ["project", "Project"], ["service", "Service"], ["image", "Image"],
    ["cpu", "CPU"], ["ram", "RAM used / limit"], ["network", "Network RX / TX"], ["disk", "Disk read / write"],
    ["pids", "PIDs"], ["sampleTime", "Last sample"],
    ["source", "Sample source"],
  ]);
  detailCell.append(facts);
  return { id, tr, details, detailCell, button, cells, ramUsed, ramLimit, throughput, label, meta, icon, state, freshness, detailValues, sample: null };
}

function updateRow(view, row, now, live, dark) {
  view.row = row;
  if (row.sample) view.sample = row.sample;
  const { sample } = view;
  const sampleTime = timestamp(sample?.sampleTime);
  const stale = Boolean(sample) && (!live || !row.sample || (Number.isFinite(sampleTime) && now - sampleTime > staleAfter));
  view.stale = stale;

  const name = nameOf(row);
  if (view.label.data !== name) view.label.data = name;
  const metadata = [row.project, row.service].filter(Boolean).join(" / ") || (row.containerName !== name ? row.containerName : "");
  text(view.meta, metadata || "");
  view.meta.hidden = !metadata;
  const icon = (dark ? row.iconDark || row.iconLight : row.iconLight || row.iconDark) || "";
  if (view.iconUrl !== icon) {
    view.iconUrl = icon;
    view.icon.hidden = true;
    if (icon) view.icon.setAttribute("src", icon);
    else view.icon.removeAttribute("src");
  }
  text(view.state, firstLetter(row.state));
  view.state.dataset.tone = row.state === "running" ? "good" : "";
  view.tr.toggleAttribute("data-stale", stale);
  view.details.toggleAttribute("data-stale", stale);
  text(view.freshness, stale ? "Stale" : "");
  view.freshness.hidden = !stale;
  const cpu = percent(sample?.cpuPercent);
  const ram = pair(sample?.memoryUsageBytes, sample?.memoryLimitBytes || undefined, bytes);
  const network = pair(sample?.networkRxBytesPerSecond, sample?.networkTxBytesPerSecond, rate);
  const disk = pair(sample?.blockReadBytesPerSecond, sample?.blockWriteBytesPerSecond, rate);
  const pids = count(sample?.pids);
  const [cpuCell, , , , pidCell] = view.cells;
  const [networkUsage, diskUsage] = view.throughput;
  text(cpuCell, cpu);
  text(view.ramUsed, bytes(sample?.memoryUsageBytes));
  text(view.ramLimit, sample?.memoryLimitBytes > 0 ? ` / ${bytes(sample.memoryLimitBytes)}` : "");
  text(networkUsage.pair, network);
  text(networkUsage.total, rate(sortValue.network(sample)));
  text(diskUsage.pair, disk);
  text(diskUsage.total, rate(sortValue.disk(sample)));
  text(pidCell, pids);
  const sampleLabel = Number.isFinite(sampleTime) ? sampleTimeFormat.format(sampleTime) : missing;
  const details = { ...row, cpu, ram, network, disk, pids, sampleTime: stale ? `${sampleLabel} (stale)` : sampleLabel, source: sample?.source };
  for (const [key, node] of view.detailValues) text(node, details[key] || missing);
  view.search = [row.id, name, row.project, row.service, row.containerName, row.image, row.state]
    .filter(Boolean).join(" ").toLocaleLowerCase();
}

function updateCollection(records, items, keyOf, create, update) {
  const seen = new Set();
  for (const item of items) {
    const key = keyOf(item);
    seen.add(key);
    if (!records.has(key)) records.set(key, create());
    update(records.get(key), item);
  }
  for (const [key, view] of records) {
    if (seen.has(key)) continue;
    view.node.remove();
    records.delete(key);
  }
}

function mountHardware(root) {
  const fields = fieldsByKey(root, "data-hardware");
  const status = root.querySelector("[data-hardware-status]");
  const content = root.querySelector("[data-hardware-content]");
  const coresSection = root.querySelector("[data-hardware-cores]");
  const coreBody = coresSection.querySelector("tbody");
  const batteriesSection = root.querySelector("[data-hardware-batteries]");
  const batteryList = batteriesSection.querySelector("dl");
  const graphicsSection = root.querySelector("[data-hardware-gpus]");
  const graphicsGrid = graphicsSection.querySelector("[data-hardware-gpu-list]");
  const cores = new Map();
  const batteries = new Map();
  const graphics = new Map();

  return function renderHardware(snapshot, state, stale) {
    status.hidden = state.hasData && !stale;
    status.classList.toggle("ui-notice", state.hasData);
    status.classList.toggle("ui-resources-message", state.hasData);
    status.classList.toggle("ui-empty", !state.hasData);
    text(status, status.hidden ? "" : state.hasData ? "Hardware readings are stale. Showing last received values." : "Waiting for hardware data…");
    content.hidden = !state.hasData;
    if (!state.hasData) return;

    const metrics = snapshot.metrics ?? {};
    const hardware = snapshot.hardware ?? {};
    const alert = metrics.cpuTemperatureAlert;
    const values = {
      ...hardware,
      cores: hardware.cores > 0 ? count(hardware.cores) : missing,
      cpu: percent(metrics.cpu),
      temperature: `${temperature(metrics.cpuTemperature)}${alert ? ` · ${firstLetter(alert)}` : ""}`,
      memory: pair(metrics.memoryAvailable, metrics.memoryTotal, bytes),
      swap: pair(metrics.swapUsed, metrics.swapTotal, bytes),
      disk: bytes(metrics.diskAvailable),
      load: metrics.load?.map((value) => Number.isFinite(value) ? loadFormat.format(value) : missing).join(" / "),
    };
    fields.get("temperature").dataset.alert = alert || "";
    for (const [key, node] of fields) text(node, values[key] || missing);

    updateCollection(cores, metrics.cores ?? [], (core) => core.id, () => {
      const node = coreBody.insertRow();
      const label = document.createElement("th");
      label.scope = "row";
      node.append(label);
      return { node, label, usage: node.insertCell(), current: node.insertCell(), maximum: node.insertCell() };
    }, (view, core) => {
      text(view.label, count(core.id));
      text(view.usage, percent(core.usage));
      text(view.current, frequency(core.currentMHz));
      text(view.maximum, frequency(core.maximumMHz));
    });
    coresSection.hidden = cores.size === 0;
    const showCurrent = metrics.cores?.some((core) => Number.isFinite(core.currentMHz));
    const showMaximum = metrics.cores?.some((core) => Number.isFinite(core.maximumMHz));
    coresSection.querySelector("thead th:nth-child(3)").hidden = !showCurrent;
    coresSection.querySelector("thead th:nth-child(4)").hidden = !showMaximum;
    for (const core of cores.values()) {
      core.current.hidden = !showCurrent;
      core.maximum.hidden = !showMaximum;
    }

    updateCollection(batteries, metrics.batteries ?? [], (battery) => battery.name, () => {
      const node = document.createElement("div");
      const label = document.createElement("dt");
      const value = document.createElement("dd");
      node.append(label, value);
      batteryList.append(node);
      return { node, label, value };
    }, (view, battery) => {
      text(view.label, battery.name || "Battery");
      text(view.value, [percent(battery.capacity), battery.status].filter(Boolean).join(" · "));
    });
    batteriesSection.hidden = batteries.size === 0;

    updateCollection(graphics, snapshot.gpus ?? [], (gpu) => gpu.id, () => {
      const node = document.createElement("section");
      const heading = document.createElement("header");
      heading.className = "ui-section-heading";
      const label = document.createElement("h3");
      heading.append(label);
      const facts = document.createElement("dl");
      facts.className = "ui-facts";
      const values = factFields(facts, [
        ["driver", "Driver"], ["pci", "PCI address"], ["usage", "Usage"], ["temperature", "Temperature"],
        ["memory", "VRAM used / total"], ["frequency", "Current / maximum frequency"], ["power", "Power"],
      ]);
      node.append(heading, facts);
      graphicsGrid.append(node);
      return { node, label, values };
    }, (view, gpu) => {
      text(view.label, gpu.name || gpu.id || "GPU");
      const values = {
        driver: gpu.driver, pci: gpu.pci, usage: percent(gpu.usage), temperature: temperature(gpu.temperature),
        memory: pair(gpu.memoryUsed, gpu.memoryTotal, bytes),
        frequency: pair(gpu.currentMHz, gpu.maximumMHz, frequency),
        power: power(gpu.powerW),
      };
      for (const [key, node] of view.values) text(node, values[key] || missing);
    });
    graphicsSection.hidden = graphics.size === 0;
  };
}

export function mountResources(root) {
  const section = root.matches("#resources") ? root : root.querySelector("#resources");
  const tabs = section.querySelector("ui-tabs");
  const filter = section.querySelector("[data-resource-filter]");
  const sort = section.querySelector("[data-resource-sort]");
  const resort = section.querySelector("[data-resource-resort]");
  const rows = section.querySelector("[data-resource-rows]");
  const table = rows.closest("table");
  const pidsColumn = table.querySelector("[data-resource-pids]");
  const empty = section.querySelector("[data-resources-empty]");
  const resultCount = section.querySelector("[data-resources-count]");
  const connection = section.querySelector("[data-resources-connection]");
  const summary = fieldsByKey(section, "data-summary");
  const columns = fieldsByKey(section, "data-resource-column");
  const renderHardware = mountHardware(section);
  const historyRoot = document.createElement("div");
  const resize = new ResizeObserver(setColumnSpan);
  const darkPreference = matchMedia("(prefers-color-scheme: dark)");
  const views = new Map();
  let nextPanel = 1;
  let selected = null;
  let history;
  let historyOpening;
  let pending = null;
  let hasData = false;
  let sortKey = sort.value;
  let search = "";

  function applyFilter() {
    const tokens = search.split(/\s+/).filter(Boolean);
    let matches = 0;
    for (const view of views.values()) {
      const visible = tokens.every((token) => view.search.includes(token));
      if (!visible && selected === view) closePanel();
      view.tr.hidden = !visible;
      if (visible) matches += 1;
    }
    table.hidden = matches === 0;
    empty.hidden = matches > 0;
    text(empty, empty.hidden ? "" : !hasData ? "Waiting for resource data…" : views.size ? "No containers match your filter." : "No containers found.");
    text(resultCount, search && matches ? `${count(matches)} ${matches === 1 ? "container matches" : "containers match"}.` : "");
    resort.disabled = sort.disabled = views.size === 0;
  }

  function compare(first, second) {
    if (sortKey !== "name") {
      const value = sortValue[sortKey];
      const firstValue = value(first.sample);
      const secondValue = value(second.sample);
      const firstRank = Number.isFinite(firstValue) ? firstValue : -Infinity;
      const secondRank = Number.isFinite(secondValue) ? secondValue : -Infinity;
      if (firstRank !== secondRank) return secondRank - firstRank;
    }
    return collator.compare(nameOf(first.row), nameOf(second.row)) || collator.compare(first.id, second.id);
  }

  function reorder(ordered) {
    let anchor = rows.firstChild;
    for (const view of ordered) {
      for (const node of [view.tr, view.details]) {
        if (node !== anchor) rows.insertBefore(node, anchor);
        anchor = node.nextSibling;
      }
    }
  }

  function applySort() {
    const focus = document.activeElement;
    sortKey = sort.value;
    table.dataset.sort = sortKey;
    for (const [key, column] of columns) {
      if (key === sortKey) column.setAttribute("aria-sort", sortKey === "name" ? "ascending" : "descending");
      else column.removeAttribute("aria-sort");
    }
    reorder(Array.from(views.values()).sort(compare));
    if (rows.contains(focus) && document.activeElement !== focus) focus.focus({ preventScroll: true });
  }

  function setColumnSpan() {
    if (!selected) return;
    selected.detailCell.colSpan = getComputedStyle(pidsColumn).display === "none" ? 4 : 7;
  }

  function closePanel(restoreFocus = false) {
    if (!selected) return;
    const view = selected;
    selected = null;
    historyOpening = null;
    history?.close();
    view.button.setAttribute("aria-expanded", "false");
    view.button.removeAttribute("aria-controls");
    view.details.hidden = true;
    historyRoot.remove();
    resize.disconnect();
    if (restoreFocus) view.button.focus({ preventScroll: true });
  }

  async function showHistory(view, navigate) {
    const opening = {};
    historyOpening = opening;
    if (!history) {
      const loading = document.createElement("p");
      loading.className = "ui-notice";
      loading.setAttribute("role", "status");
      loading.textContent = "Loading history…";
      historyRoot.replaceChildren(loading);
      try {
        const { mountHistory } = await import("./history.js");
        if (historyOpening !== opening) return;
        history = mountHistory(historyRoot, { percent, bytes, rate });
      } catch {
        if (historyOpening !== opening) return;
        loading.textContent = "Could not load the history view.";
        const retry = document.createElement("button");
        retry.type = "button";
        retry.className = "ui-button";
        retry.textContent = "Retry";
        retry.addEventListener("click", () => showHistory(view, navigate));
        historyRoot.append(retry);
        if (navigate) retry.focus();
        return;
      }
    }
    history.open(view.id, nameOf(view.row));
    if (navigate) {
      const heading = historyRoot.querySelector("h3");
      heading.focus({ preventScroll: true });
      heading.scrollIntoView({ block: "start" });
    }
  }

  function showPanel(view, navigate = false) {
    if (selected !== view) {
      closePanel();
      selected = view;
      setColumnSpan();
      resize.observe(section);
      view.button.setAttribute("aria-expanded", "true");
      view.button.setAttribute("aria-controls", view.details.id);
      view.details.hidden = false;
      view.detailCell.append(historyRoot);
      showHistory(view, navigate);
    } else if (navigate) {
      const heading = historyRoot.querySelector("h3");
      heading?.focus({ preventScroll: true });
      heading?.scrollIntoView({ block: "start" });
    }
  }

  function toggle(id) {
    const view = views.get(id);
    pending = null;
    if (view === selected) closePanel(true);
    else if (view) {
      const switching = selected !== null;
      showPanel(view);
      if (switching) view.button.scrollIntoView({ block: "nearest", inline: "nearest", behavior: "instant" });
    }
  }

  function summarize(metrics, hostStale) {
    let total;
    let ramStale = false;
    const top = { cpu: null, ram: null };
    for (const view of views.values()) {
      const ram = view.sample?.memoryUsageBytes;
      if (Number.isFinite(ram)) {
        total = (total ?? 0) + ram;
        ramStale ||= view.stale;
      }
      for (const key of ["cpu", "ram"]) {
        const value = sortValue[key](view.sample);
        if (Number.isFinite(value) && (!top[key] || value > top[key].value)) top[key] = { view, value };
      }
    }
    const show = (node, value, stale) => {
      const showStale = stale && value !== missing && value !== "";
      text(node, `${value}${showStale ? " · Stale" : ""}`);
      node.toggleAttribute("data-stale", showStale);
    };
    show(summary.get("cpu"), percent(metrics.cpu), hostStale);
    show(summary.get("ram"), bytes(total), ramStale);
    for (const [key, format] of [["cpu", percent], ["ram", bytes]]) {
      const entry = top[key];
      show(summary.get(`top-${key}`), entry ? nameOf(entry.view.row) : missing, false);
      show(summary.get(`top-${key}-value`), entry ? format(entry.value) : "", entry?.view.stale);
    }
  }

  sort.addEventListener("change", applySort);
  resort.addEventListener("click", applySort);
  filter.addEventListener("input", () => {
    search = filter.value.trim().toLocaleLowerCase();
    applyFilter();
  });
  tabs.addEventListener("ui-tab-change", (event) => {
    if (event.detail?.value === "containers") return;
    pending = null;
    closePanel();
  });

  return {
    render(snapshot, state) {
      hasData = state.hasData;
      const dark = state.theme === "dark" || (state.theme !== "light" && darkPreference.matches);
      const parsedNow = timestamp(state.now);
      const now = Number.isFinite(parsedNow) ? parsedNow : Date.now();
      const hostTime = timestamp(snapshot?.hostUpdatedAt);
      const hostStale = hasData && (!state.live || (hostTime > 0 && now - hostTime > staleAfter));
      const freshRows = snapshot?.resources ?? [];
      const added = [];
      const present = new Set();
      for (const row of freshRows) {
        present.add(row.id);
        let view = views.get(row.id);
        if (!view) {
          view = createRow(row.id, `resources-container-details-${nextPanel++}`, toggle);
          views.set(row.id, view);
          added.push(view);
        }
        updateRow(view, row, now, state.live, dark);
      }
      for (const [id, view] of views) {
        if (present.has(id)) continue;
        if (selected === view) closePanel();
        view.tr.remove();
        view.details.remove();
        views.delete(id);
      }
      for (const view of added.sort(compare)) rows.append(view.tr, view.details);

      connection.hidden = !hasData || state.live;
      text(connection, connection.hidden ? "" : "Live updates interrupted. Showing last received values.");
      applyFilter();
      summarize(snapshot?.metrics ?? {}, hostStale);
      renderHardware(snapshot ?? {}, state, hostStale);
      if (selected) {
        history?.rename(nameOf(selected.row));
        history?.tick();
      }
      if (pending !== null && views.has(pending)) {
        const view = views.get(pending);
        pending = null;
        showPanel(view, true);
      }
    },
    open(id) {
      tabs.select("containers");
      search = filter.value = "";
      applyFilter();
      const view = views.get(id);
      if (view) {
        pending = null;
        showPanel(view, true);
      } else {
        closePanel();
        pending = id;
      }
    },
    leave() {
      pending = null;
      closePanel();
    },
  };
}
