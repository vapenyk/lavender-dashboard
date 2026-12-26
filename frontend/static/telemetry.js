const powerTotals = [
  ["inputW", "Measured input"],
  ["systemW", "Estimated system draw"],
  ["chargeW", "Battery charging"],
  ["dischargeW", "Battery discharging"],
  ["cpuW", "CPU packages"],
];

const powerGroups = [
  ["input", "Host inputs"],
  ["battery", "Host batteries", "Positive watts and amps indicate charging; negative values indicate discharging."],
  ["ups", "UPS", "UPS readings describe the UPS and are separate from host input."],
  ["cpu", "CPU packages (RAPL)", "Package power is a separate measurement and can include the domains below."],
  ["domain", "RAPL domains", "Domains can overlap with package power and should not be added together."],
  ["sensor", "Other power channels", "These readings describe individual sensors or peripherals."],
];

const powerMeasurements = [
  ["powerW", "Power", "W"],
  ["voltageV", "Voltage", "V"],
  ["currentA", "Current", "A"],
  ["capacity", "Charge", "%"],
];

const sensorKinds = new Map([
  ["temperature", "Temperature"],
  ["fan", "Fan speed"],
  ["voltage", "Voltage"],
  ["current", "Current"],
  ["power", "Power"],
  ["energy", "Energy"],
  ["humidity", "Humidity"],
  ["pwm", "PWM duty cycle"],
  ["frequency", "Frequency"],
  ["intrusion", "Chassis intrusion"],
]);

const numberFormat = new Intl.NumberFormat("en", { maximumFractionDigits: 3 });
const smallNumberFormat = new Intl.NumberFormat("en", { maximumSignificantDigits: 3 });
const hostTimeFormat = new Intl.DateTimeFormat("en", { dateStyle: "short", timeStyle: "medium" });
const finite = Number.isFinite;

function node(tag, className, text) {
  const element = document.createElement(tag);
  if (className) element.className = className;
  if (text != null) element.textContent = text;
  return element;
}

function text(element, value) {
  if (element.textContent !== value) element.textContent = value;
}

function displayNumber(value, unit = "", signed = false) {
  const format = Math.abs(value) < 0.001 ? smallNumberFormat : numberFormat;
  const prefix = signed && value > 0 ? "+" : "";
  return `${prefix}${format.format(value === 0 ? 0 : value)}${unit ? `\u00a0${unit}` : ""}`;
}

function label(value) {
  const words = String(value || "").replace(/[_-]+/g, " ");
  return words ? words[0].toUpperCase() + words.slice(1) : "";
}

function sensorKind(kind) {
  return sensorKinds.get(kind) || label(kind) || "Other";
}

function readingKey(reading) {
  return reading.id || reading.attribute || reading.name;
}

// Keep the elements that own keyboard focus and native disclosure state in place.
function keyedList(parent, create) {
  let previous = new Map();
  return (items, keyFor) => {
    const current = new Map();
    for (const item of items) {
      const key = keyFor(item);
      const entry = previous.get(key) || create(key);
      entry.update(item);
      current.set(key, entry);
    }
    for (const [key, entry] of previous) {
      if (!current.has(key)) entry.element.remove();
    }
    const focused = parent.contains(document.activeElement) ? document.activeElement : null;
    let cursor = parent.firstElementChild;
    for (const { element } of current.values()) {
      if (element !== cursor) {
        if (element.parentElement === parent && parent.moveBefore) parent.moveBefore(element, cursor);
        else parent.insertBefore(element, cursor);
      }
      cursor = element.nextElementSibling;
    }
    if (focused && document.activeElement !== focused) focused.focus({ preventScroll: true });
    previous = current;
  };
}

function pair() {
  const element = node("div", "telemetry-pair");
  const title = node("dt", "ui-muted");
  const value = node("dd");
  element.append(title, value);
  return {
    element,
    update([name, formatted]) {
      text(title, name);
      text(value, formatted);
    },
  };
}

function statusBadge(value, tone = "neutral") {
  const badge = node("span", "ui-badge ui-status", value);
  badge.dataset.tone = tone;
  return badge;
}

function alertCounts(alerts) {
  const counts = new Map();
  for (const alert of alerts) {
    const level = alert.level || "alert";
    counts.set(level, (counts.get(level) || 0) + 1);
  }
  return [...counts].sort(([a], [b]) => {
    const priority = { critical: 0, warning: 1 };
    return (priority[a] ?? 2) - (priority[b] ?? 2);
  });
}

function alertTone(level) {
  if (level === "critical") return "danger";
  if (level === "warning") return "warning";
  return "neutral";
}

function alertBadges(parent, alerts) {
  parent.replaceChildren(...alertCounts(alerts).map(([level, count]) =>
    statusBadge(`${count} ${level}${level === "alert" && count !== 1 ? "s" : ""}`, alertTone(level)),
  ));
}

function reportFreshness(element, snapshot, state) {
  const date = new Date(snapshot?.hostUpdatedAt || NaN);
  const formatted = date.getFullYear() > 1 ? hostTimeFormat.format(date) : "";
  const parts = [];
  if (state.hasData && state.live === false) parts.push("Live feed disconnected");
  if (formatted) parts.push(`Host updated ${formatted}`);
  text(element, parts.join(" · "));
  element.hidden = parts.length === 0;
}

function powerRow() {
  const element = node("li", "telemetry-power-row");
  const identity = node("div", "telemetry-identity");
  const title = node("strong");
  const source = node("span", "ui-muted");
  const status = node("div", "telemetry-badges");
  const metrics = node("dl", "telemetry-measurements");
  const unavailable = node("span", "ui-muted", "No measurements");
  identity.append(title, source);
  element.append(identity, status, metrics, unavailable);
  const updateMetrics = keyedList(metrics, pair);
  return {
    element,
    update(reading) {
      text(title, reading.name || reading.id || "Power channel");
      text(source, reading.source || "");
      source.hidden = !reading.source;
      const badges = [];
      let connection = "";
      if (typeof reading.online === "boolean") {
        connection = reading.online ? "Online" : "Offline";
        badges.push(statusBadge(connection, reading.online ? "success" : "neutral"));
      }
      if (reading.status && reading.status.toLowerCase() !== connection.toLowerCase()) {
        badges.push(statusBadge(reading.status));
      }
      status.replaceChildren(...badges);
      status.hidden = badges.length === 0;
      const values = powerMeasurements
        .filter(([key]) => finite(reading[key]))
        .map(([key, name, unit]) => {
          const signed = reading.kind === "battery" && (key === "powerW" || key === "currentA");
          return [name, displayNumber(reading[key], unit, signed)];
        });
      updateMetrics(values, ([name]) => name);
      unavailable.hidden = values.length > 0;
      metrics.hidden = values.length === 0;
    },
  };
}

function powerGroup() {
  const element = node("section", "telemetry-block");
  const title = node("h2");
  const note = node("p", "telemetry-note ui-muted");
  const rows = node("ul", "telemetry-rows");
  element.append(title, note, rows);
  const updateRows = keyedList(rows, powerRow);
  return {
    element,
    update({ name, description, readings }) {
      text(title, name);
      text(note, description || "");
      note.hidden = !description;
      updateRows(readings, readingKey);
    },
  };
}

function mountPower(root) {
  const freshness = root.querySelector("[data-telemetry-freshness]");
  const totals = root.querySelector("[data-power-totals]");
  const note = root.querySelector("[data-power-note]");
  const empty = root.querySelector("[data-power-empty]");
  const nut = root.querySelector("[data-power-nut]");
  const unavailable = root.querySelector("[data-power-unavailable]");
  const updateTotals = keyedList(totals, pair);
  const updateGroups = keyedList(root.querySelector("[data-power-channels]"), powerGroup);
  const updateMissing = keyedList(root.querySelector("[data-power-missing]"), powerRow);

  return (snapshot, state) => {
    reportFreshness(freshness, snapshot, state);
    const power = snapshot?.power;
    const readings = power?.readings || [];
    const summary = powerTotals.filter(([key]) => finite(power?.[key]))
      .map(([key, name]) => [name, displayNumber(power[key], "W")]);
    totals.hidden = summary.length === 0;
    updateTotals(summary, ([name]) => name);
    note.hidden = !finite(power?.systemW);
    text(note, finite(power?.inputW)
      ? "System draw is estimated from measured input and net host battery power."
      : "System draw is estimated from host battery discharge.");

    const disconnected = power?.nutStatus && power.nutStatus.toLowerCase() !== "connected";
    nut.hidden = !disconnected;
    if (disconnected) {
      const message = `Network UPS Tools (NUT): ${label(power.nutStatus)}`;
      if (nut.textContent !== message) nut.replaceChildren(statusBadge(message, "warning"));
    }

    const groups = new Map(powerGroups.map(([key, name, description]) => [
      key, { key, name, description, readings: [] },
    ]));
    const missing = [];
    for (const reading of readings) {
      const measurable = powerMeasurements.some(([key]) => finite(reading[key]));
      if (measurable || typeof reading.online === "boolean" || reading.status) {
        const group = groups.get(reading.kind) || groups.get("sensor");
        group.readings.push(reading);
      } else {
        missing.push(reading);
      }
    }
    updateGroups([...groups.values()].filter(({ readings }) => readings.length), ({ key }) => key);
    updateMissing(missing, readingKey);
    unavailable.hidden = missing.length === 0;
    text(unavailable.querySelector("summary"), `Unavailable channels (${missing.length})`);
    empty.hidden = readings.length > 0 || summary.length > 0;
    text(empty, !power && !state.hasData ? "Waiting for host power data…" : "No power readings are available.");
  };
}

function limitGroup({ name }) {
  if (/^(critical |emergency |critical$|hot$)/i.test(name)) return "Critical and emergency";
  if (/^(rated |power cap$)/i.test(name)) return "Ratings and caps";
  if (/^(minimum$|maximum$|alert |average )/i.test(name)) return "Operating bounds";
  return "Other limits and trip points";
}

function channelLimits(limits, unit) {
  const groups = new Map();
  for (const limit of limits) {
    if (!finite(limit.value)) continue;
    const name = limitGroup(limit);
    if (!groups.has(name)) groups.set(name, []);
    groups.get(name).push(limit);
  }
  return [...groups].map(([name, entries]) => {
    const section = node("section", "telemetry-limit-group");
    const list = node("dl", "telemetry-measurements");
    for (const limit of entries) {
      const row = pair();
      row.update([label(limit.name), displayNumber(limit.value, unit)]);
      list.append(row.element);
    }
    section.append(node("h4", "", name), list);
    return section;
  });
}

function sensorValue(reading) {
  if (!finite(reading.value)) return "Unavailable";
  if (reading.kind === "intrusion") {
    if (reading.value === 0) return "Clear";
    if (reading.value === 1) return "Intrusion detected";
    return "Unknown state";
  }
  return displayNumber(reading.value, reading.unit);
}

function sensorChannel(key, disclosureStates) {
  const element = node("details", "telemetry-channel");
  const summary = node("summary", "telemetry-disclosure");
  const name = node("span", "telemetry-disclosure-label");
  const value = node("span", "telemetry-value");
  const badges = node("span", "telemetry-badges");
  const body = node("div", "telemetry-channel-body");
  const metadata = node("dl", "telemetry-measurements");
  const alerts = node("ul", "telemetry-channel-alerts");
  const limits = node("div", "telemetry-limits");
  summary.append(name, value, badges);
  body.append(metadata, alerts, limits);
  element.append(summary, body);
  element.open = disclosureStates.get(key) ?? false;
  element.addEventListener("toggle", () => disclosureStates.set(key, element.open));
  const updateMetadata = keyedList(metadata, pair);
  return {
    element,
    update(reading) {
      text(name, reading.name || reading.id || "Sensor channel");
      text(value, sensorValue(reading));
      const alarmList = reading.alerts || [];
      alertBadges(badges, alarmList);
      badges.hidden = alarmList.length === 0;
      const fields = [["Kind", sensorKind(reading.kind)]];
      if (reading.id) fields.push(["Channel", reading.id]);
      if (reading.attribute) fields.push(["Attribute", reading.attribute]);
      if (reading.unit) fields.push(["Unit", reading.unit]);
      updateMetadata(fields, ([name]) => name);
      alerts.replaceChildren(...alarmList.map(({ level, message }) => {
        const line = node("li");
        line.append(statusBadge(label(level) || "Alert", alertTone(level)), node("span", "", message));
        return line;
      }));
      alerts.hidden = alarmList.length === 0;
      limits.replaceChildren(...channelLimits(reading.limits || [], reading.unit));
      limits.hidden = !limits.firstElementChild;
    },
  };
}

function sensorGroup(deviceKey, kind, disclosureStates) {
  const element = node("section", "telemetry-sensor-kind");
  const title = node("h3", "", sensorKind(kind));
  const rows = node("div", "telemetry-sensor-channels");
  element.append(title, rows);
  const updateRows = keyedList(rows, (key) => sensorChannel(JSON.stringify([deviceKey, kind, key]), disclosureStates));
  return {
    element,
    update({ readings, visible }) {
      updateRows(readings, readingKey);
      for (const [index, row] of Array.from(rows.children).entries()) row.hidden = !visible[index];
      element.hidden = !visible.some(Boolean);
    },
  };
}

function sensorDevice(deviceKey, disclosureStates) {
  const element = node("details", "ui-panel telemetry-device");
  const summary = node("summary", "telemetry-disclosure telemetry-device-summary");
  const title = node("strong", "telemetry-disclosure-label");
  const count = node("span", "ui-muted");
  const badges = node("span", "telemetry-badges");
  const metadata = node("p", "telemetry-device-meta ui-muted");
  const groups = node("div", "telemetry-sensor-groups");
  summary.append(title, count, badges);
  element.append(summary, metadata, groups);
  element.open = disclosureStates.get(deviceKey) ?? true;
  element.addEventListener("toggle", () => disclosureStates.set(deviceKey, element.open));
  const updateGroups = keyedList(groups, (kind) => sensorGroup(deviceKey, kind, disclosureStates));
  return {
    element,
    update({ device, matches, filtered }) {
      const readings = device.readings || [];
      const allAlerts = readings.flatMap((reading) => reading.alerts || []);
      text(title, device.name || device.id || "Sensor device");
      text(count, filtered ? `${matches.length} of ${readings.length} channels`
        : `${readings.length} ${readings.length === 1 ? "channel" : "channels"}`);
      text(metadata, [...new Set([device.source, device.id, device.device].filter(Boolean))].join(" · "));
      metadata.hidden = !metadata.textContent;
      alertBadges(badges, allAlerts);
      badges.hidden = !badges.firstElementChild;
      const matching = new Set(matches);
      const byKind = new Map();
      for (const reading of readings) {
        if (!byKind.has(reading.kind)) {
          byKind.set(reading.kind, { kind: reading.kind, readings: [], visible: [] });
        }
        const group = byKind.get(reading.kind);
        group.readings.push(reading);
        group.visible.push(matching.has(reading));
      }
      updateGroups([...byKind.values()], ({ kind }) => kind);
      element.hidden = matches.length === 0;
    },
  };
}

function sensorRanges(readings) {
  const ranges = new Map();
  for (const { kind, unit, value } of readings) {
    if (!finite(value)) continue;
    const key = JSON.stringify([kind, unit || ""]);
    if (!ranges.has(key)) {
      ranges.set(key, { kind, unit, min: value, max: value, clear: 0, tripped: 0 });
    }
    const range = ranges.get(key);
    range.min = Math.min(range.min, value);
    range.max = Math.max(range.max, value);
    if (kind === "intrusion" && value === 0) range.clear++;
    if (kind === "intrusion" && value === 1) range.tripped++;
  }
  return [...ranges].map(([key, { kind, unit, min, max, clear, tripped }]) => {
    const formatted = kind === "intrusion"
      ? `${clear} clear · ${tripped} tripped`
      : `${displayNumber(min, unit)} – ${displayNumber(max, unit)}`;
    return { key, pair: [sensorKind(kind), formatted] };
  });
}

function deviceMatches(device, terms) {
  const identity = [device.id, device.name, device.source, device.device].join(" ");
  return (device.readings || []).filter((reading) => {
    const haystack = [
      identity, reading.id, reading.name, reading.kind, sensorKind(reading.kind), reading.attribute, reading.unit,
    ].join(" ").toLowerCase();
    return terms.every((term) => haystack.includes(term));
  });
}

function mountSensors(root) {
  const freshness = root.querySelector("[data-telemetry-freshness]");
  const search = root.querySelector("[data-sensor-search]");
  const alerts = root.querySelector("[data-sensor-alerts]");
  const summary = root.querySelector("[data-sensor-summary]");
  const count = root.querySelector("[data-sensor-count]");
  const empty = root.querySelector("[data-sensor-empty]");
  const disclosureStates = new Map();
  const updateRanges = keyedList(root.querySelector("[data-sensor-ranges]"), () => {
    const row = pair();
    return { element: row.element, update: (range) => row.update(range.pair) };
  });
  const updateDevices = keyedList(root.querySelector("[data-sensor-devices]"),
    (key) => sensorDevice(key, disclosureStates));
  let devices = [];
  let waiting = true;

  function filter() {
    const terms = search.value.trim().toLowerCase().split(/\s+/).filter(Boolean);
    const filtered = terms.length > 0;
    const results = devices.map((device) => ({ device, matches: deviceMatches(device, terms), filtered }));
    const total = devices.reduce((sum, device) => sum + (device.readings?.length || 0), 0);
    const found = results.reduce((sum, { matches }) => sum + matches.length, 0);
    updateDevices(results, ({ device }) => device.id || device.device || device.name);
    empty.hidden = found > 0;
    text(empty, total ? "No sensors match your search."
      : waiting ? "Waiting for host sensor data…" : "No host sensors are available.");
    count.hidden = !filtered || found === 0;
    text(count, `${found} of ${total} channels match`);
  }

  search.addEventListener("input", filter);
  search.addEventListener("search", filter);

  return (snapshot, state) => {
    reportFreshness(freshness, snapshot, state);
    devices = snapshot?.sensors || [];
    waiting = snapshot?.sensors == null && !state.hasData;
    const readings = devices.flatMap((device) => device.readings || []);
    const allAlerts = readings.flatMap((reading) => reading.alerts || []);
    const badges = node("span", "telemetry-badges");
    alertBadges(badges, allAlerts);
    alerts.replaceChildren(node("strong", "", "Sensor alerts"),
      allAlerts.length ? badges : statusBadge("No active alerts", "neutral"));
    alerts.hidden = readings.length === 0;
    const ranges = sensorRanges(readings);
    updateRanges(ranges, ({ key }) => key);
    summary.hidden = ranges.length === 0;
    filter();
  };
}

export function mountTelemetry(powerRoot, sensorsRoot) {
  const renderPower = powerRoot && mountPower(powerRoot);
  const renderSensors = sensorsRoot && mountSensors(sensorsRoot);
  return {
    render(snapshot, state = {}) {
      renderPower?.(snapshot, state);
      renderSensors?.(snapshot, state);
    },
  };
}
