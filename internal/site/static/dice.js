// A 2D6 check: the Roll button over the two dice (boxes taking 1 to 6, for dice rolled at the table), their sum, and what it means as a tag:
//   [   Roll   ]
//   [X]  +  [Y]  =  [S]  ( Salvaged )
// The button rolls both dice, the boxes flickering through faces before they land (not for someone who prefers reduced motion). Either way the result is
// sealed the moment it is known (a roll, or the second die typed in): the boxes and the button go read-only, so a check is made once. A check that isn't
// made (fixed) is greyed out, showing its known result if it has one.
//
//   Dice.check({ label, title, name, dice, fixed, fixedResult, result, onResult }) -> HTMLElement
//     label, title: the button's text and tip ("Roll", "Salvage Check: 2D6, 4+ to salvage it")
//     name:         what the check is for, in the boxes' labels ("Savior Repair Vehicle, die 1")
//     count:        1 for a single die (1D6: the second box, the + and the = are left out, and the total is the die); default 2
//     dice:         [a, b] already made (shown, sealed); [a] for a single die
//     fixed:        true for a check that isn't made; fixedResult ({ label, kind }) its known result, if any
//     result(sum):  what a total means: { label, kind } with kind good, warn or bad
//     onResult(dice, sum): called once, when the result is sealed
(function () {
  var el = Dom.el;
  var reduced = typeof matchMedia === 'function' && matchMedia('(prefers-reduced-motion: reduce)').matches;
  function face() { return 1 + Math.floor(Math.random() * 6); }
  function clamp(v) { var n = parseInt(v, 10); return isNaN(n) ? 0 : Math.max(1, Math.min(6, n)); }

  function check(o) {
    var wrap = el('div', 'dice-check');
    var btn = el('button', 'mr-action dice-roll', o.label || 'Roll');
    btn.type = 'button';
    if (o.title) btn.title = o.title;
    function die(n) {
      var i = document.createElement('input');
      i.type = 'text'; i.inputMode = 'numeric'; i.maxLength = 1; i.autocomplete = 'off'; i.className = 'dice-box';
      i.setAttribute('aria-label', (o.name ? o.name + ', ' : '') + 'die ' + n);
      return i;
    }
    var single = o.count === 1;
    var a = die(1), b = die(2);
    var sum = el('output', 'dice-box dice-sum');
    sum.setAttribute('aria-label', (o.name ? o.name + ', ' : '') + 'total');
    var status = el('span', 'dice-status');
    (single ? [btn, a, el('span', 'dice-op', '='), sum, status] : [btn, a, el('span', 'dice-op', '+'), b, el('span', 'dice-op', '='), sum, status]).forEach(function (n) { wrap.appendChild(n); });

    function tag(r) {
      status.textContent = r ? r.label : '';
      status.className = 'dice-status' + (r ? ' ' + (r.kind || 'good') : '');
    }
    function seal() { btn.disabled = true; a.readOnly = b.readOnly = true; wrap.classList.add('sealed'); wrap.classList.remove('pending'); }
    function settle(x, y, report) {
      a.value = x; b.value = single ? '' : y;
      sum.textContent = String(x + y);
      tag(o.result ? o.result(x + y) : null);
      seal();
      if (report && o.onResult) o.onResult(single ? [x] : [x, y], x + y);
    }

    if (o.fixed) {
      btn.disabled = a.disabled = b.disabled = true;
      wrap.classList.add('fixed');
      if (o.fixedResult) tag(o.fixedResult);
      return wrap;
    }
    if (o.dice) { settle(o.dice[0], single ? 0 : o.dice[1], false); return wrap; }
    wrap.classList.add('pending'); // to be made: its button and dice pulse (style.css needs-input) until the result is known

    function typed() {
      if (a.readOnly) return;
      (single ? [a] : [a, b]).forEach(function (i) { var v = i.value.replace(/\D/g, ''); i.value = v ? String(clamp(v)) : ''; }); // a die's face, or nothing
      var x = clamp(a.value), y = single ? 0 : clamp(b.value);
      if (x && (single || y)) settle(x, y, true);
    }
    a.addEventListener('input', typed);
    b.addEventListener('input', typed);
    btn.addEventListener('click', function () {
      if (btn.disabled) return;
      var x = face(), y = single ? 0 : face();
      btn.disabled = true; a.readOnly = b.readOnly = true; // nothing else goes in while the dice roll
      if (reduced) { settle(x, y, true); return; }
      wrap.classList.add('rolling');
      var frames = 0;
      var timer = setInterval(function () {
        a.value = face(); if (!single) b.value = face();
        if (++frames < 12) return;
        clearInterval(timer);
        wrap.classList.remove('rolling');
        settle(x, y, true);
      }, 45);
    });
    return wrap;
  }

  window.Dice = { check: check };
})();
