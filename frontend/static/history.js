const ranges = new Map([
  ["1h", 3_600_000],
  ["6h", 21_600_000],
  ["24h", 86_400_000],
  ["7d", 604_800_000],
]);

const groups = [
  { mode: "usage", name: "CPU", unit: "percent", series: [["cpuPercent", "CPU"]] },
  { mode: "usage", name: "RAM", unit: "bytes", series: [["memoryUsedBytes", "Used"]] },
  { mode: "network", name: "Network", unit: "rate", series: [["networkRxBytesPerSecond", "Receive"], ["networkTxBytesPerSecond", "Transmit"]] },
  { mode: "disk", name: "Disk I/O", unit: "rate", series: [["blockReadBytesPerSecond", "Read"], ["blockWriteBytesPerSecond", "Write"]] },
];

const svgNamespace = "http://www.w3.org/2000/svg";
const height = 132;
const shortTime = new Intl.DateTimeFormat(undefined, { hour: "numeric", minute: "2-digit" });
const dateTime = new Intl.DateTimeFormat(undefined, { month: "short", day: "numeric", hour: "numeric", minute: "2-digit" });
const pointTime = new Intl.DateTimeFormat(undefined, { month: "short", day: "numeric", hour: "numeric", minute: "2-digit", second: "2-digit" });

function svgElement(name, attributes, text) {
  const node = document.createElementNS(svgNamespace, name);
  for (const [key, value] of Object.entries(attributes)) node.setAttribute(key, value);
  if (text !== undefined) node.textContent = text;
  return node;
}

function createChart(chart, group, format) {
  let width = 600;
  const plot = { left: 82, right: width - 12, top: 12, bottom: 105 };
  const heading = document.createElement("header");
  heading.className = "ui-section-heading";
  const title = document.createElement("h4");
  title.textContent = group.name;
  heading.append(title);

  const metrics = document.createElement("table");
  metrics.className = "ui-history-metrics";
  metrics.setAttribute("aria-label", `${group.name} history summary`);
  metrics.innerHTML = '<thead><tr><th scope="col">Series</th><th scope="col">Latest</th><th scope="col">Range mean</th></tr></thead><tbody></tbody>';
  const fields = group.series.map(([, label], index) => {
    const row = metrics.tBodies[0].insertRow();
    const seriesHeading = document.createElement("th");
    seriesHeading.scope = "row";
    seriesHeading.className = `ui-history-series-${index}`;
    seriesHeading.textContent = label;
    row.append(seriesHeading);
    return [row.insertCell(), row.insertCell()];
  });

  const svg = svgElement("svg", {
    viewBox: `0 0 ${width} ${height}`,
    class: "ui-history-graph",
    "aria-hidden": "true",
    focusable: "false",
  });
  const frame = document.createElement("div");
  frame.className = "ui-history-plot";
  frame.tabIndex = 0;
  frame.setAttribute("role", "group");
  frame.setAttribute("aria-label", `${group.name} history chart. Use Left and Right arrow keys to inspect points, Home or End to jump.`);
  const readout = document.createElement("div");
  readout.className = "ui-history-readout ui-meta";
  const announcement = document.createElement("div");
  announcement.className = "ui-sr-only";
  announcement.setAttribute("aria-live", "polite");
  frame.append(svg, readout, announcement);
  chart.append(heading, metrics, frame);

  let cursor;
  let inspectedAt;
  let visible = [];
  let positionX;
  let lastDraw;

  function inspect(index, announce) {
    const point = visible[index];
    if (!point) return;
    inspectedAt = point.time;
    const x = positionX(point.time);
    cursor.setAttribute("x1", x);
    cursor.setAttribute("x2", x);
    cursor.removeAttribute("visibility");
    const values = group.series.map(([key, label]) => `${label}: ${format(point[key])}`);
    readout.textContent = `${pointTime.format(point.time)} · ${values.join(" · ")}`;
    if (announce) announcement.textContent = readout.textContent;
  }

  function clearInspection() {
    inspectedAt = undefined;
    cursor?.setAttribute("visibility", "hidden");
    readout.textContent = "Point, tap, or use arrow keys to inspect.";
    announcement.textContent = "";
  }

  function nearest(time) {
    if (visible.length < 2) return 0;
    if (time <= visible[0].time) return 0;
    if (time >= visible.at(-1).time) return visible.length - 1;
    let low = 0;
    let high = visible.length - 1;
    while (high - low > 1) {
      const middle = Math.floor((high + low) / 2);
      if (visible[middle].time < time) low = middle;
      else high = middle;
    }
    return Math.abs(visible[low].time - time) <= Math.abs(visible[high].time - time) ? low : high;
  }

  frame.addEventListener("pointermove", (event) => {
    if (!visible.length || event.pointerType === "touch") return;
    inspectAtPointer(event);
  });
  frame.addEventListener("click", (event) => {
    if (event.detail && visible.length) inspectAtPointer(event);
  });
  function inspectAtPointer(event) {
    const { left, width: renderedWidth } = svg.getBoundingClientRect();
    if (!renderedWidth) return;
    const x = ((event.clientX - left) / renderedWidth) * width;
    const [, , from, to] = lastDraw;
    const time = from + ((x - plot.left) / (plot.right - plot.left)) * (to - from);
    inspect(nearest(time), false);
  }
  frame.addEventListener("pointerleave", () => {
    if (document.activeElement !== frame) clearInspection();
  });
  frame.addEventListener("focus", () => inspect(nearest(inspectedAt ?? Infinity), true));
  frame.addEventListener("blur", clearInspection);
  frame.addEventListener("keydown", (event) => {
    if (!visible.length) return;
    const current = nearest(inspectedAt ?? visible.at(-1).time);
    const indices = {
      ArrowLeft: Math.max(0, current - 1),
      ArrowRight: Math.min(visible.length - 1, current + 1),
      Home: 0,
      End: visible.length - 1,
    };
    if (!Object.hasOwn(indices, event.key)) return;
    event.preventDefault();
    inspect(indices[event.key], true);
  });

  function draw(points, averages, from, to, fallbackInterval) {
    lastDraw = [points, averages, from, to, fallbackInterval];
    let peak = 0;
    for (const point of points) {
      for (const [key] of group.series) {
        if (Number.isFinite(point[key])) peak = Math.max(peak, point[key]);
      }
    }
    const scale = 10 ** Math.floor(Math.log10(peak || 1));
    const top = peak ? Math.ceil(peak / scale) * scale : 1;
    const x = (time) => plot.left + ((time - from) / (to - from)) * (plot.right - plot.left);
    const y = (value) => plot.bottom - (value / top) * (plot.bottom - plot.top);
    positionX = x;
    visible = points.filter((point) => group.series.some(([key]) => Number.isFinite(point[key])));

    const drawing = document.createDocumentFragment();
    for (const value of [top, top / 2, 0]) {
      const at = y(value);
      drawing.append(
        svgElement("line", { x1: plot.left, x2: plot.right, y1: at, y2: at, class: "ui-history-gridline" }),
        svgElement("text", { x: plot.left - 8, y: at + 4, "text-anchor": "end" }, format(value)),
      );
    }
    const formatTime = to - from > 86_400_000 || new Date(from).getDate() !== new Date(to).getDate() ? dateTime : shortTime;
    drawing.append(
      svgElement("text", { x: width < 320 ? 4 : plot.left, y: 125 }, formatTime.format(from)),
      svgElement("text", { x: plot.right, y: 125, "text-anchor": "end" }, formatTime.format(to)),
    );

    group.series.forEach(([key], index) => {
      const samples = points.filter(point => Number.isFinite(point[key]));
      const average = samples.length ? samples.reduce((sum, point) => sum + point[key], 0) / samples.length : undefined;
      fields[index][0].textContent = format(samples.at(-1)?.[key]);
      fields[index][1].textContent = format(averages?.[key] ?? average);
      const series = `ui-history-series-${index}`;
      const commands = [];
      let previous;
      let segmentLength = 0;
      function finishSegment() {
        if (segmentLength === 1) {
          drawing.append(svgElement("circle", { cx: x(previous.time), cy: y(previous[key]), r: 2.4, class: series }));
        }
        segmentLength = 0;
      }
      for (const point of points) {
        if (!Number.isFinite(point[key])) {
          finishSegment();
          continue;
        }
        const interval = Math.max(previous?.intervalSeconds || fallbackInterval, point.intervalSeconds || fallbackInterval);
        if (previous && point.time - previous.time > 1.5 * interval * 1000) {
          finishSegment();
        }
        commands.push(`${segmentLength ? "L" : "M"}${x(point.time).toFixed(2)},${y(point[key]).toFixed(2)}`);
        previous = point;
        segmentLength += 1;
      }
      finishSegment();
      drawing.append(svgElement("path", { d: commands.join(" "), class: series, fill: "none" }));
    });

    cursor = svgElement("line", {
      y1: plot.top, y2: plot.bottom, class: "ui-history-cursor", visibility: "hidden",
    });
    drawing.append(cursor);
    svg.replaceChildren(drawing);
    frame.hidden = !visible.length;
    if (inspectedAt !== undefined && visible.length) inspect(nearest(inspectedAt), false);
    else clearInspection();
  }

  const resize = new ResizeObserver(([entry]) => {
    const measured = Math.round(entry.contentRect.width);
    if (measured <= 100 || width === measured) return;
    width = measured;
    plot.right = width - 12;
    svg.setAttribute("viewBox", `0 0 ${width} ${height}`);
    if (lastDraw) draw(...lastDraw);
  });
  resize.observe(frame);
  return draw;
}

export function mountHistory(root, formats) {
  root.className = "ui-history";
  root.innerHTML = `
    <header class="ui-section-heading">
      <h3 tabindex="-1">Usage history</h3>
    </header>
    <div class="ui-toolbar">
      <label class="ui-field">
        <span>Range</span>
        <select class="ui-input" name="history-range">
          <option value="1h">1 hour</option><option value="6h">6 hours</option>
          <option value="24h">24 hours</option><option value="7d">7 days</option>
        </select>
      </label>
      <div class="ui-button-row">
        <button class="ui-button" data-history-fit type="button" aria-pressed="false" disabled>Fit to data</button>
        <button class="ui-button" data-history-retry type="button" hidden>Retry</button>
      </div>
    </div>
    <div class="ui-button-row ui-history-modes" aria-label="History metrics" role="group">
      <button class="ui-button ui-button--quiet" type="button" data-history-mode="usage" aria-pressed="true">CPU / RAM</button>
      <button class="ui-button ui-button--quiet" type="button" data-history-mode="network" aria-pressed="false">Network</button>
      <button class="ui-button ui-button--quiet" type="button" data-history-mode="disk" aria-pressed="false">Disk</button>
    </div>
    <div class="ui-history-status" role="status"><p class="ui-notice" data-history-status hidden></p></div>
    <p class="ui-meta" data-history-meta hidden></p>
    <div class="ui-history-charts" hidden></div>`;
  const heading = root.querySelector("h3");
  const rangeControl = root.querySelector("select");
  const fitControl = root.querySelector("[data-history-fit]");
  const retry = root.querySelector("[data-history-retry]");
  const status = root.querySelector("[data-history-status]");
  const meta = root.querySelector("[data-history-meta]");
  const charts = root.querySelector(".ui-history-charts");
  const modes = [...root.querySelectorAll("[data-history-mode]")];
  const plots = groups.map((group) => {
    const chart = document.createElement("section");
    chart.className = "ui-surface ui-history-chart";
    charts.append(chart);
    return { chart, mode: group.mode, draw: createChart(chart, group, formats[group.unit]) };
  });

  let id = null;
  let name = "";
  let range = "1h";
  let mode = "usage";
  let fitted = false;
  let request;
  let timer;
  let result;
  let message = "";
  let lastSuccess = 0;

  function cadence() {
    return range === "1h" ? 30_000 : 60_000;
  }

  function setStatus(text, canRetry = false) {
    status.hidden = !text;
    status.dataset.tone = canRetry ? "warning" : "";
    if (status.textContent !== text) status.textContent = text;
    if (!canRetry && document.activeElement === retry) rangeControl.focus({ preventScroll: true });
    retry.hidden = !canRetry;
  }

  function redraw() {
    charts.hidden = meta.hidden = !result;
    charts.dataset.mode = mode;
    for (const button of modes) button.setAttribute("aria-pressed", String(button.dataset.historyMode === mode));
    fitControl.disabled = !result || result.points.length < 2;
    fitControl.setAttribute("aria-pressed", String(fitted && !fitControl.disabled));
    if (!result) return;

    const { points, history } = result;
    const latest = points.at(-1);
    const to = result.to;
    const from = result.from;
    const fit = fitted && !fitControl.disabled;
    const interval = history.bucketSeconds || history.sampleIntervalSeconds || 5;
    const fittedFrom = fit ? points[0].time : from;
    const fittedTo = fit ? latest.time : to;
    const plotTo = Math.max(fittedTo, fittedFrom + 1);
    for (const plot of plots) {
      plot.chart.hidden = plot.mode !== mode;
      if (!plot.chart.hidden) plot.draw(points, history.averages, fittedFrom, plotTo, interval);
    }
    const recorded = history.recordedPoints ?? points.length;
    const dataKind = history.hasMinuteAverages ? "Includes minute averages" : "Sampled data";
    const bucket = interval === 60 ? "1 min" : interval % 60 === 0 ? `${interval / 60} min` : `${interval} s`;
    meta.textContent = `${recorded.toLocaleString()} recorded ${recorded === 1 ? "point" : "points"} · ${dataKind} · ${bucket} buckets · Latest ${pointTime.format(latest.time)}`;
  }

  function cancel() {
    clearTimeout(timer);
    request?.abort();
    request = undefined;
  }

  function updateStatus() {
    if (message) return;
    if (result && Date.now() - lastSuccess > cadence() * 2) {
      setStatus("History refresh is delayed. Showing the last received history.", true);
    }
  }

  async function refresh() {
    if (id === null || document.hidden || request) return;
    clearTimeout(timer);
    const controller = new AbortController();
    request = controller;
    const deadline = setTimeout(() => controller.abort(), 15_000);
    if (!result) setStatus("Loading history…");
    try {
      const response = await fetch(`/api/history/${encodeURIComponent(id)}?range=${range}&maxPoints=1200`, {
        signal: controller.signal,
        cache: "no-store",
      });
      if (!response.ok) throw new Error(`HTTP ${response.status}`);
      const history = await response.json();
      if (request !== controller) return;

      const parsedTo = Date.parse(history.to);
      const to = Number.isFinite(parsedTo) ? parsedTo : Date.now();
      const parsedFrom = Date.parse(history.from);
      const from = Number.isFinite(parsedFrom) && parsedFrom < to ? parsedFrom : to - ranges.get(range);
      const points = (history.points ?? [])
        .map((point) => ({ ...point, time: Date.parse(point.timestamp) }))
        .filter((point) => point.time >= from && point.time <= to)
        .sort((first, second) => first.time - second.time);

      if (!history.enabled) {
        message = "History is disabled for this range.";
      } else if (!points.length) {
        message = "No history has been recorded for this range.";
      } else {
        message = "";
        lastSuccess = Date.now();
        result = { points, history, from, to };
        redraw();
      }
      setStatus(message && result ? `${message} Showing the last received history.` : message, Boolean(message && result));
    } catch {
      if (request !== controller) return;
      message = result ? "Could not refresh history. Showing the last received history." : "Could not load history.";
      setStatus(message, true);
    } finally {
      clearTimeout(deadline);
      if (request === controller) {
        request = undefined;
        if (!document.hidden) timer = setTimeout(refresh, cadence());
      }
    }
  }

  function load() {
    cancel();
    result = undefined;
    message = "";
    redraw();
    setStatus(document.hidden ? "History refresh is paused." : "Loading history…");
    refresh();
  }

  function visibilityChanged() {
    if (document.hidden) cancel();
    else refresh();
  }

  rangeControl.addEventListener("change", () => {
    if (!ranges.has(rangeControl.value)) return;
    range = rangeControl.value;
    fitted = false;
    load();
  });
  for (const button of modes) {
    button.addEventListener("click", () => {
      mode = button.dataset.historyMode;
      redraw();
    });
  }
  fitControl.addEventListener("click", () => {
    fitted = !fitted;
    redraw();
  });
  retry.addEventListener("click", refresh);

  return {
    open(containerId, label) {
      id = containerId;
      name = label;
      heading.textContent = `Usage history · ${name}`;
      rangeControl.value = range = "1h";
      mode = "usage";
      fitted = false;
      document.addEventListener("visibilitychange", visibilityChanged);
      load();
    },
    rename(label) {
      if (name === label) return;
      name = label;
      heading.textContent = `Usage history · ${name}`;
    },
    tick: updateStatus,
    close() {
      id = null;
      cancel();
      document.removeEventListener("visibilitychange", visibilityChanged);
    },
  };
}
