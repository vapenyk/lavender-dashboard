import './ui/ui.js';
import { effectiveAccessMode, mountOverview } from './overview.js';
import { mountResources } from './resources.js';
import { mountTelemetry } from './telemetry.js';
import { watchDashboard } from './live.js';

const pages = ['overview', 'resources', 'power', 'sensors'];
const elements = Object.fromEntries(pages.map(page => [page, document.getElementById(page)]));
const main = document.getElementById('dashboard-main');
const dock = document.querySelector('.dashboard-nav--phone');
const links = document.querySelectorAll('.dashboard-nav [data-page]');
const dashboardNames = document.querySelectorAll('[data-dashboard-name]');
const themeButton = document.getElementById('theme-toggle');
const systemTheme = matchMedia('(prefers-color-scheme: dark)');
const labels = { lan: 'LAN', tailscale: 'Tailscale', public: 'Public' };
const themeNames = { system: 'System', light: 'Light', dark: 'Dark' };
const themeNext = { system: 'light', light: 'dark', dark: 'system' };
const themeGlyphs = {
  system: 'M4 5h16v11H4zM8 20h8m-4-4v4',
  light: 'M12 3v2m0 14v2M3 12h2m14 0h2M5.64 5.64l1.42 1.42m9.88 9.88 1.42 1.42m0-12.72-1.42 1.42m-9.88 9.88-1.42 1.42M16 12a4 4 0 1 1-8 0 4 4 0 0 1 8 0Z',
  dark: 'M20 15.5A8.5 8.5 0 0 1 8.5 4 8.5 8.5 0 1 0 20 15.5Z',
};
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
  themeButton.querySelector('path').setAttribute('d', themeGlyphs[mode]);
  const label = `Theme: ${themeNames[mode]}. Switch to ${next}`;
  themeButton.title = label;
  themeButton.setAttribute('aria-label', label);
}

const connection = Object.fromEntries(
  ['status', 'host', 'feed', 'docker', 'cloudflare', 'mode'].map(name => [name, document.getElementById(`connection-${name}`)]),
);
const liveNotice = document.getElementById('live-notice');
const liveAge = document.getElementById('live-age');
const hostNotice = document.getElementById('host-notice');
const positions = new Map();
let activePage;
let pendingFrame = false;
let dockSwipeStart;
let ignoreDockClickUntil = 0;

function setText(element, text) {
  if (element.textContent !== text) element.textContent = text;
}

function render() {
  const state = readFeed();
  const { snapshot, now, lastUpdate, live, hasData } = state;
  const name = snapshot.name || 'Lavender';
  const feedLabel = live ? 'Connected' : hasData ? 'Reconnecting' : 'Connecting';
  const title = activePage[0].toUpperCase() + activePage.slice(1);
  const cloudflare = snapshot.cloudflare === 'connected' && snapshot.cloudflareSource
    ? `Connected · ${snapshot.cloudflareSource}` : statusText(snapshot.cloudflare);
  const theme = preferences.theme === 'system' ? (systemTheme.matches ? 'dark' : 'light') : preferences.theme;

  setText(document.querySelector('title'), `${title} · ${name}`);
  dashboardNames.forEach(element => setText(element, name));
  setText(connection.status, live && snapshot.docker === 'unavailable' ? 'Docker unavailable' : feedLabel);
  connection.status.dataset.tone = live && snapshot.docker !== 'unavailable' ? 'good' : 'warning';
  setText(connection.host, snapshot.hardware?.model || name);
  setText(connection.feed, feedLabel);
  setText(connection.docker, statusText(snapshot.docker));
  setText(connection.cloudflare, cloudflare);
  const mode = hasData ? effectiveAccessMode(snapshot, preferences.accessMode) : preferences.accessMode;
  setText(connection.mode, labels[mode] || 'Auto');

  liveNotice.hidden = !lastUpdate || live;
  if (!liveNotice.hidden) {
    setText(liveAge, `${Math.max(0, Math.floor((now - lastUpdate) / 1000))}s`);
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

function selectPage(page, { focus = false, restore = false } = {}) {
  if (activePage === page) return;
  if (activePage) positions.set(activePage, window.scrollY);
  if (activePage === 'overview') overview.leave();
  if (activePage === 'resources') resources.leave();
  activePage = page;
  for (const [id, element] of Object.entries(elements)) element.hidden = id !== page;
  links.forEach(link => {
    if (link.dataset.page === page) link.setAttribute('aria-current', 'page');
    else link.removeAttribute('aria-current');
  });
  render();
  window.scrollTo(0, restore ? positions.get(page) || 0 : 0);
  if (focus) {
    const heading = elements[page].querySelector('h1, h2') || main;
    heading.tabIndex = -1;
    heading.focus({ preventScroll: true });
  }
}

function navigate(page, focus = true) {
  if (page === activePage) return;
  history.pushState(null, '', `#${page}`);
  selectPage(page, { focus });
}

function routeFromLocation() {
  const route = location.hash.slice(1);
  return pages.includes(route) ? route : 'overview';
}

const resources = mountResources(elements.resources);
const overview = mountOverview(elements.overview, {
  getPreferences: () => preferences,
  setPreference,
  openResource(id) {
    navigate('resources', false);
    resources.open(id);
  },
});
const telemetry = mountTelemetry(elements.power, elements.sensors);
const readFeed = watchDashboard(queueRender);
applyTheme();
selectPage(routeFromLocation());

themeButton.addEventListener('click', () => setPreference('theme', themeNext[preferences.theme]));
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
