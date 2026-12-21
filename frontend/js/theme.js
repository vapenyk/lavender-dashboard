(() => {
  let theme = "dark";
  try { theme = localStorage.getItem("lavender-theme") || theme; } catch {}
  document.documentElement.classList.toggle("dark", theme === "dark");
  document.documentElement.dataset.theme = theme;
})();
