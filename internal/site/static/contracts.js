// A Hot Spots command's contract section on its force page (contracts.go): the monthly maintenance (the campaign month is over the star map's corner), the contract in force with its terms and months, the ones
// before, and the actions of the life cycle: Sign contract (a dialog: the terms offered and the terms agreed, step by step on the Contract Steps Table, with the
// negotiation checked as it is set: one step up per Scale at most, sacrifices of 2 steps for 1 at most twice, then Reputation up to 2 × Scale), Next month
// (maintenance, Base Pay), End contract (with or without a victory, and the trip back to the hiring hall it was signed at) and Break contract (the escape
// clause). Signing takes the command to the contract's star system: with Tracking Jumps its transport is the route's, (50 SP + 50 SP per jump) × Scale, shown
// as the destination is chosen (/api/starmap/route). The server checks it all again; each action reloads the page.
(function () {
  var box = document.getElementById('hotspots-contract');
  if (!box) return;
  var el = Dom.el, commas = Dom.commas;
  var data;
  try { data = JSON.parse(box.dataset.contracts); } catch (e) { return; }

  function post(url, body) {
    return fetch(url, {
      method: 'POST',
      headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
      body: 'campaign=' + encodeURIComponent(box.dataset.campaign) + (body ? '&' + body : ''),
      credentials: 'same-origin'
    }).then(function (res) {
      if (res.ok) return '';
      return res.text().then(function (t) { return t.trim() || 'Something went wrong.'; });
    }, function () { return 'Could not reach the server.'; });
  }
  function form(o) { return Object.keys(o).map(function (k) { return encodeURIComponent(k) + '=' + encodeURIComponent(o[k]); }).join('&'); }
  function sp(n) { return (n < 0 ? '−' : '+') + commas(Math.abs(n)) + ' SP'; }
  function button(label, cls, onClick) {
    var b = el('button', cls || 'button', label);
    b.type = 'button';
    if (onClick) b.addEventListener('click', onClick);
    return b;
  }
  function months(n) { return n === 1 ? '1 month' : n + ' months'; }
  function jumps(n) { return n === 1 ? '1 jump' : n + ' jumps'; }
  // How long a trip takes: every 4 jumps is a month of travel; 3 or fewer take less than a month.
  function travel(n) { var m = Math.floor(n / 4); return m ? months(m) + ' of travel' : 'under a month'; }
  function termByKey(key) { return data.terms.filter(function (t) { return t.key === key; })[0]; }
  function stepOf(term, step) { return term.steps.filter(function (s) { return s.step === step; })[0]; }
  var outcomes = { victory: 'Victory', completed: 'No victory', broken: 'Broken' };

  // A dialog in the wizard style: a title, a body, an error line and the actions. close() removes it.
  function modal(title, cls) {
    var dlg = el('dialog', 'wizard contract-dialog' + (cls ? ' ' + cls : ''));
    var f = el('form');
    f.setAttribute('autocomplete', 'off');
    f.addEventListener('submit', function (e) { e.preventDefault(); });
    var h = el('h2', null, title);
    h.id = 'contract-dlg-' + Math.random().toString(36).slice(2);
    dlg.setAttribute('aria-labelledby', h.id);
    var body = el('div', 'contract-dialog-body');
    var error = el('p', 'form-error');
    error.setAttribute('role', 'alert');
    var actions = el('div', 'form-actions');
    f.appendChild(h); f.appendChild(body); f.appendChild(error); f.appendChild(actions);
    dlg.appendChild(f);
    document.body.appendChild(dlg);
    dlg.addEventListener('close', function () { dlg.remove(); });
    return { dlg: dlg, body: body, actions: actions, error: function (m) { error.textContent = m || ''; }, open: function () { dlg.showModal(); }, close: function () { dlg.close(); } };
  }
  function field(text, control, note) {
    var l = el('label', 'contract-field');
    l.appendChild(el('span', 'contract-field-label', text));
    l.appendChild(control);
    if (note) l.appendChild(el('span', 'muted contract-field-note', note));
    return l;
  }
  function select(options, value) {
    var s = document.createElement('select');
    options.forEach(function (o) {
      var opt = el('option', null, o.label);
      opt.value = String(o.value);
      if (String(o.value) === String(value)) opt.selected = true;
      s.appendChild(opt);
    });
    return s;
  }
  // Runs an action from a dialog's button: busy while it saves, the server's message on a refusal, a reload on success.
  function run(btn, busy, url, body, m) {
    var label = btn.textContent;
    btn.disabled = true; btn.textContent = busy;
    if (m) m.error('');
    return post(url, body).then(function (msg) {
      if (!msg) { window.location.reload(); return ''; }
      btn.disabled = false; btn.textContent = label;
      if (m) m.error(msg);
      return msg;
    });
  }

  // --- The section ---
  function draw() {
    box.textContent = '';
    box.appendChild(el('h2', null, 'Contract')).id = 'contract-title';
    var head = el('p', 'contract-month');
    head.appendChild(document.createTextNode('Maintenance ' + commas(data.maintenance) + ' SP a month' + (data.paid ? ', this month’s paid' : ' (this month’s is paid if a contract is signed in it)') + '.'));
    box.appendChild(head);
    var a = data.active;
    var acts = el('p', 'contract-actions');
    if (a) {
      box.appendChild(activeCard(a));
      var next = button('Next month', 'button', nextMonth);
      next.id = 'contract-next';
      if (a.monthsPaid >= a.months) { next.disabled = true; next.title = a.name + '’s ' + months(a.months) + ' are over: end the contract first.'; }
      acts.appendChild(next);
      var end = button('End contract', 'button button-outline', function () { endContract(a); });
      end.id = 'contract-end';
      acts.appendChild(end);
      var brk = button('Break contract', 'button button-outline danger', function () { breakContract(a); });
      brk.id = 'contract-break';
      acts.appendChild(brk);
    } else {
      box.appendChild(el('p', 'muted', 'No contract in force. Between contracts the command still pays maintenance every month, at its last Contract Scale.'));
      var sign = button('Sign contract', 'button', signContract);
      sign.id = 'contract-sign';
      acts.appendChild(sign);
      var wait = button('Next month', 'button button-outline', nextMonth);
      wait.id = 'contract-next';
      acts.appendChild(wait);
    }
    box.appendChild(acts);
    if (data.past.length) {
      box.appendChild(el('h3', null, 'Earlier contracts'));
      var ul = el('ul', 'contract-past');
      ul.id = 'contract-past';
      data.past.forEach(function (c) {
        var li = el('li');
        li.appendChild(el('b', null, c.name));
        li.appendChild(document.createTextNode((c.employer ? ' for ' + c.employer : '') + ' · ' + c.kind + (c.destination ? ' on ' + c.destination : '') + ' · Scale ' + c.scale + ' · ' + c.signed + (c.ended && c.ended !== c.signed ? ' to ' + c.ended : '')));
        li.appendChild(el('span', 'contract-outcome outcome-' + c.outcome, outcomes[c.outcome] || c.outcome));
        ul.appendChild(li);
      });
      box.appendChild(ul);
    }
  }

  function activeCard(a) {
    var card = el('div', 'panel contract-card');
    card.id = 'contract-active';
    var title = el('div', 'contract-card-head');
    title.appendChild(el('b', 'contract-name', a.name));
    title.appendChild(el('span', 'muted', (a.employer ? 'for ' + a.employer + ' · ' : '') + a.kind + ' · Scale ' + a.scale));
    card.appendChild(title);
    var left = a.months - a.monthsPaid;
    card.appendChild(el('p', 'contract-progress', 'Month ' + Math.min(a.monthsPaid, a.months) + ' of ' + a.months + ' (signed ' + a.signed + ')' +
      (left > 0 ? ' · ' + months(left) + ' left' : ' · its months are over')));
    var dl = el('dl', 'contract-terms');
    a.terms.forEach(function (t) {
      dl.appendChild(el('dt', null, t.name));
      var dd = el('dd', null, t.label);
      if (t.offered !== t.label) dd.appendChild(el('span', 'muted', ' (offered ' + t.offered + ')'));
      dl.appendChild(dd);
    });
    card.appendChild(dl);
    if (a.destination) card.appendChild(el('p', 'contract-trip', 'On ' + a.destination + (a.origin && a.origin !== a.destination ? ' (from ' + a.origin + (data.trackingJumps || a.jumps ? ', ' + jumps(a.jumps) : '') + ')' : '')));
    card.appendChild(el('p', 'muted', 'Base Pay ' + commas(a.basePay) + ' SP a month' + (a.reputationUsed ? ' · ' + a.reputationUsed + ' Reputation used negotiating' : '') + '.'));
    return card;
  }

  // --- Next month ---
  function nextMonth() {
    var a = data.active, items = [], total = 0;
    if (a) {
      items.push({ label: 'Base Pay (' + a.name + ', month ' + (a.monthsPaid + 1) + ' of ' + a.months + ')', value: sp(a.basePay) });
      total += a.basePay;
    }
    items.push({ label: data.nextMonth + ' maintenance', value: sp(-data.maintenance) });
    total -= data.maintenance;
    items.push({ label: 'Warchest', value: commas(data.warchest) + ' → ' + commas(data.warchest + total) + ' SP' });
    Confirm.ask({
      title: 'Move on to ' + data.nextMonth + '?',
      message: a ? 'The month’s maintenance is paid and ' + a.name + '’s Base Pay collected.' : 'Without a contract the command pays its maintenance and collects nothing.',
      items: items, confirmLabel: 'Next month', busyLabel: 'Paying',
      action: function () { return post('/api/hotspots/month/next', '').then(function (msg) { if (!msg) window.location.reload(); return msg; }); }
    });
  }

  // --- End and break ---
  function endContract(a) {
    var m = modal('End ' + a.name + '?');
    var left = a.months - a.monthsPaid;
    if (left > 0) m.body.appendChild(el('p', 'form-note', a.name + ' still has ' + months(left) + ' to run. End it now only if its tracks are done.'));
    m.body.appendChild(el('p', 'muted', 'Whether the contract was a victory is the mission briefing’s to say. A victory raises the Reputation by 1.'));
    var group = el('div', 'contract-outcomes');
    group.setAttribute('role', 'radiogroup');
    var chosen = '';
    [{ v: 'victory', label: 'Victory', note: 'Reputation +1' }, { v: 'completed', label: 'No victory', note: 'Reputation unchanged' }].forEach(function (o) {
      var l = el('label', 'check themed-check');
      var r = document.createElement('input');
      r.type = 'radio'; r.name = 'contract-outcome'; r.value = o.v; r.className = 'themed-box';
      r.addEventListener('change', function () { chosen = o.v; save.disabled = false; });
      l.appendChild(r);
      l.appendChild(document.createTextNode(' ' + o.label + ' '));
      l.appendChild(el('span', 'muted', '(' + o.note + ')'));
      group.appendChild(l);
    });
    m.body.appendChild(group);
    var back = null;
    if (a.returnTo) { // a contract taken at a hiring hall includes the trip back
      var bl = el('label', 'check themed-check contract-return');
      back = document.createElement('input');
      back.type = 'checkbox'; back.className = 'themed-box'; back.id = 'contract-return'; back.checked = true;
      bl.appendChild(back);
      bl.appendChild(document.createTextNode(' Return to ' + a.returnTo + ' '));
      bl.appendChild(el('span', 'muted', '(free: the contract includes the trip back to the hiring hall)'));
      m.body.appendChild(bl);
    }
    var save = button('End contract', 'button');
    save.disabled = true;
    save.addEventListener('click', function () { run(save, 'Ending', '/api/hotspots/contract/end', form({ outcome: chosen, 'return': back && back.checked ? '1' : '' }), m); });
    m.actions.appendChild(save);
    m.actions.appendChild(button('Cancel', '', function () { m.close(); }));
    m.open();
  }

  function breakContract(a) {
    var m = modal('Break ' + a.name + '?', 'danger');
    m.body.appendChild(el('p', null, 'The contract ends at once: no more Base Pay or support. Breaking it costs 3 Reputation.'));
    var l = el('label', 'check themed-check');
    var cb = document.createElement('input');
    cb.type = 'checkbox'; cb.className = 'themed-box'; cb.id = 'contract-escape';
    l.appendChild(cb);
    l.appendChild(document.createTextNode(' Escape clause: the command can field less than two-thirds of its Scale’s BV, so it costs only 1 Reputation'));
    m.body.appendChild(l);
    var save = button('Break contract', 'button danger');
    save.addEventListener('click', function () { run(save, 'Breaking', '/api/hotspots/contract/end', form({ outcome: 'broken', escape: cb.checked ? '1' : '' }), m); });
    m.actions.appendChild(save);
    m.actions.appendChild(button('Cancel', '', function () { m.close(); }));
    m.open();
  }

  // --- Sign contract ---
  // The book's simple contract (p. 25) as the offer to start from: 100% Base Pay, Independent, 50% salvage, Straight/100% support, 100% transport.
  var simple = { base_pay: 7, command: 11, salvage: 8, support: 8, transport: 9 };

  // The negotiation as hotspots.Negotiate works it out: { raised, lowered, sacrifices, reputation, maxRep, capped: [term names], problem }.
  function negotiate(offered, agreed, scale) {
    var n = { raised: 0, lowered: 0, sacrifices: 0, reputation: 0, maxRep: Math.min(Math.max(data.reputation, 0), 2 * scale), capped: [] };
    var sacrificable = 0;
    data.terms.forEach(function (t) {
      var d = agreed[t.key] - offered[t.key];
      if (d > scale) n.capped.push(t.name);
      if (d > 0) n.raised += d;
      if (d < 0) { n.lowered -= d; sacrificable += Math.floor(-d / 2); }
    });
    n.sacrifices = Math.min(n.raised, sacrificable, 2);
    n.reputation = n.raised - n.sacrifices;
    if (n.capped.length) n.problem = 'At Scale ' + scale + ' a term rises at most ' + scale + (scale === 1 ? ' step' : ' steps') + ' above its offer (' + n.capped.join(', ') + ').';
    else if (n.reputation > n.maxRep) n.problem = 'That needs ' + n.reputation + ' Reputation; this contract can use at most ' + n.maxRep + ' (the command’s ' + data.reputation + ', up to 2 × Scale).';
    return n;
  }

  function signContract() {
    var m = modal('Sign a contract', 'contract-sign');
    m.body.appendChild(el('p', 'muted', 'Enter the contract as the hot spot or random contract offers it, then negotiate with the Agreed sliders: Reputation raises terms, and pulling a term down frees steps for others.'));
    var name = document.createElement('input');
    name.type = 'text'; name.maxLength = 60; name.id = 'contract-name'; name.placeholder = 'e.g. Le Blanc Garrison';
    var employer = document.createElement('input');
    employer.type = 'text'; employer.maxLength = 60; employer.id = 'contract-employer'; employer.placeholder = 'e.g. Federated Suns';
    var kind = select([{ value: '', label: 'Choose a type' }].concat(data.types.map(function (t) { return { value: t, label: t }; })), '');
    kind.id = 'contract-kind';
    var length = document.createElement('input');
    length.type = 'number'; length.min = '1'; length.max = String(data.maxMonths); length.value = '3'; length.id = 'contract-months'; length.inputMode = 'numeric';
    var scales = [];
    for (var i = 1; i <= data.maxScale; i++) scales.push({ value: i, label: 'Scale ' + i + ' (' + commas(3000 * i) + ' BV)' });
    var scale = select(scales, Math.max(1, Math.min(data.scale || 1, data.maxScale)));
    scale.id = 'contract-scale';
    var dest = document.createElement('input');
    dest.type = 'text'; dest.id = 'contract-system'; dest.placeholder = 'e.g. Tikonov'; dest.spellcheck = false;
    var names = el('datalist');
    names.id = 'contract-systems';
    dest.setAttribute('list', names.id);
    var grid = el('div', 'contract-fields');
    grid.appendChild(field('Name', name));
    grid.appendChild(field('Employer', employer));
    grid.appendChild(field('Type', kind));
    grid.appendChild(field('Length (months)', length));
    grid.appendChild(field('Contract Scale', scale));
    grid.appendChild(field('Destination system', dest, data.system ? 'The command is at ' + data.systemLabel + '.' : ''));
    grid.appendChild(names);
    m.body.appendChild(grid);
    var trip = el('p', 'contract-trip-plan');
    trip.id = 'contract-trip';
    trip.setAttribute('aria-live', 'polite');
    m.body.appendChild(trip);
    // The destination: a system on the map in the command's era (suggested from the star map's data), and with Tracking Jumps the route there from where the
    // command is, asked of the server as it is typed.
    var known = null, route = null, routeFor = '', routeError = '', asked = 0;
    fetch(data.mapData).then(function (r) { return r.ok ? r.json() : null; }).then(function (D) {
      if (!D) return;
      var era = 0;
      D.eras.forEach(function (e, i) { if (e.key === data.era) era = i; });
      known = {};
      var list = [];
      D.systems.forEach(function (sys) {
        var o = null;
        sys.o.forEach(function (c) { if (c[0] <= era) o = c; });
        if (o && o[1]) { known[sys.n.toLowerCase()] = sys.n; list.push(sys.n); }
      });
      list.sort();
      list.forEach(function (n) { names.appendChild(el('option')).value = n; });
      refresh();
    }).catch(function () {});
    function destName() {
      var v = dest.value.trim();
      return known ? known[v.toLowerCase()] || '' : v;
    }
    function plan() {
      var to = destName();
      if (!data.trackingJumps || !to || to === routeFor) return;
      routeFor = to; route = null; routeError = '';
      var n = ++asked;
      fetch('/api/starmap/route?era=' + encodeURIComponent(data.era) + '&from=' + encodeURIComponent(data.system) + '&to=' + encodeURIComponent(to)).then(function (r) {
        return r.ok ? r.json() : r.text().then(function (t) { throw new Error(t.trim()); });
      }).then(function (rt) { if (n === asked) { route = rt; refresh(); } }, function (e) { if (n === asked) { routeError = e.message || 'No route.'; refresh(); } });
      refresh();
    }

    // The terms: a row each, the step offered (a dropdown, as the contract prints it) and the step agreed on a slider across the term's own rows of the Steps
    // Table. The dashes keep their room on the track but are never landed on (a slider on one is at the real step nearest it),
    // so House to Independent shows the 4 steps it costs. The part of a track out of reach (the cap of one step per Scale, or more than the
    // negotiation power left pays for) is dark, and a slider pulled into it stops at the last step it can. Pulling a term below its offer frees power:
    // each 2 steps given up on one term pay for 1 step elsewhere, at most twice.
    var offered = {}, agreed = {}, rows = {};
    var power = el('div', 'contract-power');
    power.id = 'contract-power';
    power.setAttribute('aria-live', 'polite');
    m.body.appendChild(power);
    var list = el('div', 'contract-terms-edit');
    var head = el('div', 'contract-term contract-term-head');
    ['Term', 'Offered', 'Agreed', ''].forEach(function (h) { head.appendChild(el('span', null, h)); });
    list.appendChild(head);
    data.terms.forEach(function (t) {
      offered[t.key] = agreed[t.key] = simple[t.key];
      var first = t.steps[0].step, last = t.steps[t.steps.length - 1].step;
      var o = select(t.steps.map(function (s) { return { value: s.step, label: s.label }; }), offered[t.key]);
      o.id = 'offered-' + t.key;
      o.setAttribute('aria-label', t.name + ' offered');
      var slider = document.createElement('input');
      slider.type = 'range'; slider.min = first; slider.max = last; slider.step = 1; slider.value = agreed[t.key];
      slider.id = 'agreed-' + t.key;
      slider.setAttribute('aria-label', t.name + ' agreed');
      var track = el('div', 'contract-track');
      var mark = el('span', 'contract-offer-mark');
      mark.title = 'Offered';
      track.appendChild(slider);
      track.appendChild(mark);
      var value = el('div', 'contract-agreed');
      var label = el('b'), delta = el('span', 'contract-delta');
      value.appendChild(label);
      value.appendChild(delta);
      var row = el('div', 'contract-term');
      row.appendChild(el('span', 'contract-term-name', t.name));
      row.appendChild(o);
      var mid = el('div', 'contract-term-slider');
      mid.appendChild(track);
      row.appendChild(mid);
      row.appendChild(value);
      list.appendChild(row);
      rows[t.key] = { row: row, slider: slider, mark: mark, label: label, delta: delta, first: first, last: last, term: t };
      o.addEventListener('change', function () { offered[t.key] = agreed[t.key] = +o.value; refresh(); });
      slider.addEventListener('input', function () {
        var v = +slider.value, prev = agreed[t.key];
        if (!stepOf(t, v)) { // a dash: the nearest real step (a tie stays on the side the term was on), so dragging across dashes never bounces
          var best = prev;
          t.steps.forEach(function (s) {
            var d = Math.abs(s.step - v), b = Math.abs(best - v);
            if (d < b || (d === b && Math.abs(s.step - prev) < Math.abs(best - prev))) best = s.step;
          });
          v = best;
        }
        agreed[t.key] = Math.min(v, reach(t));
        refresh();
      });
    });
    m.body.appendChild(list);
    var summary = el('p', 'contract-negotiation');
    summary.id = 'contract-negotiation';
    var money = el('div', 'contract-money');
    money.id = 'contract-money';
    m.body.appendChild(summary);
    m.body.appendChild(money);
    var save = button('Sign contract', 'button');
    m.actions.appendChild(save);
    m.actions.appendChild(button('Cancel', '', function () { m.close(); }));

    function pct(key) { var s = stepOf(termByKey(key), agreed[key]); return s ? s.percent : 0; }
    // The highest step a term can be agreed at with the others as they are: the cap and the power left decide. When the terms already break the rules (the
    // Scale was lowered after negotiating), a term can only come down.
    function reach(t) {
      var sc = +scale.value;
      for (var i = t.steps.length - 1; i >= 0; i--) {
        var test = Object.assign({}, agreed);
        test[t.key] = t.steps[i].step;
        if (!negotiate(offered, test, sc).problem) return t.steps[i].step;
      }
      return agreed[t.key];
    }
    // Where a step sits along its slider's track, as a fraction (the thumb's half width is allowed for in the CSS).
    function along(r, step) { return r.last === r.first ? 0 : (step - r.first) / (r.last - r.first); }
    function refresh() {
      var sc = +scale.value;
      var n = negotiate(offered, agreed, sc);
      var credits = 0;
      data.terms.forEach(function (t) { credits += Math.floor(Math.max(0, offered[t.key] - agreed[t.key]) / 2); });
      credits = Math.min(credits, 2);
      var total = n.maxRep + credits, left = total - n.raised;
      power.textContent = '';
      power.classList.toggle('spent', left <= 0);
      var big = el('div', 'contract-power-left');
      big.appendChild(el('b', null, String(Math.max(left, 0))));
      big.appendChild(document.createTextNode(' of ' + total + (total === 1 ? ' step' : ' steps') + ' to raise left'));
      power.appendChild(big);
      power.appendChild(el('div', 'muted', n.maxRep + ' from Reputation · ' + credits + ' from sacrifices · up to +' + sc + ' per term'));
      data.terms.forEach(function (t) {
        var r = rows[t.key], d = agreed[t.key] - offered[t.key];
        r.slider.value = agreed[t.key];
        Dom.slider(r.slider, reach(t)); // after the value is set back to the step agreed (a drag past the reach stops there)
        r.label.textContent = stepOf(t, agreed[t.key]).label;
        r.delta.textContent = d > 0 ? '+' + d : d < 0 ? '−' + (-d) : '';
        r.delta.className = 'contract-delta' + (d > 0 ? ' up' : d < 0 ? ' down' : '');
        r.row.classList.toggle('raised', d > 0);
        r.row.classList.toggle('lowered', d < 0);
        r.mark.style.setProperty('--at', along(r, offered[t.key]));
      });
      summary.textContent = '';
      summary.classList.toggle('form-error', !!n.problem);
      summary.hidden = !n.problem;
      if (n.problem) summary.textContent = n.problem;
      var to = destName(), full = data.trackingJumps ? (route ? (50 + 50 * route.jumps) * sc : null) : 300 * sc;
      var transport = full === null ? 0 : Math.ceil(full * (100 - pct('transport')) / 100);
      trip.textContent = '';
      trip.classList.toggle('form-error', !!routeError);
      if (dest.value.trim() && known && !to) trip.textContent = 'There is no system called ' + dest.value.trim() + ' on the map in ' + data.month.split(' ')[1] + '.';
      else if (routeError) trip.textContent = routeError;
      else if (to && data.trackingJumps && route) {
        if (!route.jumps) trip.textContent = 'The command is already at ' + to + ': no jumps.';
        else {
          var via = route.path.slice(1, -1);
          trip.appendChild(el('b', null, jumps(route.jumps)));
          trip.appendChild(document.createTextNode(' from ' + data.systemLabel + ' · ' + route.ly.toFixed(1) + ' LY · ' + travel(route.jumps) + (via.length ? ' · via ' + via.join(', ') : '')));
        }
      } else if (to && data.trackingJumps) trip.textContent = 'Plotting the route…';
      else if (to) trip.textContent = 'The command moves to ' + to + '.';
      var basePay = pct('base_pay') * 500 * sc / 100;
      var maintenance = data.paid ? 0 : 500 * sc;
      // A small ledger: what signing does to the warchest this month, then what every month of the contract brings.
      money.textContent = '';
      money.appendChild(el('div', 'contract-money-head', 'On signing'));
      function line(label, n, text) {
        var r = el('div', 'contract-money-line');
        r.appendChild(el('span', null, label));
        r.appendChild(el('span', 'contract-amount' + (text ? ' muted' : n < 0 ? ' minus' : ' plus'), text || sp(n)));
        money.appendChild(r);
      }
      line(data.trackingJumps ? 'Transport, your share' + (route && route.jumps ? ' (' + jumps(route.jumps) + ')' : '') : 'Transport, your share', -transport,
        full === null ? 'Choose the destination' : transport ? '' : 'Covered by the employer');
      if (maintenance) line(data.month + ' maintenance', -maintenance);
      line(data.month + ' Base Pay', basePay);
      var after = data.warchest - transport - maintenance + basePay;
      var total = el('div', 'contract-money-line contract-money-total');
      total.appendChild(el('span', null, 'Warchest'));
      var t = el('span', 'contract-amount');
      t.appendChild(document.createTextNode(commas(data.warchest) + ' → '));
      t.appendChild(el('b', after < 0 ? 'minus' : null, commas(after) + ' SP'));
      total.appendChild(t);
      money.appendChild(total);
      money.appendChild(el('div', 'contract-money-head', 'Monthly'));
      line('Base Pay', basePay);
      line('Maintenance', -500 * sc);
      var net = basePay - 500 * sc;
      var nl = el('div', 'contract-money-line contract-money-total');
      nl.appendChild(el('span', null, 'Net'));
      var nb = el('span', 'contract-amount');
      nb.appendChild(el('b', net < 0 ? 'minus' : null, (net ? sp(net) : '0 SP') + ' a month'));
      nl.appendChild(nb);
      money.appendChild(nl);
      var len = +length.value;
      save.disabled = !!n.problem || !name.value.trim() || !kind.value || !(len >= 1 && len <= data.maxMonths) || !to || (data.trackingJumps && !route);
      m.error('');
    }
    [name, employer, length].forEach(function (x) { x.addEventListener('input', refresh); });
    dest.addEventListener('input', function () { plan(); refresh(); });
    [kind, scale].forEach(function (x) { x.addEventListener('change', refresh); });
    save.addEventListener('click', function () {
      var body = { name: name.value, employer: employer.value, kind: kind.value, months: length.value, scale: scale.value, system: destName() };
      data.terms.forEach(function (t) { body['offered_' + t.key] = offered[t.key]; body['agreed_' + t.key] = agreed[t.key]; });
      run(save, 'Signing', '/api/hotspots/contract/sign', form(body), m);
    });
    refresh();
    m.open();
    name.focus();
  }

  draw();
})();
