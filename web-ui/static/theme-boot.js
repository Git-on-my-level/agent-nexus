// Runs before first paint (blocking <script> in app.html) so a reload never
// flashes the wrong theme. Mirrors resolveTheme() in
// src/lib/stores/theme.svelte.js: a saved choice wins, else the OS preference.
(function () {
  var theme = "light";
  try {
    var saved = localStorage.getItem("anx.theme");
    if (saved === "light" || saved === "dark") theme = saved;
    else if (matchMedia("(prefers-color-scheme: dark)").matches) theme = "dark";
  } catch {
    try {
      if (matchMedia("(prefers-color-scheme: dark)").matches) theme = "dark";
    } catch {
      /* keep light */
    }
  }
  document.documentElement.dataset.theme = theme;
})();
