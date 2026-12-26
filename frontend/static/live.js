const staleAfter = 15_000;

export function watchDashboard(render) {
  let snapshot = {};
  let hasData = false;
  let source = null;
  let retrySnapshot = null;
  let streamActivity = 0;
  let streamValid = false;
  let lastUpdate = 0;
  let initialFailure = false;

  const eligible = () => !document.hidden && navigator.onLine;

  function read() {
    const now = Date.now();
    return {
      snapshot, hasData, now, lastUpdate,
      live: streamValid && now - streamActivity < staleAfter,
      unavailable: !hasData && (initialFailure || !navigator.onLine),
    };
  }

  async function loadInitialSnapshot() {
    if (hasData || retrySnapshot || !eligible()) return;
    const request = new AbortController();
    retrySnapshot = request;
    try {
      const response = await fetch('/api/snapshot', { signal: request.signal });
      if (!response.ok) throw new Error('Snapshot unavailable');
      const data = await response.json();
      if (!data || typeof data.name !== 'string') throw new Error('Invalid snapshot');
      if (!hasData && !request.signal.aborted) {
        snapshot = data;
        hasData = true;
        initialFailure = false;
        lastUpdate = Date.now();
        render();
      }
    } catch {
      if (!hasData && !request.signal.aborted) {
        initialFailure = true;
        render();
      }
    } finally {
      if (retrySnapshot === request) retrySnapshot = null;
    }
  }

  function close() {
    source?.close();
    source = null;
    streamValid = false;
    retrySnapshot?.abort();
    retrySnapshot = null;
  }

  function connect() {
    if (!eligible() || source) return;
    const events = new EventSource('/api/events?delta=1');
    source = events;
    streamActivity = Date.now();
    let first = true;

    events.onopen = () => {
      first = true;
      streamActivity = Date.now();
    };
    events.onmessage = ({ data }) => {
      if (source !== events) return;
      let update;
      try {
        update = JSON.parse(data);
        if (!update || typeof update !== 'object' || Array.isArray(update) ||
            (first && typeof update.name !== 'string')) throw new Error('Invalid dashboard update');
      } catch {
        // Do not apply later deltas to a state with a missing update.
        close();
        loadInitialSnapshot();
        render();
        return;
      }
      snapshot = first ? update : { ...snapshot, ...update };
      first = false;
      hasData = true;
      initialFailure = false;
      streamValid = true;
      lastUpdate = streamActivity = Date.now();
      retrySnapshot?.abort();
      render();
    };
    events.onerror = () => {
      if (source !== events) return;
      streamValid = false;
      loadInitialSnapshot();
      render();
    };
  }

  function syncConnection() {
    if (eligible()) connect();
    else close();
    render();
  }

  document.addEventListener('visibilitychange', syncConnection);
  window.addEventListener('online', syncConnection);
  window.addEventListener('offline', syncConnection);
  window.addEventListener('pagehide', close);
  window.addEventListener('pageshow', syncConnection);
  window.setInterval(() => {
    if (!eligible()) return;
    if (source && Date.now() - streamActivity >= staleAfter) {
      if (!hasData) initialFailure = true;
      close();
    } else if (source?.readyState === EventSource.CLOSED) {
      source.close();
      source = null;
    }
    connect();
    render();
  }, 2_000);
  connect();
  return {
    read,
    retry() {
      close();
      initialFailure = false;
      connect();
      loadInitialSnapshot();
      render();
    },
  };
}
