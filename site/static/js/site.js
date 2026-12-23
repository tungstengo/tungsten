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
      b.setAttribute('aria-label', box.dataset.copy === 'text' ? 'Copy the text' : 'Copy the commands below');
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

  // The header's menu on a narrow screen closes when a link in it is
  // followed, on Escape, and on a click elsewhere.
  var navMenu = document.querySelector('.nav-menu');
  if (navMenu) {
    navMenu.addEventListener('click', function (e) { if (e.target.closest('a')) navMenu.open = false; });
    document.addEventListener('keydown', function (e) {
      if (e.key === 'Escape' && navMenu.open) { navMenu.open = false; navMenu.querySelector('summary').focus(); }
    });
    document.addEventListener('click', function (e) { if (navMenu.open && !navMenu.contains(e.target)) navMenu.open = false; });
  }

  // Docs: a bar above each code block names its language and copies it
  // whole, whatever is scrolled into view; a shell block without its
  // comments. Output blocks ("out", no language) have none.
  if (navigator.clipboard) {
    document.querySelectorAll('pre.doc-code[data-lang]').forEach(function (pre) {
      var lang = pre.getAttribute('data-lang');
      var wrap = document.createElement('div');
      wrap.className = 'doc-code-box';
      var bar = document.createElement('div');
      bar.className = 'doc-code-bar';
      var name = document.createElement('span');
      name.textContent = lang;
      var b = document.createElement('button');
      b.type = 'button';
      b.className = 'copy';
      b.textContent = 'Copy';
      b.setAttribute('aria-label', 'Copy this ' + lang + ' code');
      b.addEventListener('click', function () {
        var text = pre.querySelector('code').textContent;
        if (lang === 'sh') text = text.split('\n').map(function (l) { return l.replace(/\s+#.*$/, ''); }).join('\n');
        navigator.clipboard.writeText(text).then(function () {
          b.textContent = 'Copied';
          setTimeout(function () { b.textContent = 'Copy'; }, 1600);
        });
      });
      bar.appendChild(name);
      bar.appendChild(b);
      pre.parentNode.insertBefore(wrap, pre);
      wrap.appendChild(bar);
      wrap.appendChild(pre);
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

  // Docs search: docs/search.json, fetched the first time the box is used,
  // holds every page cut at its headings. A section matches when it holds
  // every word typed; a match in the page title or the heading ranks first.
  var box = document.querySelector('[data-search]');
  if (box) {
    var input = box.querySelector('input');
    var list = box.querySelector('ul');
    var status = box.querySelector('[aria-live]');
    var index = null;
    var loading = null;
    var picked = -1;
    box.hidden = false;

    var load = function () {
      if (!loading) {
        loading = fetch('../search.json')
          .then(function (r) { if (!r.ok) throw new Error(String(r.status)); return r.json(); })
          .then(function (entries) {
            index = entries.map(function (e) {
              return { e: e, title: (e.p + ' ' + (e.h || '')).toLowerCase(), text: e.t.toLowerCase() };
            });
          })
          .catch(function () { status.textContent = 'Search could not load; reload the page to try again.'; loading = null; });
      }
      return loading;
    };
    var escapeHTML = function (s) {
      return s.replace(/[&<>"]/g, function (c) { return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]; });
    };
    var escapeRE = function (s) { return s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'); };
    // snippet is a few words of the section around the first word typed,
    // with the words typed marked.
    var snippet = function (text, words) {
      var at = text.toLowerCase().indexOf(words[0]);
      var from = Math.max(0, at - 60);
      var part = (from > 0 ? '… ' : '') + text.slice(from, from + 160) + (from + 160 < text.length ? ' …' : '');
      var html = escapeHTML(part);
      words.forEach(function (w) {
        html = html.replace(new RegExp('(' + escapeRE(escapeHTML(w)) + ')', 'ig'), '<mark>$1</mark>');
      });
      return html;
    };
    var select = function (i) {
      list.querySelectorAll('a').forEach(function (a, j) { a.setAttribute('aria-selected', String(i === j)); });
      picked = i;
    };
    var render = function () {
      var q = input.value.trim().toLowerCase();
      list.innerHTML = '';
      picked = -1;
      if (q.length < 2) { status.textContent = ''; return; }
      if (!index) { status.textContent = 'Loading…'; load().then(function () { if (index) render(); }); return; }
      // Words people search for that the docs say another way.
      var also = { '2fa': 'two-factor', 'mfa': 'two-factor', 'totp': 'two-factor', 'otp': 'two-factor', 'pg': 'postgresql', 'permissions': 'roles', 'permission': 'roles', 'acl': 'roles', 'rbac': 'roles', 'crud': 'resource', 'login': 'sign', 'i18n': 'locale', 'translation': 'locale', 'multi-tenant': 'tenancy', 'multitenancy': 'tenancy' };
      var words = q.split(/\s+/).map(function (w) { return also[w] || w; });
      var shown = [];
      index.forEach(function (x) {
        var all = x.title + ' ' + x.text;
        if (!words.every(function (w) { return all.indexOf(w) >= 0; })) return;
        var score = 0;
        words.forEach(function (w) {
          if (x.title.indexOf(w) >= 0) score += 10;
          score += Math.min(x.text.split(w).length - 1, 5);
        });
        shown.push({ x: x, score: score });
      });
      shown.sort(function (a, b) { return b.score - a.score; });
      shown = shown.slice(0, 8);
      status.textContent = shown.length ? '' : 'No results for “' + input.value.trim() + '”. Try one word, or look through the contents.';
      shown.forEach(function (r) {
        var li = document.createElement('li');
        var a = document.createElement('a');
        a.href = r.x.e.u;
        a.innerHTML = '<strong>' + escapeHTML(r.x.e.p + (r.x.e.h ? ' › ' + r.x.e.h : '')) + '</strong>' +
          (r.x.e.t ? '<span>' + snippet(r.x.e.t, words) + '</span>' : '');
        li.appendChild(a);
        list.appendChild(li);
      });
    };

    var timer;
    input.addEventListener('focus', load);
    input.addEventListener('input', function () { clearTimeout(timer); timer = setTimeout(render, 80); });
    input.addEventListener('keydown', function (ev) {
      var links = list.querySelectorAll('a');
      if (ev.key === 'ArrowDown' && links.length) { ev.preventDefault(); select(Math.min(picked + 1, links.length - 1)); }
      else if (ev.key === 'ArrowUp' && links.length) { ev.preventDefault(); select(Math.max(picked - 1, 0)); }
      else if (ev.key === 'Enter' && links.length) { ev.preventDefault(); links[Math.max(picked, 0)].click(); }
      else if (ev.key === 'Escape') { input.value = ''; render(); }
    });
    // "/" anywhere but in a field jumps to the search.
    document.addEventListener('keydown', function (ev) {
      var t = ev.target;
      if (ev.key !== '/' || ev.ctrlKey || ev.metaKey || ev.altKey) return;
      if (t.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(t.tagName)) return;
      ev.preventDefault();
      input.focus();
    });
  }

  // The benchmark chart grows when it comes into view: each bar over a time
  // proportional to the milliseconds it shows, so the faster side finishes
  // first. Without script, or with less motion asked for, the bars are
  // simply full.
  var chart = document.querySelector('.section-speed');
  var still = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  if (chart && 'IntersectionObserver' in window && !still) {
    chart.querySelectorAll('.bar-pair').forEach(function (pair) {
      var values = pair.querySelectorAll('.bar-v');
      pair.querySelectorAll('.bar rect').forEach(function (rect, i) {
        var ms = parseFloat((values[i] && values[i].textContent) || '0');
        rect.style.transitionDuration = Math.min(Math.max(ms * 3, 250), 2400) + 'ms';
      });
    });
    chart.classList.add('bars-armed');
    var seen = new IntersectionObserver(function (entries) {
      entries.forEach(function (e) {
        if (!e.isIntersecting) return;
        chart.classList.add('bars-go');
        seen.disconnect();
      });
    // Any part of the chart crossing the middle of the screen starts it,
    // however tall the chart is against the screen.
    }, { rootMargin: '-30% 0px -30% 0px' });
    seen.observe(chart.querySelector('.bar-row').parentNode);
  }

  // Big screenshots rise into place as they come into view. In a tab set
  // the whole set is watched and all its screenshots shown at once, so a
  // tab opened later never shows a hidden one.
  if ('IntersectionObserver' in window && !still) {
    var groups = [];
    document.querySelectorAll('.tour').forEach(function (tour) {
      groups.push({ watch: tour, shots: tour.querySelectorAll('.shot') });
    });
    var term = document.querySelector('.code-term');
    if (term) groups.push({ watch: term, shots: [term] });
    var shown = new IntersectionObserver(function (entries) {
      entries.forEach(function (e) {
        if (!e.isIntersecting) return;
        groups.forEach(function (g) {
          if (g.watch !== e.target) return;
          Array.prototype.forEach.call(g.shots, function (el) { el.classList.add('is-in'); });
        });
        shown.unobserve(e.target);
      });
    }, { rootMargin: '0px 0px -15% 0px' });
    groups.forEach(function (g) {
      Array.prototype.forEach.call(g.shots, function (el) { el.classList.add('reveal'); });
      shown.observe(g.watch);
    });
  }
})();
