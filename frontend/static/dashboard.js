import './ui/ui.js';
import { effectiveAccessMode, mountOverview } from './overview.js';
import { mountResources } from './resources.js';
import { mountTelemetry } from './telemetry.js';
import { watchDashboard } from './live.js';

const pages = ['overview', 'resources', 'power', 'sensors'];
const elements = Object.fromEntries(pages.map(page => [page, document.getElementById(page)]));
const main = document.getElementById('dashboard-main');
const dock = document.querySelector('.dashboard-nav--phone');
const header = document.querySelector('.dashboard-header');
const links = document.querySelectorAll('.dashboard-nav [data-page]');
const dashboardNames = document.querySelectorAll('[data-dashboard-name]');
const themeButton = document.getElementById('theme-toggle');
const themeIcon = themeButton.querySelector('use');
const connectionToggle = document.getElementById('connection-toggle');
const connectionDetails = document.getElementById('connection-details');
const systemTheme = matchMedia('(prefers-color-scheme: dark)');
const labels = { lan: 'LAN', tailscale: 'Tailscale', public: 'Public' };
const themeNames = { system: 'System', light: 'Light', dark: 'Dark' };
const themeNext = { system: 'light', light: 'dark', dark: 'system' };
const preferenceKeys = {
  accessMode: 'lavender-mode',
  appScope: 'lavender-app-scope',
  manager: 'lavender-manager',
  theme: 'lavender-theme',
};
const preferenceValues = {
  accessMode: ['auto', 'lan', 'tailscale', 'public'],
  appScope: ['apps', 'all'],
  theme: ['system', 'light', 'dark'],
};

function getStored(name, fallback) {
  try {
    const value = localStorage.getItem(preferenceKeys[name]);
    if (value === null || (preferenceValues[name] && !preferenceValues[name].includes(value))) return fallback;
    return value;
  } catch {
    return fallback;
  }
}

const preferences = {
  accessMode: getStored('accessMode', 'auto'),
  appScope: getStored('appScope', 'apps'),
  manager: getStored('manager', ''),
  theme: getStored('theme', 'system'),
};

function setPreference(name, value) {
  if (!Object.hasOwn(preferenceKeys, name) || typeof value !== 'string' ||
      (preferenceValues[name] && !preferenceValues[name].includes(value))) return;
  preferences[name] = value;
  try {
    localStorage.setItem(preferenceKeys[name], value);
  } catch {
    // The preference still applies for this visit.
  }
  if (name === 'theme') applyTheme();
  queueRender();
}

function applyTheme() {
  const mode = preferences.theme;
  const next = themeNames[themeNext[mode]];
  if (mode === 'system') delete document.documentElement.dataset.theme;
  else document.documentElement.dataset.theme = mode;
  themeIcon.setAttribute('href', `/ui/icons.svg#theme-${mode}`);
  const label = `Theme: ${themeNames[mode]}. Switch to ${next}`;
  themeButton.title = label;
  themeButton.setAttribute('aria-label', label);
}

const connection = Object.fromEntries(
  ['status', 'host', 'feed', 'docker', 'cloudflare', 'mode'].map(name => [name, document.getElementById(`connection-${name}`)]),
);
const liveNotice = document.getElementById('live-notice');
const liveMessage = document.getElementById('live-message');
const retryConnection = document.getElementById('retry-connection');
const connectionAnnouncement = document.getElementById('connection-announcement');
const dockerHelp = document.getElementById('docker-help');
const hostNotice = document.getElementById('host-notice');
const positions = new Map();
let activePage;
let pendingFrame = false;
let dockSwipeStart;
let ignoreDockClickUntil = 0;

function setText(element, text) {
  if (element.textContent !== text) element.textContent = text;
}

function positionConnectionDetails() {
  if (!connectionDetails.matches(':popover-open')) return;

  const gap = 8;
  const viewport = window.visualViewport;
  const left = viewport?.offsetLeft ?? 0;
  const top = viewport?.offsetTop ?? 0;
  const width = viewport?.width ?? document.documentElement.clientWidth;
  const height = viewport?.height ?? document.documentElement.clientHeight;
  const trigger = connectionToggle.getBoundingClientRect();
  connectionDetails.style.maxWidth = `${Math.max(0, width - 2 * gap)}px`;
  const panelWidth = connectionDetails.offsetWidth;
  const fullHeight = connectionDetails.scrollHeight + connectionDetails.offsetHeight - connectionDetails.clientHeight;
  const below = Math.max(0, top + height - trigger.bottom - 2 * gap);
  const above = Math.max(0, trigger.top - top - 2 * gap);
  const placeAbove = fullHeight > below && above > below;
  const maxHeight = Math.max(0, Math.min(placeAbove ? above : below, height - 2 * gap));
  const panelHeight = Math.min(fullHeight, maxHeight);
  const edge = getComputedStyle(connectionToggle).direction === 'rtl' ? trigger.left : trigger.right - panelWidth;
  const x = Math.max(left + gap, Math.min(edge, left + width - gap - panelWidth));
  const anchorY = placeAbove ? trigger.top - gap - panelHeight : trigger.bottom + gap;
  const y = Math.max(top + gap, Math.min(anchorY, top + height - gap - panelHeight));
  connectionDetails.style.inset = `${y}px auto auto ${x}px`;
  connectionDetails.style.maxHeight = `${maxHeight}px`;
  connectionDetails.style.transformOrigin = `${(trigger.left + trigger.right) / 2 - x}px ${placeAbove ? 'bottom' : 'top'}`;
  connectionDetails.dataset.side = placeAbove ? 'above' : 'below';
}

function render() {
  const state = feed.read();
  const { snapshot, now, lastUpdate, live, hasData, unavailable } = state;
  const name = snapshot.name || 'Lavender';
  const feedLabel = live ? 'Connected' : hasData ? 'Reconnecting' : unavailable ? 'Unavailable' : 'Connecting';
  const title = activePage[0].toUpperCase() + activePage.slice(1);
  const cloudflare = snapshot.cloudflare === 'connected' && snapshot.cloudflareSource
    ? `Connected · ${snapshot.cloudflareSource}` : statusText(snapshot.cloudflare);
  const theme = preferences.theme === 'system' ? (systemTheme.matches ? 'dark' : 'light') : preferences.theme;

  setText(document.querySelector('title'), `${title} · ${name}`);
  dashboardNames.forEach(element => setText(element, name));
  const status = live && snapshot.docker === 'unavailable' ? 'Docker unavailable' : feedLabel;
  setText(connection.status, status);
  setText(connectionAnnouncement, status === 'Connecting' ? '' : status);
  connection.status.dataset.tone = live && snapshot.docker !== 'unavailable' ? 'good' : 'warning';
  setText(connection.host, snapshot.hardware?.model || name);
  setText(connection.feed, feedLabel);
  setText(connection.docker, statusText(snapshot.docker));
  dockerHelp.hidden = snapshot.docker !== 'unavailable';
  setText(connection.cloudflare, cloudflare);
  const mode = hasData ? effectiveAccessMode(snapshot, preferences.accessMode) : preferences.accessMode;
  setText(connection.mode, labels[mode] || 'Auto');

  liveNotice.hidden = live || (!lastUpdate && !unavailable);
  retryConnection.disabled = !navigator.onLine;
  if (!liveNotice.hidden) {
    const age = Math.max(0, Math.floor((now - lastUpdate) / 1000));
    setText(liveMessage, lastUpdate ? `Connection interrupted. Last update ${age}s ago.` :
      navigator.onLine ? 'Unable to connect to Lavender. Check that the dashboard is running, then retry.' :
        'You are offline. Reconnect to your network to load the dashboard.');
  }
  const lastHostUpdate = Date.parse(snapshot.hostUpdatedAt);
  hostNotice.hidden = !live || !Number.isFinite(lastHostUpdate) || lastHostUpdate <= 0 || now - lastHostUpdate < 15_000;
  const viewState = { hasData, live, now, theme, active: true };
  if (activePage === 'overview') overview.render(snapshot, viewState);
  else if (activePage === 'resources') resources.render(snapshot, viewState);
  else telemetry.render(snapshot, viewState);
}

function statusText(value) {
  if (!value) return '—';
  return value[0].toUpperCase() + value.slice(1);
}

function queueRender() {
  if (pendingFrame) return;
  pendingFrame = true;
  requestAnimationFrame(() => {
    pendingFrame = false;
    render();
  });
}

function selectPage(page, { focus = false, restore = false, returnTo } = {}) {
  if (activePage === page) return;
  if (activePage) {
    const previousFocus = returnTo || document.activeElement;
    positions.set(activePage, {
      scroll: window.scrollY,
      focus: elements[activePage].contains(previousFocus) ? previousFocus : null,
    });
  }
  if (activePage === 'overview') overview.leave();
  if (activePage === 'resources') resources.leave();
  activePage = page;
  for (const [id, element] of Object.entries(elements)) element.hidden = id !== page;
  links.forEach(link => {
    if (link.dataset.page === page) link.setAttribute('aria-current', 'page');
    else link.removeAttribute('aria-current');
  });
  render();
  const saved = restore ? positions.get(page) : null;
  window.scrollTo(0, saved?.scroll || 0);
  if (focus || restore) {
    const heading = elements[page].querySelector('h1, h2') || main;
    heading.tabIndex = -1;
    const target = saved?.focus?.isConnected && saved.focus.getClientRects().length ? saved.focus : heading;
    target.focus({ preventScroll: true });
  }
}

function navigate(page, { focus = true, returnTo } = {}) {
  if (page === activePage) return;
  history.pushState(null, '', `#${page}`);
  selectPage(page, { focus, returnTo });
}

function routeFromLocation() {
  const route = location.hash.slice(1);
  return pages.includes(route) ? route : 'overview';
}

const resources = mountResources(elements.resources);
const overview = mountOverview(elements.overview, {
  getPreferences: () => preferences,
  setPreference,
  openResource(id, returnTo) {
    navigate('resources', { focus: false, returnTo });
    resources.open(id);
  },
});
const telemetry = mountTelemetry(elements.power, elements.sensors);
const feed = watchDashboard(queueRender);
applyTheme();
selectPage(routeFromLocation());

themeButton.addEventListener('click', () => setPreference('theme', themeNext[preferences.theme]));
retryConnection.addEventListener('click', () => {
  connectionToggle.focus({ preventScroll: true });
  feed.retry();
});
connectionDetails.addEventListener('toggle', positionConnectionDetails);
connectionDetails.addEventListener('focus', positionConnectionDetails);
window.addEventListener('resize', positionConnectionDetails);
window.addEventListener('scroll', positionConnectionDetails, { passive: true });
window.visualViewport?.addEventListener('resize', positionConnectionDetails);
window.visualViewport?.addEventListener('scroll', positionConnectionDetails);
document.addEventListener('focusin', event => {
  if (event.target !== connectionToggle && !connectionDetails.contains(event.target) && connectionDetails.matches(':popover-open')) {
    connectionDetails.hidePopover();
  }
});
connectionDetails.addEventListener('keydown', event => {
  if (event.key !== 'Tab') return;
  requestAnimationFrame(() => {
    if (!connectionDetails.contains(document.activeElement) && connectionDetails.matches(':popover-open')) {
      connectionDetails.hidePopover();
    }
  });
});
systemTheme.addEventListener('change', queueRender);
history.scrollRestoration = 'manual';
const restoreRoute = () => selectPage(routeFromLocation(), { restore: true });
window.addEventListener('hashchange', restoreRoute);
window.addEventListener('popstate', restoreRoute);

document.querySelector('.dashboard-skip').addEventListener('click', event => {
  event.preventDefault();
  main.focus();
});

document.addEventListener('click', event => {
  if (event.defaultPrevented || event.button !== 0 || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
  const link = event.target.closest('a[href^="#"]');
  const page = link?.getAttribute('href').slice(1);
  if (!pages.includes(page)) return;
  event.preventDefault();
  if (dock.contains(link) && event.detail && event.pointerType !== 'mouse' &&
      Date.now() < ignoreDockClickUntil) return;
  navigate(page);
});

dock.addEventListener('touchstart', event => {
  ignoreDockClickUntil = 0;
  dockSwipeStart = event.touches.length === 1 ? event.touches[0] : null;
}, { passive: true });

const chromeSize = new ResizeObserver(entries => {
  for (const { target } of entries) {
    const property = target === dock ? '--dashboard-dock-height' : '--dashboard-chrome-height';
    if (target === dock || target === header) {
      document.documentElement.style.setProperty(property, `${target.offsetHeight}px`);
    }
  }
  positionConnectionDetails();
});
chromeSize.observe(dock);
chromeSize.observe(header);
chromeSize.observe(connectionToggle);
chromeSize.observe(connectionDetails);
dock.addEventListener('touchcancel', () => { dockSwipeStart = null; }, { passive: true });
dock.addEventListener('touchend', event => {
  const start = dockSwipeStart;
  dockSwipeStart = null;
  if (!start || event.touches.length || event.changedTouches.length !== 1) return;
  const end = event.changedTouches[0];
  const dx = end.clientX - start.clientX;
  if (Math.abs(dx) < 60 || Math.abs(dx) < Math.abs(end.clientY - start.clientY) * 1.5) return;
  const page = pages[pages.indexOf(activePage) + (dx < 0 ? 1 : -1)];
  if (!page) return;
  ignoreDockClickUntil = Date.now() + 350;
  navigate(page);
}, { passive: true });
