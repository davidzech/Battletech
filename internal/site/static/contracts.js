// A Hot Spots command's contract section on its force page (contracts.go): the campaign month, the contract in force with its terms and months, the ones
// before, and the actions of the life cycle: Sign contract (a dialog: the terms offered and the terms agreed, step by step on the Contract Steps Table, with the
// negotiation checked as it is set: one step up per Scale at most, sacrifices of 2 steps for 1 at most twice, then Reputation up to 2 × Scale), Next month
// (maintenance, Base Pay), End contract (with or without a victory) and Break contract (the escape clause). The server checks it all again; each action
// reloads the page.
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
    head.appendChild(el('b', null, data.month));
    head.appendChild(document.createTextNode(' · maintenance ' + commas(data.maintenance) + ' SP a month' + (data.paid ? ', paid' : ', due')));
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
        li.appendChild(document.createTextNode((c.employer ? ' for ' + c.employer : '') + ' · ' + c.kind + ' · Scale ' + c.scale + ' · ' + c.signed + (c.ended && c.ended !== c.signed ? ' to ' + c.ended : '')));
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
    card.appendChild(el('p', 'muted', 'Base Pay ' + commas(a.basePay) + ' SP a month' + (a.reputationUsed ? ' · ' + a.reputationUsed + ' Reputation used negotiating' : '') + '.'));
    return card;
  }

  // --- Next month ---
  function nextMonth() {
    var a = data.active, items = [], total = 0;
    if (!data.paid) {
      items.push({ label: data.month + ' maintenance', value: sp(-data.maintenance) });
      total -= data.maintenance;
    }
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
    var save = button('End contract', 'button');
    save.disabled = true;
    save.addEventListener('click', function () { run(save, 'Ending', '/api/hotspots/contract/end', form({ outcome: chosen }), m); });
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
    m.body.appendChild(el('p', 'muted', 'Enter the contract as the hot spot or random contract offers it, then negotiate: each point of Reputation raises a term one step, and giving up 2 steps of one term raises another by 1 (at most twice). No term rises more than one step per Scale.'));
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
    var grid = el('div', 'contract-fields');
    grid.appendChild(field('Name', name));
    grid.appendChild(field('Employer', employer));
    grid.appendChild(field('Type', kind));
    grid.appendChild(field('Length (months)', length));
    grid.appendChild(field('Contract Scale', scale, 'BV a track. Sets maintenance, Base Pay and transport.'));
    m.body.appendChild(grid);

    // The terms: a row each with the step offered and the step agreed.
    var offered = {}, agreed = {}, rows = {};
    var table = el('table', 'contract-steps');
    var thead = el('thead');
    var hr = el('tr');
    ['Term', 'Offered', 'Agreed'].forEach(function (h) { hr.appendChild(el('th', null, h)); });
    thead.appendChild(hr);
    table.appendChild(thead);
    var tbody = el('tbody');
    data.terms.forEach(function (t) {
      offered[t.key] = agreed[t.key] = simple[t.key];
      var opts = t.steps.map(function (s) { return { value: s.step, label: s.label + ' (step ' + s.step + ')' }; });
      var o = select(opts, offered[t.key]), a = select(opts, agreed[t.key]);
      o.id = 'offered-' + t.key; a.id = 'agreed-' + t.key;
      o.setAttribute('aria-label', t.name + ' offered');
      a.setAttribute('aria-label', t.name + ' agreed');
      o.addEventListener('change', function () {
        var was = offered[t.key];
        offered[t.key] = +o.value;
        if (agreed[t.key] === was) { agreed[t.key] = offered[t.key]; a.value = o.value; } // an untouched term follows its offer
        refresh();
      });
      a.addEventListener('change', function () { agreed[t.key] = +a.value; refresh(); });
      var tr = el('tr');
      tr.appendChild(el('th', null, t.name));
      var td1 = el('td'); td1.appendChild(o); tr.appendChild(td1);
      var td2 = el('td'); td2.appendChild(a); tr.appendChild(td2);
      tbody.appendChild(tr);
      rows[t.key] = tr;
    });
    table.appendChild(tbody);
    m.body.appendChild(table);
    var summary = el('p', 'contract-negotiation');
    summary.id = 'contract-negotiation';
    var money = el('dl', 'contract-money');
    money.id = 'contract-money';
    m.body.appendChild(summary);
    m.body.appendChild(money);
    var save = button('Sign contract', 'button');
    m.actions.appendChild(save);
    m.actions.appendChild(button('Cancel', '', function () { m.close(); }));

    function pct(key) { var s = stepOf(termByKey(key), agreed[key]); return s ? s.percent : 0; }
    function refresh() {
      var sc = +scale.value;
      var n = negotiate(offered, agreed, sc);
      data.terms.forEach(function (t) { rows[t.key].classList.toggle('over-cap', n.capped.indexOf(t.name) >= 0); });
      summary.textContent = '';
      summary.classList.toggle('form-error', !!n.problem);
      if (n.problem) summary.textContent = n.problem;
      else if (!n.raised) summary.textContent = n.lowered ? 'Terms given up, nothing raised.' : 'The terms as offered.';
      else summary.textContent = n.raised + (n.raised === 1 ? ' step' : ' steps') + ' up: ' + [n.reputation ? n.reputation + ' with Reputation (of ' + n.maxRep + ')' : '', n.sacrifices ? n.sacrifices + ' by sacrifice' : ''].filter(Boolean).join(', ') + '.';
      var transport = 300 * sc * (100 - pct('transport')) / 100;
      var basePay = pct('base_pay') * 500 * sc / 100;
      var maintenance = data.paid ? 0 : 500 * sc;
      money.textContent = '';
      function row(label, value) { money.appendChild(el('dt', null, label)); money.appendChild(el('dd', null, value)); }
      row('Transport (your share)', transport ? sp(-transport) : 'covered by the employer');
      row('Base Pay a month', commas(basePay) + ' SP (maintenance ' + commas(500 * sc) + ' SP)');
      if (maintenance) row(data.month + ' maintenance', sp(-maintenance));
      row(data.month + ' Base Pay', sp(basePay));
      row('Warchest', commas(data.warchest) + ' → ' + commas(data.warchest - transport - maintenance + basePay) + ' SP');
      var len = +length.value;
      save.disabled = !!n.problem || !name.value.trim() || !kind.value || !(len >= 1 && len <= data.maxMonths);
      m.error('');
    }
    [name, employer, length].forEach(function (x) { x.addEventListener('input', refresh); });
    [kind, scale].forEach(function (x) { x.addEventListener('change', refresh); });
    save.addEventListener('click', function () {
      var body = { name: name.value, employer: employer.value, kind: kind.value, months: length.value, scale: scale.value };
      data.terms.forEach(function (t) { body['offered_' + t.key] = offered[t.key]; body['agreed_' + t.key] = agreed[t.key]; });
      run(save, 'Signing', '/api/hotspots/contract/sign', form(body), m);
    });
    refresh();
    m.open();
    name.focus();
  }

  draw();
})();
