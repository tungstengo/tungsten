// Small enhancements; the page is complete without them.
(function () {
  var root = document.documentElement;
  var media = window.matchMedia('(prefers-color-scheme: dark)');

  // Theme toggle.
  var toggle = document.querySelector('[data-theme-toggle]');
  var isDark = function () { return root.dataset.theme ? root.dataset.theme === 'dark' : media.matches; };
  var sync = function () {
    var dark = isDark();
    toggle.setAttribute('aria-pressed', String(dark));
    toggle.setAttribute('aria-label', dark ? 'Switch to light theme' : 'Switch to dark theme');
  };
  if (toggle) {
    toggle.hidden = false;
    sync();
    media.addEventListener('change', sync);
    toggle.addEventListener('click', function () {
      var next = isDark() ? 'light' : 'dark';
      root.dataset.theme = next;
      try { localStorage.setItem('site:theme', next); } catch (e) { /* not saved */ }
      sync();
    });
  }

  // Tabs: without script every panel shows, one after another.
  document.querySelectorAll('[data-tabs]').forEach(function (box) {
    var list = box.querySelector('[role="tablist"]');
    var tabs = Array.prototype.slice.call(box.querySelectorAll('[role="tab"]'));
    var panels = tabs.map(function (t) { return document.getElementById(t.getAttribute('aria-controls')); });
    var select = function (i, focus) {
      tabs.forEach(function (t, j) {
        var on = i === j;
        t.setAttribute('aria-selected', String(on));
        t.tabIndex = on ? 0 : -1;
        panels[j].hidden = !on;
      });
      if (focus) tabs[i].focus();
    };
    list.hidden = false;
    panels.forEach(function (p) { p.tabIndex = 0; });
    select(0, false);
    tabs.forEach(function (t, i) {
      t.addEventListener('click', function () { select(i, false); });
      t.addEventListener('keydown', function (e) {
        var n = tabs.length, k = e.key;
        var to = k === 'ArrowRight' ? (i + 1) % n : k === 'ArrowLeft' ? (i - 1 + n) % n : k === 'Home' ? 0 : k === 'End' ? n - 1 : -1;
        if (to >= 0) { e.preventDefault(); select(to, true); }
      });
    });
  });

  // Copy buttons on install snippets: copy the commands, not the comments.
  if (navigator.clipboard) {
    document.querySelectorAll('[data-copy]').forEach(function (box) {
      var b = document.createElement('button');
      b.type = 'button';
      b.className = 'copy';
      b.textContent = 'Copy';
      b.addEventListener('click', function () {
        var text = box.querySelector('code').textContent;
        if (box.dataset.copy === 'sh') text = text.split('\n').map(function (l) { return l.replace(/\s+#.*$/, ''); }).join('\n');
        navigator.clipboard.writeText(text).then(function () {
          b.textContent = 'Copied';
          setTimeout(function () { b.textContent = 'Copy'; }, 1600);
        });
      });
      box.appendChild(b);
    });
  }

  // Docs: the contents start closed on a narrow screen, above the page.
  var menu = document.querySelector('.docs-menu');
  if (menu && window.matchMedia('(max-width: 52rem)').matches) menu.open = false;

  // ...and on a wide one the current page is in view in the side menu,
  // which scrolls on its own once the docs outgrow the screen.
  var side = document.querySelector('.docs-side');
  var current = side && side.querySelector('[aria-current="page"]');
  if (current && side.scrollHeight > side.clientHeight) {
    side.scrollTop = current.offsetTop - side.clientHeight / 2;
  }
})();
