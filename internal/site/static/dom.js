// Small helpers every page script shares. The layout loads this first, before any page's own scripts, so they can rely on it.
//
//   Dom.el(tag, cls, text)  a new element with an optional class and text (inserted as text, never HTML)
//   Dom.commas(n)           a whole number with thousands separators, e.g. 10000 as "10,000"
//   Dom.ARROW, Dom.REFRESH_ICON
//                           SVG markup (constants, never data): the stat boxes' arrow to the next level, and the circle arrow of a refresh button
//   Dom.statBox(label)      a pilot's stat box (a big level, a small "-> next level", the SP so far and a progress bar); box.show(level, next, percent) fills
//                           it, where next is { level, text, percent } for the next level up, or null at the top of the ladder ("max", with the bar at percent,
//                           100 if left out)
//   Dom.nameField(input, suggest)
//                           the text box with a refresh button inside its right edge, which fills it with another of suggest()'s random names (an input event
//                           follows, as if it had been typed). Returns { field, button }: the element to put on the page, and the button
//   Dom.players(box, min, max, onPick)
//                           fills box with the [1][2][3][4] player-count buttons, from min to max; a click calls onPick(n). Returns show(n, disabled), which marks
//                           n as the chosen count (and disables every button while disabled is true)
//   Dom.costLine(cost, warchest)
//                           what something costs against the warchest: { text, short }, two lines, e.g. "Cost 1,200 SP." then "Warchest 5,000 → 3,800 SP.",
//                           or with short true "Warchest 800 SP. Not enough funds."; a cost of 0 is "Cost 0 SP." then "Warchest 5,000 SP."
(function () {
  function el(tag, cls, text) {
    var e = document.createElement(tag);
    if (cls) e.className = cls;
    if (text !== undefined) e.textContent = text;
    return e;
  }
  function commas(n) { return String(Math.round(Number(n) || 0)).replace(/\B(?=(\d{3})+(?!\d))/g, ','); }

  // Drawn rather than typed, so they read clearly in any font.
  var ARROW = '<svg viewBox="0 0 16 10" width="16" height="10" fill="none" stroke="currentColor" stroke-width="1.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M1 5h13M10 1l4 4-4 4"/></svg>';
  var REFRESH_ICON = '<svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21 12a9 9 0 1 1-2.64-6.36"/><path d="M21 3v6h-6"/></svg>';

  function statBox(label) {
    var box = el('div', 'stat-box');
    var value = el('span', 'stat-value');
    var to = el('span', 'stat-to');
    var arrow = el('span', 'stat-arrow');
    arrow.setAttribute('aria-hidden', 'true');
    arrow.innerHTML = ARROW; // a constant above, never data
    var nextLevel = el('b');
    to.appendChild(arrow);
    to.appendChild(nextLevel);
    var wrap = el('span', 'stat-valwrap'); // only the value sits in the flow, so it stays centred whatever the "to" says
    wrap.appendChild(value);
    wrap.appendChild(to);
    var main = el('span', 'stat-main');
    main.appendChild(wrap);
    var nextText = el('span', 'stat-next');
    var bar = el('span', 'stat-bar');
    var fill = el('span');
    bar.appendChild(fill);
    box.appendChild(el('span', 'stat-label', label));
    box.appendChild(main);
    box.appendChild(nextText);
    box.appendChild(bar);
    box.show = function (level, next, percent) {
      value.textContent = String(level);
      to.hidden = !next;
      if (next) nextLevel.textContent = String(next.level);
      nextText.textContent = next ? next.text : 'max';
      var p = next ? next.percent : (percent === undefined ? 100 : percent);
      fill.style.width = Math.max(0, Math.min(100, Number(p) || 0)) + '%';
    };
    return box;
  }

  function players(box, min, max, onPick, noun) {
    noun = noun || ['player', 'players']; // what is being counted, singular and plural, for the buttons' labels
    box.textContent = '';
    var buttons = [];
    for (var n = min; n <= max; n++) {
      (function (n) {
        var b = el('button', 'deploy-count', String(n));
        b.type = 'button';
        b.setAttribute('aria-label', n + ' ' + (n === 1 ? noun[0] : noun[1]));
        b.addEventListener('click', function () { onPick(n); });
        box.appendChild(b);
        buttons.push(b);
      })(n);
    }
    return function show(chosen, disabled) {
      buttons.forEach(function (b, i) {
        b.setAttribute('aria-pressed', min + i === chosen ? 'true' : 'false');
        b.disabled = !!disabled;
      });
    };
  }

  function costLine(cost, warchest) {
    var after = warchest - cost, short = after < 0;
    // Two lines: the cost, then the warchest (the elements showing it keep the line break: white-space: pre-line).
    var text = 'Cost ' + commas(cost) + ' SP.\nWarchest ' + commas(warchest) + (cost && !short ? ' → ' + commas(after) : '') + ' SP.' + (short ? ' Not enough funds.' : '');
    return { text: text, short: short };
  }

  // The Deploy wizard's scroll cue (mekbay.js updateMore), for any list that scrolls on its own: macOS hides scrollbars, so an edge with rows hidden past it
  // shows a soft shadow, as if the list slid under it, and while rows are hidden below it a "▾ N more" button under it says how many (a row cut off at the
  // edge counts) and, clicked, scrolls down by most of the list's height. Each goes once the list reaches that end. Returns { wrap, more, update }: put wrap
  // (which holds the list) and more where the list was, and call update() after changing the rows.
  // items (optional) is a selector for the rows to count, when they are not the list's own children (a list of sections, each with its rows).
  function scrollCue(list, items) {
    var wrap = el('div', 'scroll-cue');
    var more = el('button', 'scroll-more');
    more.type = 'button';
    more.hidden = true;
    wrap.appendChild(list);
    function update() {
      wrap.classList.toggle('shadow-below', list.scrollTop + list.clientHeight < list.scrollHeight - 1);
      wrap.classList.toggle('shadow-above', list.scrollTop > 1);
      var bottom = list.scrollTop + list.clientHeight, hidden = 0;
      if (items) {
        var edge = list.getBoundingClientRect().bottom;
        list.querySelectorAll(items).forEach(function (row) { if (row.getBoundingClientRect().bottom > edge + 1) hidden++; });
      } else {
        for (var i = 0; i < list.children.length; i++) if (list.children[i].offsetTop + list.children[i].offsetHeight > bottom + 1) hidden++;
      }
      more.hidden = hidden === 0;
      more.textContent = '\u25BE ' + hidden + ' more';
    }
    more.addEventListener('click', function () { list.scrollBy({ top: list.clientHeight * 0.8, behavior: 'smooth' }); });
    list.addEventListener('scroll', update, { passive: true });
    window.addEventListener('resize', update);
    return { wrap: wrap, more: more, update: update };
  }

  // Tab takes a suggestion: in a text box marked data-tab-fill whose placeholder is a randomly suggested name (a force or pilot name), Tab while the box is
  // empty fills it with the placeholder (an input event follows, as if it had been typed) and keeps the focus there, the caret at the end. In a box with
  // text in it, and for Shift+Tab, Tab does what it always does.
  document.addEventListener('keydown', function (e) {
    var t = e.target;
    if (e.key !== 'Tab' || e.shiftKey || e.altKey || e.ctrlKey || e.metaKey || e.isComposing) return;
    if (!t || t.tagName !== 'INPUT' || !t.hasAttribute('data-tab-fill') || t.value !== '' || !t.placeholder || t.readOnly || t.disabled) return;
    e.preventDefault();
    t.value = t.placeholder.slice(0, t.maxLength > 0 ? t.maxLength : undefined);
    t.setSelectionRange(t.value.length, t.value.length);
    t.dispatchEvent(new Event('input', { bubbles: true }));
  });

  // A name box with a button for a random name; suggest may repeat itself, so a name already in the box is drawn again (a few times: a list may hold just one).
  function nameField(input, suggest) {
    var field = el('div', 'link-field'), button = el('button', 'refresh');
    button.type = 'button';
    button.title = 'Random name';
    button.setAttribute('aria-label', 'Random name');
    button.innerHTML = REFRESH_ICON; // a constant, never data
    button.addEventListener('click', function () {
      var name = suggest();
      for (var i = 0; i < 20 && name === input.value; i++) name = suggest();
      input.value = name.slice(0, input.maxLength > 0 ? input.maxLength : undefined);
      input.dispatchEvent(new Event('input', { bubbles: true }));
    });
    field.appendChild(input);
    field.appendChild(button);
    return { field: field, button: button };
  }

  // A number box that takes at most `digits` digits (a number input ignores maxlength): a key that would add another, or anything but a digit (a number box
  // also takes e, + , - and .), is refused, and a paste that goes over is put back to the last value that fitted.
  function capDigits(input, digits) {
    var last = input.value;
    input.addEventListener('keydown', function (e) {
      if (e.ctrlKey || e.metaKey || e.altKey || e.key.length !== 1) return; // arrows, Backspace, Tab, shortcuts
      if (!/[0-9]/.test(e.key)) e.preventDefault(); // a digit too many is put back by the input handler (a number box can't say what is selected)
    });
    input.addEventListener('input', function () {
      if (input.value.replace(/[^0-9]/g, '').length > digits || /[^0-9]/.test(input.value)) input.value = last;
      last = input.value;
    }, true); // first, so the box's own listeners see the value that stays
  }

  // Opening a dialog puts the focus on the dialog itself rather than on its first button, which the browser would otherwise light up with a focus ring
  // as if the player had tabbed to it. A dialog that names its own first focus (an element with autofocus, such as the Start wizard's title) keeps it, and
  // a script that focuses a field after opening still does. Tab moves into the dialog from there; Escape and the wizards' keys work as before.
  if (typeof HTMLDialogElement !== 'undefined' && HTMLDialogElement.prototype.showModal) {
    var showModal = HTMLDialogElement.prototype.showModal;
    HTMLDialogElement.prototype.showModal = function () {
      var own = this.hasAttribute('autofocus') || !!this.querySelector('[autofocus]');
      if (!own && !this.hasAttribute('tabindex')) this.setAttribute('tabindex', '-1');
      var r = showModal.apply(this, arguments);
      // Not every browser takes autofocus on a dialog itself: one that put the focus on a button is overruled.
      var a = document.activeElement;
      if (!own && a !== this && this.contains(a) && a.tagName === 'BUTTON') this.focus();
      return r;
    };
  }

  // A pilot's (or crew's) fate over their portrait: killed puts the site's K.I.A. stamp across it and greys it out; wounded puts a medical cross in its corner
  // and dims it; anything else clears both. wrap holds the portrait image (it is made the stamp's frame).
  var CROSS = '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M9 3h6v6h6v6h-6v6H9v-6H3V9h6z"/></svg>';
  function portraitFate(wrap, fate) {
    wrap.classList.add('portrait-fate');
    wrap.classList.toggle('fate-kia', fate === 'killed');
    wrap.classList.toggle('fate-wounded', fate === 'wounded');
    wrap.querySelectorAll('.kia-stamp, .wounded-mark').forEach(function (n) { n.remove(); });
    if (fate === 'killed') wrap.appendChild(el('span', 'kia-stamp', 'K.I.A.'));
    if (fate === 'wounded') {
      var mark = el('span', 'wounded-mark');
      mark.innerHTML = CROSS; // a constant above, never data
      mark.title = 'Wounded';
      wrap.appendChild(mark);
    }
  }

  // The part of the page the reader can see, in the coordinates fixed elements are placed in (the layout viewport's, as getBoundingClientRect gives them):
  // the visual viewport, which a pinch zoom (Safari's trackpad pinch) makes smaller than the window and moves around inside it. window.innerWidth and
  // innerHeight measure the zoomed view in Safari but not its offset, so a floating card placed by them lands off its element there.
  function visibleBox() {
    var vv = window.visualViewport;
    if (!vv) return { left: 0, top: 0, right: document.documentElement.clientWidth, bottom: document.documentElement.clientHeight };
    return { left: vv.offsetLeft, top: vv.offsetTop, right: vv.offsetLeft + vv.width, bottom: vv.offsetTop + vv.height };
  }
  // Runs f when the visible part moves or changes size without the page scrolling (a pinch zoom, or panning the zoomed view).
  function onViewportChange(f) {
    if (!window.visualViewport) return;
    window.visualViewport.addEventListener('scroll', f);
    window.visualViewport.addEventListener('resize', f);
  }

  // Places a floating card (a fixed element, shown) by an element's rectangle r (getBoundingClientRect): under it, or above it when there is no room below
  // in the visible part of the page; left-aligned with it, or right-aligned with align 'right'; kept inside the visible part. Returns whether it went above.
  // Pinch-zoomed, a browser can measure rectangles and place fixed elements in different coordinates (Safari): the card is first put at 0,0 and measured,
  // and that offset converts between the two, so it lands by its element whatever the zoom.
  function place(card, r, align) {
    var gap = 6;
    card.style.left = '0px';
    card.style.top = '0px';
    var o = card.getBoundingClientRect(); // where fixed 0,0 is, in r's coordinates
    var w = o.width, h = o.height, v = window.Dom.visibleBox(); // through Dom, so a test can stand in a zoomed view
    var vis = { left: v.left + o.left, top: v.top + o.top, right: v.right + o.left, bottom: v.bottom + o.top }; // the visible part, in r's coordinates
    var left = Math.min(Math.max(vis.left + 8, align === 'right' ? r.right - w : r.left), vis.right - w - 8);
    var top = r.bottom + gap, above = false;
    if (top + h > vis.bottom - 8 && r.top - gap - h >= vis.top + 8) { top = r.top - gap - h; above = true; }
    card.style.left = (left - o.left) + 'px';
    card.style.top = (top - o.top) + 'px';
    return above;
  }

  // Paints a slider (every input[type=range], styled in style.css): the track yellow up to its value and grey as far as it can go, at most reach (its max
  // when left out), dark beyond. Call it whenever the value or the reach changes.
  function slider(input, reach) {
    var min = +input.min, max = +input.max, span = max - min;
    function at(v) { return span > 0 ? Math.min(Math.max((v - min) / span, 0), 1) : 0; }
    input.style.setProperty('--val', at(+input.value));
    input.style.setProperty('--reach', at(reach === undefined ? max : reach));
  }

  window.Dom = { el: el, slider: slider, commas: commas, visibleBox: visibleBox, onViewportChange: onViewportChange, place: place, capDigits: capDigits, ARROW: ARROW, REFRESH_ICON: REFRESH_ICON, statBox: statBox, nameField: nameField, portraitFate: portraitFate, players: players, costLine: costLine, scrollCue: scrollCue };
})();
