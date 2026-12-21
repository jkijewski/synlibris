// SynLibris shared list (SHARE-060): one JSON file, searched, sorted and
// filtered here in the browser; the search looks in anything, the title or the
// author (switch) and highlights what it found. Typing sends nothing to the NAS; there is no
// polling, a refresh loads the current list.
'use strict';
(function () {
  var base = location.pathname.replace(/\/+$/, '');
  var MEDIA = { book: 'Book', comic: 'Comic', periodical: 'Periodical', cd: 'CD', vinyl: 'Vinyl', cassette: 'Cassette',
    vhs: 'VHS', vcd: 'VCD', dvd: 'DVD', bluray: 'Blu-ray', box: 'Box set', game: 'Game', other: 'Other' };
  // the same folding as the NAS (SRCH-020): lower case, accents removed,
  // and letters that are not "letter + accent" in Unicode replaced
  var SPECIAL = { 'ł': 'l', 'ø': 'o', 'đ': 'd', 'ð': 'd', 'ß': 'ss', 'æ': 'ae', 'œ': 'oe', 'þ': 'th', 'ı': 'i', 'ħ': 'h', 'ŀ': 'l', 'ŧ': 't' };
  function fold(s) {
    s = (s || '').toLowerCase().normalize('NFD').replace(/[̀-ͯ]/g, '');
    return s.replace(/[łøđðßæœþıħŀŧ]/g, function (c) { return SPECIAL[c]; });
  }
  // fold with a map back to the original text, so that a match found in the
  // folded text can be highlighted in the text as shown
  function foldMap(s) {
    var f = '', map = [], i = 0;
    for (var ch of (s || '')) {
      var x = fold(ch);
      for (var k = 0; k < x.length; k++) { f += x[k]; map.push(i); }
      i += ch.length;
    }
    map.push(i);
    return { f: f, map: map, s: s || '' };
  }
  // the text with every searched word wrapped in <mark>
  function marked(fm, words) {
    var ranges = [];
    words.forEach(function (w) {
      for (var at = fm.f.indexOf(w); at >= 0; at = fm.f.indexOf(w, at + 1)) {
        ranges.push([fm.map[at], fm.map[at + w.length - 1] + 1]);
      }
    });
    var frag = document.createDocumentFragment();
    if (!ranges.length) { frag.appendChild(document.createTextNode(fm.s)); return frag; }
    ranges.sort(function (a, b) { return a[0] - b[0]; });
    var merged = [ranges[0]];
    for (var r = 1; r < ranges.length; r++) {
      var last = merged[merged.length - 1];
      if (ranges[r][0] <= last[1]) last[1] = Math.max(last[1], ranges[r][1]); else merged.push(ranges[r]);
    }
    var pos = 0;
    merged.forEach(function (m) {
      if (m[0] > pos) frag.appendChild(document.createTextNode(fm.s.slice(pos, m[0])));
      frag.appendChild(el('mark', null, fm.s.slice(m[0], m[1])));
      pos = m[1];
    });
    if (pos < fm.s.length) frag.appendChild(document.createTextNode(fm.s.slice(pos)));
    return frag;
  }
  var ARTICLES = ['the ', 'a ', 'an ', 'der ', 'die ', 'das ', 'le ', 'la ', 'les ', "l'", 'el ', 'il '];
  function sortKey(s) {
    var f = fold(s).trim();
    for (var i = 0; i < ARTICLES.length; i++) {
      if (f.indexOf(ARTICLES[i]) === 0 && f.length > ARTICLES[i].length) { f = f.slice(ARTICLES[i].length); break; }
    }
    return f.replace(/^[^\p{L}\p{N}]+/u, '');
  }
  function el(tag, cls, text) {
    var e = document.createElement(tag);
    if (cls) e.className = cls;
    if (text != null) e.textContent = text;
    return e;
  }
  var items = [], $ = function (id) { return document.getElementById(id); };
  var PLACEHOLDER = { any: 'Search anything', title: 'Search titles', author: 'Search authors' };
  function scope() { var c = document.querySelector('input[name="scope"]:checked'); return c ? c.value : 'any'; }
  // where each word must be found, by search scope
  var FIELDS = { any: ['_ft', '_fp', '_fd'], title: ['_ft'], author: ['_fp'] };

  function render() {
    var words = fold($('q').value).split(/\s+/).filter(Boolean);
    var media = $('media').value, sort = $('sort').value, sc = scope(), fields = FIELDS[sc];
    var shown = items.filter(function (it) {
      if (media && it.media !== media) return false;
      for (var i = 0; i < words.length; i++) {
        var hit = false;
        for (var j = 0; j < fields.length && !hit; j++) hit = it[fields[j]].f.indexOf(words[i]) >= 0;
        if (!hit) return false;
      }
      return true;
    });
    // highlight only in the fields that were searched
    var hl = function (key) { return fields.indexOf(key) >= 0 ? words : []; };
    shown.sort(function (a, b) {
      if (sort === 'priority') return (b.priority || 0) - (a.priority || 0) || (a._t < b._t ? -1 : a._t > b._t ? 1 : 0);
      if (sort === 'year') return (b.year || 0) - (a.year || 0) || (a._t < b._t ? -1 : a._t > b._t ? 1 : 0);
      var x = sort === 'author' ? a._a : a._t, y = sort === 'author' ? b._a : b._t;
      return x < y ? -1 : x > y ? 1 : (a._t < b._t ? -1 : a._t > b._t ? 1 : 0);
    });
    var list = $('list');
    list.textContent = '';
    var frag = document.createDocumentFragment();
    shown.forEach(function (it) {
      var li = el('li');
      if (it.cover) {
        var img = el('img', 'cover');
        img.loading = 'lazy'; img.alt = ''; img.width = 52; img.height = 74;
        img.src = base + '/c/' + it.cover + '.jpg';
        li.appendChild(img);
      } else {
        li.appendChild(el('div', 'cover', MEDIA[it.media] || ''));
      }
      var box = el('div');
      var t = el('div', 't');
      t.appendChild(marked(it._ft, hl('_ft')));
      if (it.lent) t.appendChild(el('span', 'lent', 'currently lent'));
      box.appendChild(t);
      if (it.people) { var p = el('div', 'p'); p.appendChild(marked(it._fp, hl('_fp'))); box.appendChild(p); }
      var d = el('div', 'd'); d.appendChild(marked(it._fd, hl('_fd'))); box.appendChild(d);
      // a shared wishlist (SHARE-050): how much it is wanted, the wisher's
      // note, the ISBN/EAN and a "Where to buy" web search
      if (it.priority) {
        var st = el('div', 'stars', '★★★'.slice(0, it.priority) + '☆☆☆'.slice(0, 3 - it.priority));
        st.setAttribute('aria-label', it.priority + ' of 3 stars');
        box.insertBefore(st, t);
      }
      if (it.note) box.appendChild(el('div', 'note', '“' + it.note + '”'));
      if (it.code || it.buy) {
        var b = el('div', 'buy');
        if (it.code) b.appendChild(el('span', 'code', (it.code.indexOf('978') === 0 || it.code.indexOf('979') === 0 ? 'ISBN ' : 'EAN ') + it.code));
        if (it.buy) {
          var a = el('a', null, 'Where to buy');
          a.href = it.buy; a.target = '_blank'; a.rel = 'noopener noreferrer';
          b.appendChild(a);
        }
        box.appendChild(b);
      }
      li.appendChild(box);
      frag.appendChild(li);
    });
    list.appendChild(frag);
    $('count').textContent = shown.length === items.length ? items.length + ' items' : shown.length + ' of ' + items.length + ' items';
  }

  function fmt(iso) {
    var d = new Date(iso);
    return d.toLocaleString('en-GB', { weekday: 'short', day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' });
  }

  function start() {
    fetch(base + '/list.json', { credentials: 'omit', cache: 'no-store' }).then(function (r) {
      if (!r.ok) throw new Error('gone');
      return r.json();
    }).then(function (data) {
      document.title = data.title;
      $('title').textContent = data.title;
      $('meta').textContent = 'Available until ' + fmt(data.expires_at) + '.';
      var present = {};
      items = data.items.map(function (it) {
        it._t = sortKey(it.title); it._a = fold(it.people || '~');
        it._ft = foldMap(it.title); it._fp = foldMap(it.people);
        it._fd = foldMap([MEDIA[it.media] || it.media, it.format, it.edition, it.publisher, it.year || ''].filter(Boolean).join(' · '));
        present[it.media] = true;
        return it;
      });
      Object.keys(MEDIA).forEach(function (m) {
        if (present[m]) { var o = el('option', null, MEDIA[m]); o.value = m; $('media').appendChild(o); }
      });
      $('notices').textContent = (data.notices || []).join(' ');
      if (data.kind === 'wishlist') {
        var o = el('option', null, 'Sort: most wanted'); o.value = 'priority';
        $('sort').insertBefore(o, $('sort').firstChild);
        $('sort').value = 'priority';
        $('footnote').textContent = 'A read-only wishlist shared with SynLibris. "Where to buy" opens a web search. Refresh the page to see the current list.';
      }
      render();
    }).catch(function () {
      $('title').textContent = 'This list is no longer available';
      $('count').textContent = 'Ask the person who shared it for a new code.';
      document.querySelector('.controls').hidden = true;
    });
    var timer;
    $('q').addEventListener('input', function () { clearTimeout(timer); timer = setTimeout(render, 120); });
    $('sort').addEventListener('change', render);
    Array.prototype.forEach.call(document.querySelectorAll('input[name="scope"]'), function (r) {
      r.addEventListener('change', function () { $('q').placeholder = PLACEHOLDER[scope()]; render(); });
    });
    $('media').addEventListener('change', render);
  }
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', start); else start();
})();
