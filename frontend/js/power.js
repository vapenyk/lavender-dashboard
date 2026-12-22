(() => {
  const { unit, textPercent, humanName } = window.Lavender;
  const kinds = { input: "Power input", battery: "Battery", cpu: "CPU package", domain: "Energy domain", sensor: "Hardware sensor", ups: "UPS" };

  function powerViews(readings) {
    const packages = new Map();
    const rows = [];
    for (const reading of readings) {
      if (reading.kind !== "cpu") {
        rows.push(reading);
        continue;
      }
      // MSR and MMIO report the same physical package. Prefer a readable counter.
      const previous = packages.get(reading.name);
      if (!previous) {
        packages.set(reading.name, { ...reading, sources: [reading.source] });
      } else {
        const measured = !Number.isFinite(previous.powerW) && Number.isFinite(reading.powerW) ? reading : previous;
        packages.set(reading.name, { ...measured, id: previous.id, sources: [...new Set([...previous.sources, reading.source])] });
      }
    }
    return [...rows, ...packages.values()].map(r => {
      // Offline power-supply devices may advertise their negotiated limits.
      // Those values cannot establish live power flow.
      const offline = r.online === false && r.kind !== "battery" && r.kind !== "ups";
      return {
        ...r,
        offline,
        source: (r.sources || [r.source]).filter(Boolean).join(" / "),
        displayName: humanName(r.name),
        kindText: kinds[r.kind] || r.kind,
        fields: [
          { label: "Power", value: offline ? "—" : unit(r.powerW, "W") },
          { label: "Voltage", value: offline ? "—" : unit(r.voltageV, "V") },
          { label: "Current", value: offline ? "—" : unit(r.currentA, "A", 3) },
          { label: "Charge level", value: textPercent(r.capacity) },
          { label: "Status", value: offline ? "—" : [r.online === true ? "Online" : "", r.status].filter(Boolean).join(" · ") || "—" }
        ].filter(field => field.value !== "—")
      };
    });
  }

  Object.assign(window.Lavender, { powerViews });
})();
