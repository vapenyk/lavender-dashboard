(() => {
  const { clearHistoryCharts } = window.Lavender;
  window.Lavender.parts.push({
    connectEvents() {
      if (document.hidden || this.eventSource || navigator.onLine === false) return;
      const source = new EventSource("/api/events?delta=1");
      this.eventSource = source;
      source.onmessage = event => {
        try {
          this.acceptSnapshot(JSON.parse(event.data));
          if (this.selectedID && !this.resourceRows.some(row => row.id === this.selectedID)) this.closeResource("", true);
          this.lastSnapshotAt = this.clockNow = Date.now();
          this.connected = true;
        } catch (error) { console.warn("Invalid dashboard snapshot", error); }
      };
      source.onerror = () => {
        this.connected = false;
        if (!this.lastSnapshotAt) fetch("/api/snapshot", {cache: "no-store"})
          .then(response => response.ok ? response.json() : null)
          .then(data => {
            if (data && !this.lastSnapshotAt) {
              this.acceptSnapshot(data);
              this.lastSnapshotAt = this.clockNow = Date.now();
            }
          })
          .catch(() => {});
      };
    },
    disconnectEvents() {
      this.eventSource?.close();
      this.eventSource = null;
      this.connected = false;
    },
    visibilityChanged() {
      if (document.hidden) {
        this.disconnectEvents();
        this.historyAbort?.abort();
      } else {
        this.connectEvents();
        if (this.selectedID && this.page === "resources") this.loadHistory();
      }
    },
    connectionChanged() {
      if (navigator.onLine) this.connectEvents();
      else this.disconnectEvents();
    },
    destroy() {
      this.disconnectEvents();
      clearInterval(this.connectionTimer);
      clearTimeout(this.overviewMetricTimer);
      this.historyAbort?.abort();
      this.resourceWidthObserver?.disconnect();
      clearInterval(this.historyTimer);
      clearTimeout(this.historyCloseTimer);
      this.endAppPress();
      clearHistoryCharts();
    },
    acceptSnapshot(data) {
      Object.assign(this.snapshot, data);
      if (data.name) document.title = this.pageTitle + " · " + data.name;
      if (!data.resources) return;
      const present = new Set(data.resources.map(row => row.id));
      const current = this.resourceOrder.filter(id => present.has(id));
      const known = new Set(current);
      const added = data.resources.some(row => !known.has(row.id)) ? this.sortedResources().filter(row => !known.has(row.id)).map(row => row.id) : [];
      const order = [...current, ...added];
      if (order.length !== this.resourceOrder.length || order.some((id, index) => id !== this.resourceOrder[index])) {
        this.resourceOrder = order;
      }
    },
    get dockerError() { return this.snapshot.docker === "unavailable"; },
    get dataFresh() { return this.connected && this.clockNow - this.lastSnapshotAt < 15000; },
    get connectionClass() { return this.dataFresh && this.snapshot.docker === "connected" ? "online" : "offline"; },
    get connectionLabel() { return !this.dataFresh ? this.lastSnapshotAt ? "Reconnecting" : "Connecting" : this.dockerError ? "Docker unavailable" : this.snapshot.docker === "connected" ? "Connected" : "Connecting"; },
    get staleData() { return this.lastSnapshotAt > 0 && !this.dataFresh; },
    get hostStale() { return this.dataFresh && this.snapshot.hostUpdatedAt && Date.parse(this.snapshot.hostUpdatedAt) < this.clockNow - 15000; },
    get dataAge() { return Math.max(0, Math.floor((this.clockNow - this.lastSnapshotAt) / 1000)) + "s ago"; },
    get dockerDot() { return this.dataFresh && this.snapshot.docker === "connected" ? "online" : "offline"; },
    get cloudflareLabel() { return this.snapshot.cloudflareSource && this.snapshot.cloudflare === "connected" ? "connected · " + this.snapshot.cloudflareSource : this.snapshot.cloudflare; },
    get cloudflareDot() { return this.dataFresh && this.snapshot.cloudflare === "connected" ? "online" : this.snapshot.cloudflare === "unavailable" || !this.dataFresh ? "offline" : ""; }
  });
})();
