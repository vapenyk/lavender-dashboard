import "./ui.js";

const theme = document.getElementById("theme");
const tabs = document.getElementById("demo-tabs");
const feedback = document.getElementById("tab-feedback");

theme.addEventListener("change", () => {
  if (theme.value) document.documentElement.dataset.theme = theme.value;
  else delete document.documentElement.dataset.theme;
});

document.getElementById("show-settings").addEventListener("click", () => {
  tabs.select("settings", { focus: true });
});

tabs.addEventListener("ui-tab-change", ({ detail }) => {
  feedback.textContent = `Showing ${detail.value}`;
});

for (const trigger of document.querySelectorAll("[data-open]")) {
  trigger.addEventListener("click", () => {
    document.getElementById(trigger.dataset.open).show(trigger);
  });
}
