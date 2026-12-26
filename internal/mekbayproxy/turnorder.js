// turnorder.js is injected into every link's MekBay page (mekbayproxy.turnOrderScript): a Turn order tab at the right edge that opens a panel showing how many
// units each side moves at a time, for who won Initiative. The sides and their units come from the site (GET /__bt/turn-order, site/turnorder.go); who won,
// which moves are done and the players' corrections are kept in this browser only. Tests: browsertests/tests/turnorder.spec.js.
(function () {
  var OP_KEY = 'battletech.operation', KEY = 'battletech.turnOrder', REFRESH = 20000;
  var operation = '';
  try {
    operation = new URLSearchParams(location.search).get('operation') || '';
    if (operation) sessionStorage.setItem(OP_KEY, operation); else operation = sessionStorage.getItem(OP_KEY) || '';
  } catch (e) {}
  if (!operation) return; // no battle: MekBay opened on its own

  // ranks: the sides by Initiative, the winner first, as far as chosen. done: how many moves are made. units: corrections to which units move, by unit and why
  // it was out (so one made while a unit was in reserve doesn't outlast that). joins: which side an extra force moves with ('' its own Initiative).
  var state = { operation: operation, ranks: [], done: 0, units: {}, joins: { allies: 'players' } };
  try {
    var kept = JSON.parse(localStorage.getItem(KEY) || 'null');
    if (kept && kept.operation === operation) state = Object.assign(state, kept);
  } catch (e) {}
  function keep() { try { localStorage.setItem(KEY, JSON.stringify(state)); } catch (e) {} }

  var data = null, message = '', open = false, loading = false, listOpen = false, root, timer;

  function unitKey(u) { return u.id + '|' + (u.out || ''); }
  function moves(u) {
    if (u.destroyed) return false;
    var k = unitKey(u);
    return k in state.units ? state.units[k] : !u.out;
  }
  function countOf(side) {
    return side.groups.reduce(function (n, g) { return n + g.units.filter(moves).length; }, 0);
  }
  // The side a force moves as: its own, or the one it joins (while that one is in the battle).
  function hostOf(side) {
    var to = state.joins[side.id];
    return to && data.sides.some(function (s) { return s.id === to; }) ? to : side.id;
  }
  // The sides that roll Initiative and still have units to move, with their counts.
  function contenders() {
    return data.sides.filter(function (s) { return hostOf(s) === s.id; }).map(function (s) {
      return { id: s.id, name: s.name, count: data.sides.reduce(function (n, o) { return hostOf(o) === s.id ? n + countOf(o) : n; }, 0) };
    }).filter(function (s) { return s.count > 0; });
  }
  // The rounds of moves: in each, every side moves in order (the loser first), a side with more units left moving several. 'front' evens the counts as early as
  // it can (Alpha Strike, BattleTech: Aces); 'back' moves k only with at least k times as many left (Total Warfare). As MekBay's initiativeSequence.
  function roundsOf(order, rule) {
    var left = order.map(function (s) { return s.count; }), rounds = [];
    while (left.some(function (n) { return n > 0; })) {
      var fewest = Math.min.apply(null, left.filter(function (n) { return n > 0; }));
      var round = [];
      order.forEach(function (s, i) {
        if (!left[i]) return;
        var n = Math.min(left[i], rule === 'front' ? Math.ceil(left[i] / fewest) : Math.floor(left[i] / fewest));
        left[i] -= n;
        round.push({ side: s, count: n });
      });
      rounds.push(round);
    }
    return rounds;
  }
  // The sides from the Initiative's loser to its winner, or null until it is all chosen.
  function orderOf(sides) {
    if (sides.length < 2) return sides;
    var ranked = state.ranks.map(function (id) { return sides.find(function (s) { return s.id === id; }); }).filter(Boolean);
    if (ranked.length < sides.length - 1) return null;
    var rest = sides.filter(function (s) { return ranked.indexOf(s) < 0; });
    return ranked.concat(rest).reverse();
  }

  function el(tag, attrs) {
    var n = document.createElement(tag);
    for (var k in attrs || {}) {
      if (k === 'text') n.textContent = attrs[k];
      else if (k.indexOf('on') === 0) n.addEventListener(k.slice(2), attrs[k]);
      else if (typeof attrs[k] === 'boolean') n[k] = attrs[k];
      else n.setAttribute(k, attrs[k]);
    }
    for (var i = 2; i < arguments.length; i++) if (arguments[i]) n.appendChild(arguments[i]);
    return n;
  }
  function change(edit) { edit(); keep(); draw(); }
  function units(n) { return n + (n === 1 ? ' unit' : ' units'); }

  function drawRanks(sides) {
    var out = [], left = sides;
    var ranks = state.ranks.filter(function (id) { return sides.some(function (s) { return s.id === id; }); });
    for (var i = 0; i < sides.length - 1 && i <= ranks.length; i++) {
      (function (i, choices) {
        var field = el('fieldset', { class: 'ranks' }, el('legend', { text: i === 0 ? 'Won Initiative' : i === 1 ? 'Came second' : 'Came third' }));
        choices.forEach(function (s) {
          field.appendChild(el('label', { class: 'rank ' + s.id }, el('input', { type: 'radio', name: 'rank' + i, 'data-key': 'rank' + i + s.id, checked: ranks[i] === s.id,
            onchange: function () { change(function () { state.ranks = ranks.slice(0, i).concat(s.id); state.done = 0; }); } }), el('span', { text: s.name })));
        });
        out.push(field);
      })(i, left);
      left = left.filter(function (s) { return s.id !== ranks[i]; });
    }
    return out;
  }
  function drawRounds(order) {
    var list = el('ol', { class: 'rounds' }), at = 0;
    roundsOf(order, data.rule).forEach(function (round, r) {
      var row = el('li', {}, el('span', { class: 'number', text: (r + 1) + ':' }));
      round.forEach(function (move) {
        var i = at++, done = i < state.done;
        var b = el('button', { type: 'button', class: 'move ' + move.side.id + (done ? ' done' : '') + (i === state.done ? ' next' : ''), 'data-key': 'move' + i,
          'aria-pressed': String(done), 'aria-label': 'Move ' + (r + 1) + ': ' + move.side.name + ', ' + units(move.count), title: move.side.name + ': ' + units(move.count),
          onclick: function () { change(function () { state.done = state.done === i + 1 ? i : i + 1; }); } });
        for (var k = 0; k < move.count; k++) b.appendChild(el('i'));
        row.appendChild(b);
      });
      list.appendChild(row);
    });
    return list;
  }
  function drawUnits() {
    var box = el('details', { class: 'units', open: listOpen, ontoggle: function () { listOpen = box.open; } }, el('summary', { text: 'Units that move', 'data-key': 'units' }));
    box.appendChild(el('p', { class: 'hint', text: 'Untick units that can’t move this turn (immobile, or carried by another unit), and tick reserves as they arrive.' }));
    data.sides.forEach(function (side) {
      var head = el('h3', { class: side.id, text: side.name + ' (' + countOf(side) + ')' });
      box.appendChild(head);
      if (side.id === 'allies' || side.id === 'opfor2') {
        var pick = el('select', { 'data-key': 'join' + side.id, onchange: function () { change(function () { state.joins[side.id] = pick.value; state.ranks = []; state.done = 0; }); } });
        [['', 'Own Initiative'], ['players', 'With the players'], ['opfor', 'With the OpFor']].forEach(function (o) {
          if (!o[0] || data.sides.some(function (s) { return s.id === o[0]; })) pick.appendChild(el('option', { value: o[0], text: o[1] }));
        });
        pick.value = hostOf(side) === side.id ? '' : hostOf(side);
        box.appendChild(el('label', { class: 'join' }, el('span', { text: 'Moves' }), pick));
      }
      side.groups.forEach(function (g, gi) {
        var able = g.units.filter(function (u) { return !u.destroyed; }), on = able.filter(moves).length;
        var set = function (u, v) { if (v === !u.out) delete state.units[unitKey(u)]; else state.units[unitKey(u)] = v; };
        var all = el('input', { type: 'checkbox', 'data-key': 'group' + side.id + gi, checked: able.length > 0 && on === able.length, disabled: !able.length,
          onchange: function () { change(function () { able.forEach(function (u) { set(u, all.checked); }); }); } });
        all.indeterminate = on > 0 && on < able.length;
        box.appendChild(el('label', { class: 'group' }, all, el('span', { text: g.name || side.name })));
        g.units.forEach(function (u) {
          var tick = el('input', { type: 'checkbox', 'data-key': 'unit' + u.id, checked: moves(u), disabled: !!u.destroyed, onchange: function () { change(function () { set(u, tick.checked); }); } });
          box.appendChild(el('label', { class: 'unit' + (u.destroyed ? ' gone' : '') }, tick, el('span', { text: u.name + (u.pilot ? ' · ' + u.pilot : '') }), u.out && el('em', { text: u.out })));
        });
      });
    });
    return box;
  }
  function draw() {
    var focused = root.activeElement && root.activeElement.getAttribute('data-key');
    var old = root.querySelector('.panel'), scroll = old ? old.scrollTop : 0;
    if (old) old.remove();
    root.querySelector('.tab').hidden = open;
    if (!open) return;
    var panel = el('section', { class: 'panel', role: 'region', 'aria-label': 'Turn order' },
      el('header', {}, el('h2', { text: 'Turn order' }), el('button', { type: 'button', class: 'close', 'aria-label': 'Close turn order', 'data-key': 'close', text: '×', onclick: function () { show(false); } })));
    if (message) panel.appendChild(el('p', { class: 'error', role: 'alert', text: message }));
    if (data) {
      var sides = contenders(), order = orderOf(sides);
      if (sides.length < 2) panel.appendChild(el('p', { class: 'hint', text: 'Only one side has units to move.' }));
      else {
        panel.appendChild(el('div', { class: 'counts' }));
        sides.forEach(function (s) { panel.lastChild.appendChild(el('span', { class: s.id, text: s.name + ' ' + s.count })); });
        drawRanks(sides).forEach(function (f) { panel.appendChild(f); });
        if (order) {
          panel.appendChild(drawRounds(order));
          panel.appendChild(el('p', { class: 'hint', text: 'Each square is a unit. Tap a move once it is made.' }));
        } else panel.appendChild(el('p', { class: 'hint', text: 'Choose who won Initiative to see the moves.' }));
        panel.appendChild(el('button', { type: 'button', class: 'new', 'data-key': 'new', text: 'New turn', onclick: function () { change(function () { state.ranks = []; state.done = 0; }); load(); } }));
      }
      panel.appendChild(drawUnits());
    } else if (!message) panel.appendChild(el('p', { class: 'hint', text: 'Reading the battle.' }));
    root.appendChild(panel);
    panel.scrollTop = scroll;
    var back = focused && panel.querySelector('[data-key="' + CSS.escape(focused) + '"]');
    if (back) back.focus({ preventScroll: true });
  }
  function load() {
    if (loading) return;
    loading = true;
    fetch('/__bt/turn-order?operation=' + encodeURIComponent(operation), { cache: 'no-store' }).then(function (res) {
      if (!res.ok) return res.text().then(function (t) { throw new Error(t.trim()); });
      return res.json().catch(function () { throw new Error('The battle could not be read.'); });
    }).then(function (got) {
      if (!message && JSON.stringify(got) === JSON.stringify(data)) return;
      data = got; message = '';
      draw();
    }).catch(function (err) {
      message = (err && err.message) || 'The battle could not be read.';
      draw();
    }).then(function () { loading = false; });
  }
  function show(on) {
    open = on;
    clearInterval(timer);
    draw();
    if (!on) { root.querySelector('.tab').focus(); return; }
    root.querySelector('.close').focus();
    load();
    timer = setInterval(function () { if (!document.hidden) load(); }, REFRESH);
  }

  var CSS_TEXT = ':host{all:initial}' +
    '*{box-sizing:border-box}[hidden]{display:none!important}' +
    '.tab,.panel{position:fixed;z-index:900;right:0;font:14px/1.35 Roboto,system-ui,sans-serif;color:#fff;background:#292929;border:1px solid #555}' + // under MekBay's dialogs (1000)
    '.tab{bottom:72px;padding:10px 5px;border-right:0;writing-mode:vertical-rl;font-size:12px;font-weight:700;letter-spacing:.06em;cursor:pointer}' +
    '.tab:hover{color:#eaae3f}' +
    '.panel{right:8px;bottom:8px;width:300px;max-width:calc(100vw - 16px);max-height:calc(100dvh - 16px);overflow:auto;padding:0 12px 12px;box-shadow:0 4px 24px #000a}' +
    'header{position:sticky;top:0;z-index:1;display:flex;align-items:center;justify-content:space-between;margin:0 -12px;padding:4px 4px 4px 12px;background:#292929;border-bottom:1px solid #555}' +
    'h2{margin:0;font-size:15px}h3{margin:12px 0 2px;font-size:13px}button,select{font:inherit;color:inherit}' +
    '.close{width:36px;height:36px;border:0;background:none;font-size:22px;cursor:pointer}' +
    ':focus-visible{outline:2px solid #eaae3f;outline-offset:1px}' +
    '.players{--c:#5bb7e5}.opfor{--c:#e35845}.opfor2{--c:#eaae3f}.allies{--c:#58c99a}' +
    '.counts{display:flex;flex-wrap:wrap;gap:2px 14px;margin:10px 0 0;font-weight:700}.counts span,h3{color:var(--c)}' +
    'fieldset{display:flex;flex-wrap:wrap;gap:6px;margin:10px 0 0;padding:0;border:0}legend{padding:0 0 4px;color:silver;font-size:12px}' +
    '.rank{position:relative;flex:1 1 auto;cursor:pointer}.rank input{position:absolute;inset:0;width:100%;height:100%;margin:0;opacity:0;cursor:pointer}' +
    '.rank span{display:block;padding:7px 10px;border:1px solid var(--c);color:var(--c);text-align:center;font-weight:700}' +
    '.rank input:checked+span{background:var(--c);color:#111}.rank input:focus-visible+span{outline:2px solid #fff;outline-offset:1px}' +
    '.rounds{margin:12px 0 0;padding:0;list-style:none}.rounds li{display:flex;flex-wrap:wrap;align-items:center;gap:2px}' +
    '.number{width:24px;color:silver;font-variant-numeric:tabular-nums}' +
    '.move{display:flex;flex-wrap:wrap;gap:4px;padding:6px 5px;border:1px solid transparent;background:none;cursor:pointer}' +
    '.move i{width:22px;height:22px;border-radius:4px;background:var(--c)}.move.next{border-color:#fff}.move.done i{background:none;border:2px solid var(--c);opacity:.4}' +
    '.hint{margin:8px 0 0;color:silver;font-size:12px}.error{margin:10px 0 0;color:#ff8d83}' +
    '.new{width:100%;margin-top:10px;padding:8px;border:1px solid #888;background:#3a3a3a;font-weight:700;cursor:pointer}.new:hover{border-color:#eaae3f}' +
    '.units{margin-top:12px;border-top:1px solid #555;padding-top:8px}summary{cursor:pointer;font-weight:700}' +
    '.join{display:flex;align-items:center;gap:8px;margin:4px 0;font-size:12px}select{padding:3px;background:#141414;border:1px solid #555}' +
    '.group,.unit{display:flex;align-items:center;gap:8px;padding:4px 0;cursor:pointer}.group{font-size:12px;color:silver}.unit{padding-left:16px}' +
    '.unit span{flex:1 1 auto;min-width:0}.unit em{flex:0 0 auto;font-size:11px;color:#eaae3f}.gone{opacity:.5;cursor:default}.gone span{text-decoration:line-through}' +
    '@media print{.tab,.panel{display:none}}';

  function mount() {
    var host = document.createElement('div');
    host.id = 'bt-turn-order';
    root = host.attachShadow({ mode: 'open' });
    root.appendChild(el('style', { text: CSS_TEXT }));
    root.appendChild(el('button', { type: 'button', class: 'tab', text: 'Turn order', onclick: function () { show(true); } }));
    // MekBay's keyboard shortcuts are for its own controls, not this panel's.
    ['keydown', 'keyup', 'keypress'].forEach(function (t) { host.addEventListener(t, function (e) { e.stopPropagation(); }); });
    document.body.appendChild(host);
  }
  if (document.body) mount(); else document.addEventListener('DOMContentLoaded', mount);
})();
