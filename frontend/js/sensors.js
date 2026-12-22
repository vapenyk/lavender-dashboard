(() => {
  const { unit, humanName } = window.Lavender;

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

  function alertClass(alerts) {
    return alerts.some(a => a.level === "critical") ? "sensor-critical" : alerts.length ? "sensor-warning" : "";
  }

  function limitGroups(reading) {
    const groups = new Map();
    for (const limit of reading.limits || []) {
      const values = groups.get(limit.name) || [];
      values.push(limit.value);
      groups.set(limit.name, values);
    }
    return [...groups].map(([name, values]) => ({
      name: humanName(name),
      values: [...new Set(values.sort((a,b) => a-b).map(value => sensorValue(reading, value)))]
    }));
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
      const icon = { temperature: "temperature", fan: "fan", voltage: "power", current: "power", power: "power", energy: "battery", frequency: "resources" }[kind] || "sensors";
      return { kind, icon, label: sensorKinds[kind] || kind, value, statusClass: alertClass(rows.flatMap(r => r.alerts || [])) };
    });
    return {
      ...chip, summary,
      displayName: humanName(chip.name),
      hasAlerts: alerts.length > 0,
      deviceText: chip.device ? chip.device.split("/").at(-1) + " · hwmon" : chip.source === "thermal" ? "Linux thermal" : "Linux hwmon",
      countText: readings.length + (readings.length === 1 ? " reading" : " readings"),
      statusText: alerts.length ? alerts.length + (alerts.length === 1 ? " alert" : " alerts") : "No alerts",
      statusClass: alertClass(alerts),
      readings: readings.map(r => ({
        ...r,
        categoryText: [sensorKinds[r.kind] || r.kind, r.attribute].filter(Boolean).join(" · "),
        valueText: sensorValue(r),
        limitGroups: limitGroups(r),
        statusClass: alertClass(r.alerts || []),
        alertText: (r.alerts || []).map(a => a.message).join(" · "),
        alertClass: r.alerts?.some(a => a.level === "critical") ? "sensor-critical" : "sensor-warning"
      }))
    };
  }


  Object.assign(window.Lavender, { sensorChip });
})();
