(() => {
  const { storage, distinctNames, detectMode, viewApp, managerView, fallbackIcon } = window.Lavender;
  window.Lavender.parts.push({
    fallbackIcon(event) {
      fallbackIcon(event);
    },
    rememberManager(id) {
      if (!id) return;
      this.lastManager = id;
      storage.set("lavender-manager", id);
    },
    rememberPrimaryManager() { this.rememberManager(this.primaryManager?.id); },
    chooseManager(id) { this.rememberManager(id); },
    beginAppPress(id, event) {
      this.endAppPress();
      this.appLongPressed = false;
      if (event.pointerType !== "touch" || !event.isPrimary) return;
      this.appPress = { id, x: event.clientX, y: event.clientY };
      this.appPressTimer = setTimeout(() => {
        this.appLongPressed = true;
      }, 500);
    },
    moveAppPress(event) {
      if (this.appPress && Math.hypot(event.clientX - this.appPress.x, event.clientY - this.appPress.y) > 12) {
        this.cancelAppPress();
      }
    },
    finishAppPress() {
      const id = this.appPress?.id;
      const held = this.appLongPressed;
      this.endAppPress();
      if (id && held) setTimeout(() => this.showAppDetails(id), 80);
    },
    cancelAppPress() {
      if (this.appPress) this.appLongPressed = false;
      this.endAppPress();
    },
    appContext(id) {
      if (this.appPress) this.appLongPressed = true;
      else this.showAppDetails(id);
    },
    endAppPress() {
      clearTimeout(this.appPressTimer);
      this.appPressTimer = null;
      this.appPress = null;
    },
    activateApp(id) {
      if (this.$refs.appDialog.open || this.appLongPressed) {
        this.appLongPressed = false;
        return;
      }
      const item = this.snapshot.apps.find(app => app.id === id);
      if (!item) return;
      const app = viewApp(item, this.snapshot, this.mode, this.theme);
      if (app.hasLink) {
        window.open(app.href, "_blank", "noopener,noreferrer");
      } else {
        this.showAppDetails(id);
      }
    },
    showAppDetails(id) {
      this.appDetailID = id;
      const dialog = this.$refs.appDialog;
      if (!dialog.open) dialog.showModal();
    },
    closeAppDetails() { this.$refs.appDialog.close(); },
    appDialogClosed() {
      if (!this.$refs.appDialog.open) this.appDetailID = "";
    },
    acceptDialogInteraction() { this.appLongPressed = false; },
    guardDialogClick(event) {
      if (!this.appLongPressed) return;
      event.preventDefault();
      event.stopImmediatePropagation();
    },
    openSelectedResource() {
      const id = this.appDetailID;
      this.closeAppDetails();
      if (id) this.openResource(id);
    },
    get selectedApp() {
      const app = distinctNames(this.snapshot.apps).find(item => item.id === this.appDetailID);
      return app ? viewApp(app, this.snapshot, this.mode, this.theme) : { links: [] };
    },
    get allApps() {
      return distinctNames(this.snapshot.apps).map(app => viewApp(app, this.snapshot, this.mode, this.theme));
    },
    get visibleApps() {
      const term = this.query.trim().toLowerCase();
      return this.allApps.filter(app => (this.appScope === "all" || term || app.hasEndpoint) &&
        [app.name, app.project, app.service, app.image, app.containerName].join(" ").toLowerCase().includes(term));
    },
    get accessLabel() {
      return ({lan: "LAN", tailscale: "Tailscale", public: "Public"})[this.mode === "auto" ? detectMode(this.snapshot) : this.mode];
    },
    get managers() {
      const rows = (this.snapshot.managers || [])
        .map(app => managerView(app, this.snapshot, this.mode))
        .filter(Boolean);
      return rows.sort((a, b) => (a.id === this.lastManager ? -1 : b.id === this.lastManager ? 1 : a.name.localeCompare(b.name)));
    },
    get primaryManager() { return this.managers[0] || null; },
    get hasOneManager() { return this.managers.length === 1; },
    get hasMultipleManagers() { return this.managers.length > 1; },
    get primaryManagerHref() { return this.primaryManager?.href || ""; },
    get primaryManagerLabel() { const m = this.primaryManager; return m ? "Manage · " + m.name + (m.fallback ? " (" + this.accessName(m.mode) + ")" : "") : ""; },
    accessName(mode) { return ({lan: "LAN", tailscale: "Tailscale", public: "Public"})[mode] || mode; },
    get empty() { return this.visibleApps.length === 0; },
    get emptyTitle() { return this.query ? "No matching applications" : this.snapshot.docker === "connecting" ? "Discovering applications" : "No applications found"; },
    get emptyDescription() {
      if (this.query) return "Try a different search.";
      if (this.appScope === "apps" && this.snapshot.apps.length) return "Choose All services to include internal containers.";
      return this.query ? "Try a different search." : "Applications will appear here automatically.";
    }
  });
})();
