document.addEventListener("alpine:init", () => {
  const { storage, clearHistoryCharts } = window.Lavender;
  const initial = {
    name: "Lavender", lanHost: "", tailscaleHost: "",
    apps: [], managers: [], resources: [], hardware: {}, metrics: {}, power: {}, gpus: [], sensors: [], docker: "connecting", cloudflare: "not configured"
  };

  Alpine.data("dashboard", () => {
    const component = {
    snapshot: initial,
    query: "",
    overviewMetric: "",
    overviewMetricDetail: "",
    overviewMetricTimer: null,
    pendingMetric: "",
    appScope: storage.get("lavender-app-scope", "apps"),
    dockHidden: false,
    dockScroll: 0,
    dockScrollDelta: 0,
    mode: storage.get("lavender-mode", "auto"),
    themeMode: storage.get("lavender-theme", "system"),
    theme: "dark",
    lastManager: storage.get("lavender-manager", ""),
    appDetailID: "",
    appPress: null,
    appPressTimer: null,
    appLongPressed: false,
    swipeStart: null,
    suppressNavClick: 0,
    connected: false,
    lastSnapshotAt: 0,
    clockNow: Date.now(),
    connectionTimer: null,
    mobileLayout: matchMedia("(max-width: 800px)").matches,
    page: "overview",
    resourceQuery: "",
    sensorQuery: "",
    sortBy: "cpu",
    resourceOrder: [],
    wideResources: false,
    compactResources: false,
    resourceWidthObserver: null,
    selectedID: "",
    historyPanelID: "",
    historyCloseTimer: null,
    historyRange: "1h",
    historyMode: "usage",
    historyFit: false,
    lastHistoryAt: 0,
    loadedRange: "",
    historyAbort: null,
    history: null,
    historyError: "",
    historyLoading: false,
    historyRequest: 0,
    historyTimer: null,
    eventSource: null,
    init() {
      this.applyTheme();
      matchMedia("(prefers-color-scheme: dark)").addEventListener("change", () => this.applyTheme());
      const sidebar = document.getElementById("dashboard-sidebar");
      if (storage.get("lavender-sidebar", "open") === "closed") {
        sidebar.dataset.initialOpen = "false";
        if (sidebar.dataset.sidebarInitialized && matchMedia("(min-width: 801px)").matches) sidebar.close();
      }
      this.navigateFromHash();
      this.$watch("mode", value => storage.set("lavender-mode", value));
      this.$watch("appScope", value => storage.set("lavender-app-scope", value));
      this.$watch("sortBy", () => this.sortResources());
      this.$watch("historyRange", () => { this.historyFit = false; if (this.selectedID) this.loadHistory(); });
      this.$watch("historyMode", () => {
        clearHistoryCharts();
        if (this.hasHistory) this.$nextTick(() => this.drawHistory());
      });
      this.$watch("resourceQuery", () => {
        if (this.selectedID && !this.resourceRows.some(row => row.id === this.selectedID)) this.closeResource("", true);
      });
      this.historyTimer = setInterval(() => {
        if (this.selectedID && this.page === "resources" && !document.hidden &&
            document.querySelector(".history-panel")?.getClientRects().length && (this.historyRange === "1h" || Date.now() - this.lastHistoryAt >= 60000)) this.loadHistory();
      }, 30000);
      this.connectionTimer = setInterval(() => {
        this.clockNow = Date.now();
        if (this.connected && !this.dataFresh && !document.hidden) {
          this.disconnectEvents();
          this.connectEvents();
        }
      }, 2000);
      this.connectEvents();
    }
    };
    // Copy descriptors, not values, so getters stay live.
    for (const part of window.Lavender.parts) Object.defineProperties(component, Object.getOwnPropertyDescriptors(part));
    return component;
  });
});
