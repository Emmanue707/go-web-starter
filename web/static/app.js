(function () {
  var root = document.documentElement;
  var btn = document.getElementById("theme-toggle");
  if (!btn) return;

  function resolvedTheme() {
    var forced = root.getAttribute("data-theme");
    if (forced === "light" || forced === "dark") return forced;
    return window.matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";
  }

  function applyTheme(next) {
    root.setAttribute("data-theme", next);
    try {
      localStorage.setItem("theme", next);
    } catch (e) {}
    btn.setAttribute("aria-pressed", next === "dark" ? "true" : "false");
  }

  applyTheme(resolvedTheme());

  btn.addEventListener("click", function () {
    var current = resolvedTheme();
    applyTheme(current === "dark" ? "light" : "dark");
  });
})();