let nextId = 0;
const enabledTab = "button[data-tab]:not(:disabled, [aria-disabled='true'])";

function ensureId(element, kind) {
  if (element.id) return element.id;

  let id;
  do {
    id = `ui-${kind}-${++nextId}`;
  } while (element.ownerDocument.getElementById(id));

  element.id = id;
  return id;
}

export class UiTabs extends HTMLElement {
  #value = null;
  #fallbackList;
  #observer = new MutationObserver(() => this.#update());

  constructor() {
    super();
    this.addEventListener("click", this.#onClick);
    this.addEventListener("keydown", this.#onKeydown);
  }

  connectedCallback() {
    this.#update();
    this.#observer.observe(this, {
      subtree: true,
      childList: true,
      attributes: true,
      attributeFilter: ["data-tab", "data-panel", "data-tab-list", "disabled", "aria-disabled"],
    });
  }

  disconnectedCallback() {
    this.#observer.disconnect();
  }

  select(value, { focus = false } = {}) {
    return this.#update({ value: String(value), focus });
  }

  #owned(selector) {
    return [...this.querySelectorAll(selector)].filter(
      (element) => element.closest("ui-tabs") === this,
    );
  }

  #tabList(tabs) {
    const list = this.#owned("[data-tab-list]")[0];
    if (list) {
      this.#fallbackList?.remove();
      return list;
    }

    // Direct-child buttons still need a tablist, without moving any light DOM.
    if (!this.#fallbackList) {
      this.#fallbackList = this.ownerDocument.createElement("div");
      this.#fallbackList.className = "ui-sr-only";
    }
    if (!this.contains(this.#fallbackList)) this.prepend(this.#fallbackList);
    this.#fallbackList.setAttribute("aria-owns", tabs.map((tab) => tab.id).join(" "));

    const labelId = this.getAttribute("aria-labelledby");
    if (labelId) this.#fallbackList.setAttribute("aria-labelledby", labelId);
    else this.#fallbackList.removeAttribute("aria-labelledby");
    this.#fallbackList.setAttribute("aria-label", this.getAttribute("aria-label") || "Tabs");

    return this.#fallbackList;
  }

  #update(request) {
    const tabs = this.#owned("button[data-tab]");
    const panels = this.#owned("[data-panel]");
    const available = tabs.filter((tab) => tab.matches(enabledTab));
    const initial = this.getAttribute("selected")
      ?? tabs.find((tab) => tab.hasAttribute("selected"))?.dataset.tab;
    const preferred = request?.value ?? this.#value ?? initial;
    const matching = available.find((tab) => tab.dataset.tab === preferred);
    if (request && !matching) return false;

    const active = matching ?? available[0];
    const previousValue = this.#value;
    if (active) this.#value = active.dataset.tab;

    const tabsByValue = new Map(tabs.map((tab) => [tab.dataset.tab, tab]));
    const panelsByValue = new Map(panels.map((panel) => [panel.dataset.panel, panel]));

    for (const tab of tabs) {
      ensureId(tab, "tab");
      if (!tab.hasAttribute("type")) tab.type = "button";
      tab.setAttribute("role", "tab");
      tab.setAttribute("aria-selected", String(tab === active));
      tab.tabIndex = tab === active ? 0 : -1;

      const panel = panelsByValue.get(tab.dataset.tab);
      if (panel) tab.setAttribute("aria-controls", ensureId(panel, "panel"));
      else tab.removeAttribute("aria-controls");
    }

    if (tabs.length) this.#tabList(tabs).setAttribute("role", "tablist");
    else this.#fallbackList?.remove();

    for (const panel of panels) {
      panel.setAttribute("role", "tabpanel");
      if (!panel.hasAttribute("tabindex")) panel.tabIndex = 0;
      panel.hidden = !active || panel.dataset.panel !== active.dataset.tab;

      const tab = tabsByValue.get(panel.dataset.panel);
      if (tab) panel.setAttribute("aria-labelledby", tab.id);
      else panel.removeAttribute("aria-labelledby");
    }

    if (request?.focus) active.focus();
    if (request && previousValue !== this.#value) {
      this.dispatchEvent(new CustomEvent("ui-tab-change", {
        bubbles: true,
        detail: { value: this.#value },
      }));
    }
    return Boolean(active);
  }

  #eventTab(event) {
    const tab = event.target instanceof Element
      ? event.target.closest("button[data-tab]")
      : null;
    return tab?.closest("ui-tabs") === this ? tab : null;
  }

  #onClick(event) {
    const tab = this.#eventTab(event);
    if (!tab || event.defaultPrevented) return;
    if (!tab.matches(enabledTab)) {
      event.preventDefault();
      return;
    }
    this.select(tab.dataset.tab, { focus: true });
  }

  #onKeydown(event) {
    const tab = this.#eventTab(event);
    if (!tab || event.defaultPrevented || event.altKey || event.ctrlKey || event.metaKey) return;

    const tabs = this.#owned(enabledTab);
    const index = tabs.indexOf(tab);
    if (index === -1) return;

    const vertical = tab.closest("[data-tab-list]")?.getAttribute("aria-orientation") === "vertical";
    const rtl = !vertical && getComputedStyle(tab).direction === "rtl";
    const nextKey = vertical ? "ArrowDown" : rtl ? "ArrowLeft" : "ArrowRight";
    const previousKey = vertical ? "ArrowUp" : rtl ? "ArrowRight" : "ArrowLeft";

    let next;
    if (event.key === "Home") next = tabs[0];
    else if (event.key === "End") next = tabs.at(-1);
    else if (event.key === nextKey) next = tabs[(index + 1) % tabs.length];
    else if (event.key === previousKey) next = tabs[(index - 1 + tabs.length) % tabs.length];
    else return;

    event.preventDefault();
    this.select(next.dataset.tab, { focus: true });
  }
}

export class UiDialog extends HTMLElement {
  #invoker;
  #backdropPress = false;

  constructor() {
    super();
    this.addEventListener("click", this.#onClick);
    this.addEventListener("pointerdown", this.#onPointerDown);
    this.addEventListener("pointercancel", () => { this.#backdropPress = false; });
    this.addEventListener("close", this.#onClose, { capture: true });
  }

  get #dialog() {
    return this.querySelector(":scope > dialog");
  }

  show(invoker = this.ownerDocument.activeElement) {
    const dialog = this.#dialog;
    if (!dialog || !this.isConnected || dialog.open) return;

    this.#invoker = invoker;
    this.#backdropPress = false;
    dialog.showModal();
  }

  close() {
    this.#dialog?.close();
  }

  #isBackdrop(event, dialog) {
    if (event.target !== dialog) return false;

    const { top, right, bottom, left } = dialog.getBoundingClientRect();
    return event.clientX < left || event.clientX >= right
      || event.clientY < top || event.clientY >= bottom;
  }

  #onPointerDown(event) {
    const dialog = this.#dialog;
    this.#backdropPress = dialog?.open && event.button === 0 && this.#isBackdrop(event, dialog);
  }

  #onClick(event) {
    const backdropPress = this.#backdropPress;
    this.#backdropPress = false;
    const dialog = this.#dialog;
    if (!dialog?.open || event.defaultPrevented || !(event.target instanceof Element)) return;

    const control = event.target.closest("[data-close]");
    if (control && dialog.contains(control) && control.closest("ui-dialog") === this) {
      event.preventDefault();
      this.close();
    } else if (backdropPress && this.#isBackdrop(event, dialog)) {
      this.close();
    }
  }

  #onClose(event) {
    const dialog = this.#dialog;
    if (event.target !== dialog || dialog.open) return;

    const invoker = this.#invoker;
    this.#invoker = undefined;
    if (invoker?.isConnected && typeof invoker.focus === "function") invoker.focus();
  }
}

if (!customElements.get("ui-tabs")) customElements.define("ui-tabs", UiTabs);
if (!customElements.get("ui-dialog")) customElements.define("ui-dialog", UiDialog);
