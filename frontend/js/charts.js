(() => {
  const { formatBytes, formatCPU } = window.Lavender;

  function chartStats(history, key) {
    const values = (history?.points || []).map(point => point[key]).filter(Number.isFinite);
    return {
      latest: values.at(-1),
      average: values.length ? values.reduce((sum, value) => sum + value, 0) / values.length : null
    };
  }

  // Basecoat configures Chart.js colors, grid lines and interactive tooltips.
  // A linear time axis preserves gaps and mixed sample intervals.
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

  function renderHistoryCharts(history, range, reset = false) {
    if (reset) clearHistoryCharts();
    if (!history?.points?.length) return;
    const labelTime = value => new Date(value).toLocaleString([], range === "7d" ? {
      month: "short", day: "numeric", hour: "2-digit", minute: "2-digit"
    } : { hour: "2-digit", minute: "2-digit" });
    for (const [kind, key, label, color, format] of [
      ["cpu", "cpuPercent", "CPU", "--metric-cpu", formatCPU],
      ["ram", "memoryUsedBytes", "RAM", "--metric-memory", formatBytes]
    ]) {
      const canvas = document.querySelector('[data-history-chart="' + kind + '"]');
      if (!canvas) continue;
      const points = history.points
        .filter(point => Number.isFinite(point[key]) && Number.isFinite(Date.parse(point.timestamp)))
        .map(point => ({ x: Date.parse(point.timestamp), y: point[key] }));
      const existing = canvas.chart;
      if (existing && canvas.dataset.historyRange === range) {
        existing.data.datasets[0].data = points;
        existing.options.scales.x.min = Date.parse(history.from);
        existing.options.scales.x.max = Date.parse(history.to);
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
            fill: true, tension: 0.22
          }]
        },
        options: {
          animation: false,
          parsing: false,
          interaction: { mode: "nearest", intersect: false },
          scales: {
            x: {
              type: "linear", min: Date.parse(history.from), max: Date.parse(history.to),
              ticks: { color: "var(--muted-foreground)", maxTicksLimit: 4, callback: labelTime }
            },
            y: {
              beginAtZero: true, ticks: { color: "var(--muted-foreground)", maxTicksLimit: 4, callback: format }
            }
          },
          plugins: {
            decimation: { enabled: true, algorithm: "min-max", threshold: 600 },
            tooltip: { callbacks: {
              title: items => items.length ? labelTime(items[0].parsed.x) : "",
              label: item => {
                // Basecoat's external tooltip displays the formatted tooltip item.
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

  Object.assign(window.Lavender, { chartStats, loadChartLibraries, clearHistoryCharts, renderHistoryCharts, dismissChartTooltips });
})();
