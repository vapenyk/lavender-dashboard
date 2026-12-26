try {
  const theme = localStorage.getItem('lavender-theme');
  if (theme === 'dark' || theme === 'light') document.documentElement.dataset.theme = theme;
} catch {
  // The stylesheet can still follow the device preference without storage.
}
