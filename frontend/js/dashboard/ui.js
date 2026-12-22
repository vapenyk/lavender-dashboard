(() => {
  const { storage } = window.Lavender;
  const pages = ["overview", "resources", "power", "sensors"];
  window.Lavender.parts.push({
    layoutChanged() {
      this.mobileLayout = matchMedia("(max-width: 800px)").matches;
    },
    trackDockScroll() {
      if (!matchMedia("(max-width: 800px)").matches) return;
      const position = Math.max(0, window.scrollY);
      const delta = position - this.dockScroll;
      this.dockScroll = position;
      if (!position || Math.sign(delta) !== Math.sign(this.dockScrollDelta)) this.dockScrollDelta = 0;
      this.dockScrollDelta += delta;
      if (position < 70 || this.dockScrollDelta < -18) {
        this.dockHidden = false;
        this.dockScrollDelta = 0;
      } else if (this.dockScrollDelta > 28) {
        this.dockHidden = true;
        this.dockScrollDelta = 0;
      }
    },
    initializeSelect(element, value) {
      const apply = () => { if (element.value !== value) element.value = value; };
      if (element.dataset.selectInitialized) apply();
      else {
        element.querySelector('input[type="hidden"]').value = value;
        element.addEventListener("basecoat:initialized", apply, { once: true });
      }
    },
    updateSelect(model, event) {
      if (["mode", "sortBy", "historyRange"].includes(model) && typeof event.detail?.value === "string") {
        this[model] = event.detail.value;
      }
    },
    applyTheme() {
      const systemDark = matchMedia("(prefers-color-scheme: dark)").matches;
      this.theme = this.themeMode === "system" ? (systemDark ? "dark" : "light") : this.themeMode;
      document.documentElement.dataset.theme = this.theme;
      window.basecoat.theme.set(this.theme);
    },
    cycleTheme() {
      const modes = ["system", "light", "dark"];
      this.themeMode = modes[(modes.indexOf(this.themeMode) + 1) % modes.length];
      storage.set("lavender-theme", this.themeMode);
      this.applyTheme();
    },
    get themeLabel() { return "Theme: " + this.themeMode; },
    toggleSidebar() {
      const sidebar = document.getElementById("dashboard-sidebar");
      if (!sidebar.toggle) return;
      sidebar.toggle();
      storage.set("lavender-sidebar", sidebar.getAttribute("aria-hidden") === "true" ? "closed" : "open");
    },
    navigate(page) {
      if (!pages.includes(page) || this.page === page) return;
      if (this.page === "resources") {
        this.closeResource("", true);
        this.resourceWidthObserver?.disconnect();
      }
      this.page = page;
      document.title = this.pageTitle + " · " + this.snapshot.name;
      this.dockHidden = false;
      this.dockScrollDelta = 0;
      if (window.location.hash !== "#" + page) window.location.hash = page;
      document.querySelector(".page-content")?.scrollTo(0, 0);
      window.scrollTo(0, 0);
    },
    navigateFromHash() {
      const page = window.location.hash.slice(1);
      this.navigate(pages.includes(page) ? page : "overview");
    },
    showOverview() { if (Date.now() > this.suppressNavClick) this.navigate("overview"); },
    showPower() { if (Date.now() > this.suppressNavClick) this.navigate("power"); },
    beginSwipe(event) {
      this.swipeStart = null;
      if (!matchMedia("(max-width: 800px)").matches || event.touches.length !== 1) return;
      const dock = event.currentTarget.classList.contains("mobile-dock");
      if (!dock && event.target.closest("a, button, input, select, summary, .resource-summary, .chart, dialog, [data-popover]")) return;
      const touch = event.touches[0];
      if (touch.clientX < 24 || touch.clientX > innerWidth - 24) return;
      this.swipeStart = { x: touch.clientX, y: touch.clientY };
    },
    cancelSwipe() { this.swipeStart = null; },
    finishSwipe(event) {
      const start = this.swipeStart;
      this.cancelSwipe();
      if (!start || event.changedTouches.length !== 1) return;
      const touch = event.changedTouches[0];
      const dx = touch.clientX - start.x;
      const dy = touch.clientY - start.y;
      if (Math.abs(dx) < 65 || Math.abs(dx) < Math.abs(dy) * 1.5) return;
      const index = pages.indexOf(this.page) + (dx < 0 ? 1 : -1);
      if (!pages[index]) return;
      this.suppressNavClick = Date.now() + 350;
      this.navigate(pages[index]);
    },
    get pageTitle() { return this.page[0].toUpperCase() + this.page.slice(1); },
    get onOverview() { return this.page === "overview"; },
    get onPower() { return this.page === "power"; }
  });
})();
