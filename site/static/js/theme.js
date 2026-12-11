// Runs in <head> before the page paints: applies a theme the visitor picked
// earlier, so a dark choice never flashes light. Without a choice the CSS
// follows the system setting.
(function () {
  var root = document.documentElement;
  root.classList.add('js');
  try {
    var t = localStorage.getItem('site:theme');
    if (t === 'light' || t === 'dark') root.dataset.theme = t;
  } catch (e) { /* storage blocked: follow the system */ }
})();
