(() => {
  const { formatBytes, formatCPU, formatRate } = window.Lavender;
  const chartGroups = {
    usage: [
      { id: "cpu", key: "cpuPercent", label: "CPU usage", color: "--metric-cpu", format: formatCPU },
      { id: "ram", key: "memoryUsedBytes", label: "Memory usage", color: "--metric-memory", format: formatBytes }
    ],
    network: [
      { id: "rx", key: "networkRxBytesPerSecond", label: "Network received", color: "--metric-storage", format: formatRate },
      { id: "tx", key: "networkTxBytesPerSecond", label: "Network sent", color: "--metric-temperature", format: formatRate }
    ],
    disk: [
      { id: "read", key: "blockReadBytesPerSecond", label: "Disk read", color: "--metric-storage", format: formatRate },
      { id: "write", key: "blockWriteBytesPerSecond", label: "Disk write", color: "--metric-power", format: formatRate }
    ]
  };

  function historyChartViews(history, mode) {
    return (chartGroups[mode] || chartGroups.usage).map(spec => {
      const values = (history?.points || []).map(point => point[spec.key]).filter(Number.isFinite);
      return {
        id: spec.id, label: spec.label, available: values.length > 0,
        latest: spec.format(values.at(-1)),
        average: "Avg " + spec.format(history?.averages?.[spec.key] ??
          (values.length ? values.reduce((sum, value) => sum + value, 0) / values.length : null))
      };
    });
  }

  let chartLibraries;
  function loadChartLibraries() {
    if (!chartLibraries) {
      const load = src => new Promise((resolve, reject) => {
        const script = document.createElement("script");
        script.src = src;
        script.onload = resolve;
        script.onerror = () => {
          script.remove();
          reject(Error("Chart library unavailable"));
        };
        document.head.append(script);
      });
      chartLibraries = (async () => {
        if (!window.Chart) await load("/vendor/chartjs/chart.umd.min.js");
        window.Chart.defaults.font.family = getComputedStyle(document.body).fontFamily;
        if (!window.basecoat.chart) await load("/vendor/basecoat/basecoat-chart.min.js");
      })().catch(error => {
        chartLibraries = null;
        throw error;
      });
    }
    return chartLibraries;
  }

  const historyCanvases = new Set();
  function clearHistoryCharts() {
    for (const canvas of historyCanvases) canvas._destroy?.();
    historyCanvases.clear();
  }

  function renderHistoryCharts(history, range, mode, reset = false, fit = false) {
    if (reset) clearHistoryCharts();
    if (!history?.points?.length) return;
    const minimum = Date.parse(fit ? history.points[0].timestamp : history.from);
    const maximum = Date.parse(fit ? history.points.at(-1).timestamp : history.to);
    const labelTime = value => new Date(value).toLocaleString([], range === "7d" ? {
      month: "short", day: "numeric"
    } : range === "24h" ? {
      day: "numeric", hour: "2-digit", minute: "2-digit"
    } : { hour: "2-digit", minute: "2-digit" });
    const tooltipTime = value => new Date(value).toLocaleString([], {
      month: "short", day: "numeric", hour: "2-digit", minute: "2-digit"
    });
    for (const spec of chartGroups[mode] || chartGroups.usage) {
      const { id, key, label, color, format } = spec;
      const canvas = document.querySelector('[data-history-chart="' + id + '"]');
      if (!canvas) continue;
      const points = [];
      let previous;
      for (const point of history.points) {
        const timestamp = Date.parse(point.timestamp);
        if (!Number.isFinite(timestamp)) continue;
        const interval = point.intervalSeconds || history.bucketSeconds || history.sampleIntervalSeconds;
        if (previous && timestamp - previous.x > Math.max(previous.interval, interval) * 1500) {
          points.push({ x: previous.x + 1, y: null });
        }
        points.push({ x: timestamp, y: Number.isFinite(point[key]) ? point[key] : null });
        previous = { x: timestamp, interval };
      }
      if (!points.some(point => point.y !== null)) continue;
      const existing = canvas.chart;
      if (existing && canvas.dataset.historyRange === range) {
        existing.data.datasets[0].data = points;
        existing.options.plugins.decimation.enabled = !points.some(point => point.y === null);
        existing.options.scales.x.min = minimum;
        existing.options.scales.x.max = maximum;
        existing.update("none");
        continue;
      }
      const stroke = getComputedStyle(canvas).getPropertyValue(color).trim();
      window.basecoat.chart(canvas, {
        type: "line",
        chartData: {
          datasets: [{
            label, data: points, borderColor: stroke, borderWidth: 1.8,
            backgroundColor: stroke + "18", pointBackgroundColor: stroke, pointBorderColor: stroke, pointRadius: 0, pointHoverRadius: 4,
            fill: true, tension: 0.22, spanGaps: false
          }]
        },
        options: {
          animation: false,
          parsing: false,
          interaction: { mode: "nearest", intersect: false },
          scales: {
            x: {
              type: "linear", min: minimum, max: maximum,
              ticks: { color: "var(--muted-foreground)", maxTicksLimit: 4, callback: labelTime }
            },
            y: {
              beginAtZero: true, ticks: { color: "var(--muted-foreground)", maxTicksLimit: 4, callback: format }
            }
          },
          plugins: {
            decimation: { enabled: !points.some(point => point.y === null), algorithm: "min-max", threshold: 600 },
            tooltip: { callbacks: {
              title: items => items.length ? tooltipTime(items[0].parsed.x) : "",
              label: item => {
                item.formattedValue = format(item.parsed.y);
                return label + ": " + item.formattedValue;
              }
            } }
          }
        }
      });
      canvas.dataset.historyRange = range;
      historyCanvases.add(canvas);
    }
  }

  function dismissChartTooltips(event) {
    const active = event.target.closest("canvas[data-history-chart]");
    for (const canvas of historyCanvases) {
      if (canvas === active) continue;
      const chart = canvas.chart;
      if (chart?.tooltip?.getActiveElements().length) {
        chart.tooltip.setActiveElements([], { x: 0, y: 0 });
        chart.draw();
      }
    }
  }

  Object.assign(window.Lavender, { historyChartViews, loadChartLibraries, clearHistoryCharts, renderHistoryCharts, dismissChartTooltips });
})();
