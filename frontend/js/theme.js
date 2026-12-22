(() => {
  let mode = "system";
  try { mode = localStorage.getItem("lavender-theme") || mode; } catch {}
  const theme = mode === "system" ? (matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light") : mode;
  document.documentElement.classList.toggle("dark", theme === "dark");
  document.documentElement.dataset.theme = theme;
})();
