// A Hot Spots command's contract section on its force page (contracts.go): the monthly maintenance (the campaign month is over the star map's corner), the contract in force with its terms and months, the ones
// before, the contracts on offer (Find a contract: a dialog of cards, a hot spot of the region each, the hiring hall's random offer of the month first; taken
// ones greyed), and the actions
// of the life cycle: Sign contract (a dialog: the terms offered and the terms agreed, step by step on the Contract Steps Table, within the contract's limits, beside a
// star map of the jump route to the contract's system, with the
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
  // The money rules the server keeps (hotspots.Ledger, ContractMonthPay), for the dialogs' previews: what the command gains goes half to Warchest Debt while
  // there is one, then maintenance and transport come from the warchest and beyond it into debt; a contract's travel months pay Base Pay at the transport
  // percentage for up to a third of its length, then nothing until it begins.
  function settle(warchest, debt, gain, cost) {
    var toDebt = Math.min(Math.ceil(gain / 2), debt);
    debt -= toDebt; warchest += gain - toDebt;
    var paid = Math.min(cost, Math.max(warchest, 0));
    return { warchest: warchest - paid, debt: debt + cost - paid };
  }
  function monthPay(i, travel, length, monthly, travelPay) {
    if (i > travel) return monthly;
    return i <= Math.min(travel, Math.floor(length / 3)) ? travelPay : 0;
  }
  function termByKey(key) { return data.terms.filter(function (t) { return t.key === key; })[0]; }
  function stepOf(term, step) { return term.steps.filter(function (s) { return s.step === step; })[0]; }
  // A term's value against the standard terms (the Steps Table's Step 7): better for the command green with ▲, worse red with ▼ (the arrows drawn by the
  // stylesheet), standard as it is. Sets box's text and class (a new <b> if none is given).
  function stepValue(label, step, box) {
    box = box || el('b');
    var d = step - (data.standard || 7);
    box.textContent = label;
    box.className = 'term-value' + (d > 0 ? ' term-better' : d < 0 ? ' term-worse' : '');
    box.title = d > 0 ? 'Better than standard' : d < 0 ? 'Worse than standard' : 'Standard';
    return box;
  }
  var outcomes = { victory: 'Victory', completed: 'Completed', broken: 'Broken' };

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
    if (data.debt) box.appendChild(debtBanner());
    var a = data.active;
    var acts = el('p', 'contract-actions');
    if (a) {
      var card = activeCard(a);
      box.appendChild(card);
      var under = data.trip && data.trip.length; // under way: the button is the whole trip
      // A guided contract (its tracks are known: a hot spot's brief, or a random contract's rolled tracks) offers the one step that is relevant: Travel on the
      // way, Prepare track when a track is to be fought this month, Next month only when none is, Complete contract once the tracks are over.
      var g = a.guide;
      if (under) {
        var tr = button('Travel', 'button', travelAll);
        tr.id = 'contract-next';
        acts.appendChild(tr);
      } else if (g && g.over) {
        var done = button('Complete contract', 'button', function () { completeContract(a); });
        done.id = 'contract-complete';
        acts.appendChild(done);
      } else if (g && g.now) {
        // A track is to be fought this month: Prepare track (or Go to the one prepared) is the step; nothing else moves the contract on.
        var open = (a.played || []).filter(function (t) { return !t.done; })[0];
        if (open) {
          var go = el('a', 'button', 'Go to Track ' + open.num);
          go.href = open.url;
          go.id = 'track-go';
          acts.appendChild(go);
        } else {
          var prep = button('Prepare track', 'button', function () { prepareTrack(a); });
          prep.id = 'track-prepare';
          acts.appendChild(prep);
          if (g.next.skip) { // a track the attacker may leave alone (Mississauga's Rail Hub and Aeroplex)
            var pass = button('Pass over', 'button button-outline', function () { passTrack(a); });
            pass.id = 'track-pass';
            acts.appendChild(pass);
          }
        }
      } else {
        var next = button('Next month', 'button', nextMonth);
        next.id = 'contract-next';
        if (g && g.next) next.title = 'Track ' + g.next.n + ', ' + g.next.type + ', is in month ' + g.next.month + ' of the contract.';
        if (!g && a.monthsPaid >= a.travel + a.months) { next.disabled = true; next.title = a.name + '’s ' + months(a.months) + ' are over: end the contract first.'; }
        acts.appendChild(next);
      }
      if (!g) {
        var end = button('End contract', 'button button-outline', function () { endContract(a); });
        end.id = 'contract-end';
        acts.appendChild(end);
      }
      var brk = button('Break contract', 'button button-outline danger', function () { breakContract(a); });
      brk.id = 'contract-break';
      acts.appendChild(brk);
      card.appendChild(acts); // inside its panel, as Not under contract's
    } else if (data.journey) {
      // On a journey between contracts: the same panel, saying where to, and Travel the only action.
      var j = data.journey;
      var going = el('div', 'contract-idle contract-journey');
      going.id = 'contract-idle';
      var jstamp = el('div', 'contract-idle-stamp');
      jstamp.appendChild(el('span', 'contract-idle-label', 'Status'));
      jstamp.appendChild(el('b', null, 'En route'));
      going.appendChild(jstamp);
      going.appendChild(el('p', 'contract-idle-cost', (j.kind === 'seafox' ? 'Clan Sea Fox ' + j.service.toLowerCase() + ' passage to ' + j.toLabel + ', in the ' + j.region :
        j.kind === 'return' ? 'Back to ' + j.toLabel + ', the contract’s trip home' : 'To ' + j.toLabel) + ' · month ' + (j.done + 1) + ' of ' + j.months));
      var go = button('Travel', 'button', travelAll);
      go.id = 'contract-next';
      acts.appendChild(go);
      going.appendChild(acts);
      box.appendChild(going);
    } else {
      // Not under contract: a stamped, hazard-striped panel with what waiting costs, and the actions inside it.
      var idle = el('div', 'contract-idle');
      idle.id = 'contract-idle';
      var stamp = el('div', 'contract-idle-stamp');
      stamp.appendChild(el('span', 'contract-idle-label', 'Status'));
      stamp.appendChild(el('b', null, 'Not under contract'));
      idle.appendChild(stamp);
      var cost = el('p', 'contract-idle-cost');
      cost.appendChild(document.createTextNode((data.systemLabel ? 'Waiting at ' + data.systemLabel + ' · ' : '') + 'maintenance '));
      cost.appendChild(el('b', null, commas(data.maintenance) + ' SP'));
      cost.appendChild(document.createTextNode(' a month'));
      if (data.atHall) cost.appendChild(document.createTextNode(data.hallLeft ? ' (the hiring hall’s reduced rate: ' + months(data.hallLeft) + ' of it left)' : ' (the hiring hall’s reduced rate is used up for now)'));
      idle.appendChild(cost);
      // The temporary hires the contract just ended may keep on: those who saw a successful track with the command (p. 32).
      if (data.keep && data.keep.length) {
        var keep = el('div', 'contract-keep');
        keep.id = 'contract-keep';
        keep.appendChild(el('p', 'track-units-head', 'Temporary hires who saw a successful track may join the command for good:'));
        data.keep.forEach(function (k) {
          var row = el('p', 'contract-keep-row');
          row.dataset.hire = k.id;
          row.appendChild(el('b', null, k.unitOnly ? k.unit : k.name));
          row.appendChild(document.createTextNode(k.unitOnly ? ', its unit alone, ' : ', with their ' + k.unit + ', ' ));
          row.appendChild(document.createTextNode(k.price ? commas(k.price) + ' SP ' : 'for nothing '));
          var b = button(k.unitOnly ? 'Keep it' : 'Hire permanently', 'button button-outline', function () {
            Confirm.ask({
              title: k.unitOnly ? 'Keep the ' + k.unit + '?' : 'Hire ' + k.name + ' permanently?',
              message: (k.unitOnly ? 'The ' + k.unit + ' joins the hangar.' : k.name + ' joins the named pilots with the SP their skills need, and the ' + k.unit + ' the hangar.') + (k.note ? ' ' + k.note : ''),
              items: [{ label: 'Cost', value: k.price ? '−' + commas(k.price) + ' SP' : 'nothing' }],
              confirmLabel: k.unitOnly ? 'Keep it' : 'Hire', busyLabel: 'Hiring',
              action: function () { return post('/api/hotspots/hire/keep', form({ contract: k.seq, hire: k.id })).then(function (msg) { if (!msg) window.location.reload(); return msg; }); }
            });
          });
          row.appendChild(b);
          keep.appendChild(row);
        });
        idle.appendChild(keep);
      }
      var find = button('Find a contract', 'button', offerList);
      find.id = 'contract-find';
      acts.appendChild(find);
      if (data.destinations && data.destinations.length) {
        var trav = button('Travel', 'button button-outline', travelDialog);
        trav.id = 'contract-travel';
        acts.appendChild(trav);
      }
      var wait = button('Next month', 'button button-outline', nextMonth);
      wait.id = 'contract-next';
      acts.appendChild(wait);
      idle.appendChild(acts);
      box.appendChild(idle);
    }
    if (data.past.length) {
      box.appendChild(el('h3', null, 'Earlier contracts'));
      var ul = el('ul', 'contract-past');
      ul.id = 'contract-past';
      // A row each, as columns: the outcome, the name over its kind, system and employer, the Scale, the months.
      data.past.forEach(function (c) {
        var li = el('li');
        li.appendChild(el('span', 'contract-outcome outcome-' + c.outcome, outcomes[c.outcome] || c.outcome));
        var what = el('span', 'contract-past-what');
        what.appendChild(el('b', null, c.name));
        var where = c.kind + (c.destination ? ' on ' + c.destination : '');
        var sub = [where === c.name ? '' : where, c.employer].filter(Boolean).join(' · '); // a random contract's name is its kind and system already
        if (sub) what.appendChild(el('span', 'contract-past-sub', sub));
        li.appendChild(what);
        li.appendChild(el('span', 'contract-past-scale', 'Scale ' + c.scale));
        li.appendChild(el('span', 'contract-past-when', c.signed + (c.ended && c.ended !== c.signed ? ' – ' + c.ended : '')));
        ul.appendChild(li);
      });
      box.appendChild(ul);
    }
  }

  // --- The contracts on offer, in a dialog (Find a contract), one scrolling list: the hall's random offer of the month first, then a card per hot spot of the
  // region (its contracts side by side). A hot spot the command took a contract of is greyed, with what came of it. Negotiate closes it for the Sign dialog.
  // An offer's terms on one line, each term's name then its value in bold: Base Pay **110%** · Command **Independent** · ...
  function termLine(steps) {
    var line = el('span', 'contract-offer-terms');
    data.terms.forEach(function (t, i) {
      if (i) line.appendChild(document.createTextNode(' · '));
      var term = line.appendChild(el('span', null, t.name + ' ')); // kept on one line
      term.appendChild(stepValue(stepOf(t, steps[t.key]).label, steps[t.key]));
    });
    return line;
  }
  // A card picked (clicked anywhere but its buttons, or Enter on it) shows its jump route on the map beside the list; the dialog opens with picked (an offer's
  // id, Back from Sign) or the first.
  function offerList(picked) {
    var m = modal('Find a contract', 'contract-offers-dialog');
    m.actions.appendChild(button('Close', '', function () { m.close(); }));
    m.open();
    if (!data.offers || !data.offers.length) { m.body.appendChild(el('p', 'muted', 'No contracts are on offer here.')); return; }
    var map = routeMap(data.offers.filter(function (o) { return o.id === picked; })[0] || data.offers[0]), mapView = null;
    if (map) map.classList.add('contract-offers-map');
    var cards = [];
    function pick(o, card) {
      cards.forEach(function (c) { c.classList.toggle('picked', c === card); c.setAttribute('aria-pressed', c === card ? 'true' : 'false'); });
      if (!map) return;
      map.querySelector('canvas').setAttribute('aria-label', 'The jump route from ' + (data.systemLabel || 'the command') + ' to ' + o.systemLabel);
      if (mapView) mapView.routeTo(o.system);
    }
    var list = el('div', 'contract-offers');
    list.id = 'contract-offers';
    var cue = Dom.scrollCue(list, '.contract-offer');
    data.offers.forEach(function (o) {
      var card = el('article', 'panel contract-offer contract-offer-' + o.kind + (o.done ? ' done' : ''));
      card.dataset.offer = o.id;
      if (map) {
        card.tabIndex = 0;
        card.setAttribute('role', 'button');
        card.setAttribute('aria-label', 'Show the route to ' + o.name);
        card.addEventListener('click', function (e) { if (!e.target.closest('button')) pick(o, card); });
        card.addEventListener('keydown', function (e) { if (e.target === card && (e.key === 'Enter' || e.key === ' ')) { e.preventDefault(); pick(o, card); } });
      }
      cards.push(card);
      var head = el('header', 'contract-offer-head');
      head.appendChild(el('span', 'contract-offer-tag', o.kind === 'random' ? 'Random contract · monthly' : 'Hot spot'));
      head.appendChild(el('h3', null, o.name));
      var where = [o.planet ? o.planet + ' (' + o.systemLabel + ')' : o.systemLabel];
      if (o.terrain) where.push(o.terrain);
      if (o.tracks) where.push(o.tracks + (o.tracks === '1' ? ' track' : ' tracks'));
      if (o.jumps != null) where.push(o.jumps ? jumps(o.jumps) + ' away' : 'here');
      head.appendChild(el('p', 'muted contract-offer-where', where.join(' · ')));
      card.appendChild(head);
      if (o.loot) card.appendChild(el('p', 'contract-offer-note', 'Loot: ' + o.loot + ' · Defender: ' + o.defender));
      if (o.note) card.appendChild(el('p', 'muted contract-offer-note', o.note));
      if (o.done) card.appendChild(el('p', 'contract-offer-done', 'Taken: ' + o.done));
      var sides = el('div', 'contract-offer-sides');
      o.contracts.forEach(function (ct) {
        var side = el('div', 'contract-offer-side');
        side.appendChild(el('b', 'contract-name', ct.name));
        if (o.kind !== 'random') side.appendChild(el('span', 'contract-number', 'Contract #' + ct.id));
        var who = el('span', 'contract-offer-who');
        who.appendChild(el('span', 'contract-offer-employer', ct.employer));
        who.appendChild(document.createTextNode(' · ' + ct.type + ' · ' + months(ct.months) + (ct.side ? ' · as ' + ct.side : '')));
        side.appendChild(who);
        side.appendChild(termLine(ct.offered));
        var needs = [];
        if (ct.scale) needs.push('Contract Scale ' + ct.scale);
        if (ct.minBV) needs.push('at least ' + commas(ct.minBV) + ' BV of units');
        if (needs.length) side.appendChild(el('span', 'contract-offer-needs', 'Needs ' + needs.join(' and ') + '.'));
        if (!o.done) {
          var take = button('Negotiate', 'button button-outline', function () { m.close(); signContract(o, ct); });
          take.dataset.contract = ct.id;
          side.appendChild(take);
        }
        sides.appendChild(side);
      });
      card.appendChild(sides);
      card.appendChild(el('p', 'muted contract-offer-source', o.source));
      if (o.kind !== 'random' && !list.querySelector('.contract-offer-hotspot')) list.appendChild(el('h3', 'contract-offers-head', 'Hot spots'));
      list.appendChild(card);
    });
    var left = m.body;
    if (map) {
      var cols = el('div', 'contract-offers-cols');
      left = el('div', 'contract-offers-left');
      cols.appendChild(left);
      cols.appendChild(map);
      m.body.appendChild(cols);
      m.dlg.classList.add('with-map');
    }
    left.appendChild(cue.wrap);
    left.appendChild(cue.more);
    var first = cards.filter(function (c) { return c.dataset.offer === picked; })[0] || cards[0];
    pick(data.offers[cards.indexOf(first)], first);
    if (picked) first.scrollIntoView({ block: 'nearest' });
    requestAnimationFrame(cue.update);
    if (map) mapView = StarMap.mount(map);
  }

  // Warchest Debt (p. 36): what it is, since when, what it blocks, and Pay debt (from the warchest, as much as it holds).
  function debtBanner() {
    var d = el('div', 'contract-debt');
    d.id = 'contract-debt';
    var head = el('p', 'contract-debt-head');
    head.appendChild(el('span', 'contract-debt-label', 'Warchest Debt'));
    head.appendChild(el('b', null, commas(data.debt) + ' SP'));
    head.appendChild(el('span', 'contract-debt-since', 'since ' + data.debtSince + ' · ' + months(data.debtMonths) + ' of ' + data.debtLimit + ' before it costs Reputation'));
    d.appendChild(head);
    d.appendChild(el('p', 'contract-debt-note', 'Half of all SP gained goes to it. No purchases, repairs or pilot improvements until it is paid.'));
    if (data.warchest > 0) {
      var paid = Math.min(data.warchest, data.debt);
      var pay = button('Pay ' + commas(paid) + ' SP', 'button button-outline', function () {
        Confirm.ask({ title: 'Pay ' + commas(paid) + ' SP of the debt?', items: [{ label: 'Warchest', value: commas(data.warchest) + ' → ' + commas(data.warchest - paid) + ' SP' }, { label: 'Warchest Debt', value: commas(data.debt) + ' → ' + commas(data.debt - paid) + ' SP' }],
          confirmLabel: 'Pay debt', busyLabel: 'Paying',
          action: function () { return post('/api/hotspots/debt/pay', '').then(function (msg) { if (!msg) window.location.reload(); return msg; }); } });
      });
      pay.id = 'contract-pay-debt';
      d.appendChild(pay);
    }
    return d;
  }

  function activeCard(a) {
    var card = el('div', 'panel contract-card contract-under');
    card.id = 'contract-active';
    // Under contract: the Not under contract panel's counterpart, stamped the same, framed solid rather than striped.
    var stamp = el('div', 'contract-idle-stamp');
    stamp.appendChild(el('span', 'contract-idle-label', 'Status'));
    stamp.appendChild(el('b', null, 'Under contract'));
    card.appendChild(stamp);
    // The contract's heading: its number, its name, who it is for; then how far along it is, as a bar of its months and a line.
    var title = el('div', 'contract-card-head');
    if (a.number) title.appendChild(el('span', 'contract-number', 'Contract #' + a.number));
    title.appendChild(el('b', 'contract-name', a.name));
    title.appendChild(el('span', 'muted contract-card-for', (a.employer ? 'for ' + a.employer + ' · ' : '') + a.kind + ' · Scale ' + a.scale));
    card.appendChild(title);
    var left = a.travel + a.months - a.monthsPaid;
    // A segment a month of the contract. A trip's months all go at once (Travel), so its bar measures nothing: a moving run says it is under way.
    var travelling = a.monthsPaid <= a.travel, paid = a.monthsPaid - a.travel;
    if (!travelling) {
      var bar = el('div', 'contract-months');
      bar.setAttribute('role', 'group');
      bar.setAttribute('aria-label', paid + ' of ' + a.months + ' months');
      for (var mi = 1; mi <= a.months; mi++) {
        var seg = el('span', mi <= paid ? 'done' : '');
        seg.tabIndex = 0;
        seg.dataset.tip = ((a.contractMonths || [])[mi - 1] || 'Month ' + mi) + (mi <= paid ? ' (paid)' : '');
        bar.appendChild(seg);
      }
      card.appendChild(bar);
    } else {
      var moving = el('div', 'contract-transit');
      moving.setAttribute('aria-hidden', 'true');
      card.appendChild(moving);
    }
    var along = el('p', 'contract-progress' + (travelling ? ' contract-travelling' : ''));
    if (travelling) along.appendChild(document.createTextNode('Travelling: ' + months(a.travel) + ' · then ' + months(a.months) + ' of contract'));
    else along.appendChild(document.createTextNode('Month ' + Math.min(a.monthsPaid - a.travel, a.months) + ' of ' + a.months + (left > 0 ? ' · ' + months(left) + ' left' : ' · final month')));
    along.appendChild(el('span', 'muted contract-signed', 'Signed ' + a.signed + (a.travel ? ', after ' + months(a.travel) + ' of travel' : '')));
    card.appendChild(along);
    if (a.defers) card.appendChild(el('p', 'form-note contract-deferred', 'Maintenance deferred until the contract ends: ' + commas(a.deferred || 0) + ' SP so far, paid after the piracy payment.'));
    var dl = el('dl', 'contract-terms');
    a.terms.forEach(function (t) {
      dl.appendChild(el('dt', null, t.name));
      var dd = el('dd');
      dd.appendChild(stepValue(t.label, t.step));
      if (t.offered !== t.label) dd.appendChild(el('span', 'muted', ' (offered ' + t.offered + ')'));
      dl.appendChild(dd);
    });
    card.appendChild(dl);
    if (a.destination) card.appendChild(el('p', 'contract-trip', (a.monthsPaid <= a.travel ? 'En route to ' : 'On ') + a.destination + (a.origin && a.origin !== a.destination ? ' (from ' + a.origin + (data.trackingJumps || a.jumps ? ', ' + jumps(a.jumps) : '') + ')' : '')));
    card.appendChild(el('p', 'muted', 'Base Pay ' + commas(a.basePay) + ' SP a month' + (a.travel ? ' (travelling: ' + (a.travelPaid ? commas(a.travelPay) + ' SP for ' + (a.travelPaid === a.travel ? 'each month' : 'the first ' + months(a.travelPaid)) + (a.travelPaid < a.travel ? ', then nothing' : '') : 'nothing') + ')' : '') +
      (a.reputationUsed ? ' · ' + a.reputationUsed + ' Reputation used negotiating' : '') + '.'));
    card.appendChild(trackList(a));
    return card;
  }

  // A contract's tracks: a random contract's as rolled when it was signed, month by month, this month's marked; a hot spot's are its mission brief's. Then the
  // tracks prepared and fought (each links to its page), and Prepare track, with the Command Complications roll to make before each.
  function trackList(a) {
    var wrap = el('div', 'contract-tracks');
    wrap.id = 'contract-tracks';
    wrap.appendChild(el('h4', null, 'Tracks'));
    if (a.scheduled) { // a hot spot's brief: its tracks as they stand, those decided by tracks to come marked so
      if (a.loot) wrap.appendChild(el('p', 'muted', 'Target: ' + a.destination + ' · Loot: ' + a.loot + ' · Defender: ' + a.opforFaction));
      if (a.loot && a.lootNote) wrap.appendChild(el('p', 'muted', a.lootNote));
      if (!a.tracks || !a.tracks.length) wrap.appendChild(el('p', 'muted', 'None: the contract passes without a fight.'));
      else {
        var sl = el('ol', 'contract-track-list contract-schedule');
        sl.id = 'contract-schedule';
        a.tracks.forEach(function (t) {
          var li = el('li', t.done ? 'past done' : t.next ? 'now' : null);
          li.appendChild(el('span', 'contract-track-month', t.month));
          li.appendChild(el('b', null, t.pending ? 'Track ' + t.n + ': decided by the tracks before it' : t.type));
          if (!t.pending) li.appendChild(el('span', 'contract-track-role role-' + (t.role || 'choice').toLowerCase(), t.role || 'Your choice'));
          if (t.optional) li.appendChild(el('span', 'contract-track-tag', 'May be declined'));
          if (t.passed) li.appendChild(el('span', 'contract-track-tag', 'Passed over'));
          else if (t.skip && !t.done) li.appendChild(el('span', 'contract-track-tag', 'May be passed over'));
          if (t.scale) li.appendChild(el('span', 'contract-track-tag', 'Scale ' + t.scale));
          if (t.carry) li.appendChild(el('span', 'contract-track-tag', 'No repairs before it'));
          if (t.next) li.appendChild(el('span', 'contract-track-now', 'Next'));
          if (t.note && !t.done) li.appendChild(el('p', 'muted contract-track-note', t.note));
          sl.appendChild(li);
        });
        wrap.appendChild(sl);
      }
      if (a.victoryNote) wrap.appendChild(el('p', 'muted contract-victory-rule', a.victoryNote + (a === data.active ? ' So far: ' + (a.victory ? 'a victory.' : 'no victory.') : '')));
    } else if (!a.tracksRolled) {
      wrap.appendChild(el('p', 'muted', a.brief ? (a.briefTracks ? a.briefTracks + (a.briefTracks === '1' ? ' track' : ' tracks') + ', as' : 'As') + ' the mission brief sets them (' + a.brief + ').' : 'As the contract sets them.'));
    } else if (!a.tracks || !a.tracks.length) {
      wrap.appendChild(el('p', 'muted', 'None: the contract passes without a fight.'));
    } else {
      var ol = el('ol', 'contract-track-list');
      a.tracks.forEach(function (t) {
        var li = el('li', t.now ? 'now' : t.past ? 'past' : null);
        li.appendChild(el('span', 'contract-track-month', t.month));
        li.appendChild(el('b', null, t.type));
        li.appendChild(el('span', 'contract-track-role role-' + t.role.toLowerCase(), t.role));
        if (t.now) li.appendChild(el('span', 'contract-track-now', 'This month'));
        ol.appendChild(li);
      });
      wrap.appendChild(ol);
    }
    var played = a.played || [];
    if (played.length) {
      var ul = el('ul', 'contract-played');
      ul.id = 'contract-played';
      played.forEach(function (t) {
        var li = el('li', t.done ? 'done' : 'open');
        var link = el('a', 'contract-played-name', 'Track ' + t.num + ': ' + t.name);
        link.href = t.url;
        li.appendChild(link);
        li.appendChild(el('span', 'muted', t.kind + (t.role ? ' · ' + t.role : '') + ' · Scale ' + t.scale + ' · ' + t.month));
        li.appendChild(el('span', 'contract-played-state' + (t.done ? '' : ' live'), t.done ? t.result + (t.warchest ? ', ' + sp(t.warchest) : '') : 'Prepared'));
        ul.appendChild(li);
      });
      wrap.appendChild(ul);
    }
    if (a === data.active && a.monthsPaid > a.travel && !a.guide) { // a guided contract's step is in its action row
      var open = played.filter(function (t) { return !t.done; })[0];
      var p = el('p', 'contract-track-actions');
      if (open) {
        var go = el('a', 'button', 'Go to Track ' + open.num);
        go.href = open.url;
        go.id = 'track-go';
        p.appendChild(go);
      } else {
        var prep = button('Prepare track', 'button', function () { prepareTrack(a); });
        prep.id = 'track-prepare';
        p.appendChild(prep);
      }
      wrap.appendChild(p);
    }
    return wrap;
  }

  // Prepare track, a wizard: the OpFor (its MekBay link, which the site reads and copies), the track's special rules (a guided contract says which track it is
  // and the command's role; the Scale and any temporary hires are chosen here), the Command Complications (the command's rolled with the dice, the OpFor's made
  // by the site) and a review. It opens the track's page.
  // Prepare track's state is kept in the tab's session storage while the wizard is open, so a reload reopens it where the players were (its rolled OpFor,
  // pasted link, fields, hires and complications rolls). Cancel, closing it, and preparing the track forget it.
  function prepKey(a) { var g = a.guide && a.guide.next; return 'bt-prepare-track:' + box.dataset.campaign + ':' + a.seq + ':' + (g ? g.n : '-'); }
  function loadPrep(a) {
    try { var v = JSON.parse(sessionStorage.getItem(prepKey(a)) || 'null'); return v && typeof v === 'object' ? v : null; } catch (e) { return null; }
  }
  // The rolled OpFor outlives the wizard: closing or cancelling it and opening Prepare track again shows the same force, and only Reroll (or a new Scale) rolls
  // another. It is kept in the browser, by track, until the track is prepared.
  function keptKey(a) { return prepKey(a).replace('bt-prepare-track:', 'bt-prepare-opfor:'); }
  function loadKept(a) {
    try {
      var v = JSON.parse(localStorage.getItem(keptKey(a)) || 'null');
      return v && typeof v === 'object' && v.gen && v.gen.units && v.gen.link ? v : null;
    } catch (e) { return null; }
  }
  function prepareTrack(a, saved) {
    var m = modal('Prepare track', 'track-prepare-dialog');
    var title = m.dlg.querySelector('h2');
    var now = (a.tracks || []).filter(function (t) { return a.scheduled ? t.next : t.now; })[0];
    var g = a.guide, guided = g && g.next, gt = guided ? g.next : null, comp = guided && g.complications ? g.complications : null;
    var name = document.createElement('input');
    name.type = 'text'; name.maxLength = 60; name.id = 'track-name'; name.placeholder = now ? now.type : 'The book’s track name';
    var kind = document.createElement('input');
    kind.type = 'text'; kind.maxLength = 40; kind.id = 'track-kind'; kind.value = now ? now.type : '';
    var role = select([{ value: 'Attacker', label: 'Attacker' }, { value: 'Defender', label: 'Defender' }, { value: '', label: 'Neither' }], now ? now.role : 'Attacker');
    role.id = 'track-role';
    var scales = [], only = guided ? gt.scale : a.special === 'duels' ? 1 : now && now.scale;
    for (var i = 1; i <= a.scale; i++) if (!only || i === only) scales.push({ value: i, label: 'Scale ' + i + ' · ' + commas((data.trackBV || 3500) * i) + ' BV, ' + 3 * i + ' units' });
    var scale = select(scales, only || a.scale);
    scale.id = 'track-scale';
    var link = document.createElement('input');
    link.type = 'url'; link.className = 'wide'; link.id = 'track-opfor'; link.placeholder = 'https://mekbay.com/?instance=… or a Share link';
    // The OpFor is a random one the site builds for the track (shown as unit rows, with Reroll), or a pasted MekBay link.
    var op = { mode: 'random', gen: null, busy: false, error: '' };
    saved = saved || null;
    var keep = true; // false once the wizard is closed or the track prepared: nothing is saved after that
    function persist() {
      if (!keep) return;
      try {
        if (op.gen) localStorage.setItem(keptKey(a), JSON.stringify({ gen: op.gen, scale: scale.value })); else localStorage.removeItem(keptKey(a));
        sessionStorage.setItem(prepKey(a), JSON.stringify({ at: at, mode: op.mode, gen: op.gen, link: link.value, scale: scale.value, name: name.value, kind: kind.value, role: role.value,
          hires: hireBoxes.filter(function (cb) { return cb.checked; }).map(function (cb) { return cb.value; }), rolled: rolled,
          terrain: { rolls: terr.rolls, scale: terr.scale } }));
      } catch (e) { /* storage full or off: the wizard just isn't kept */ }
    }
    function forget() { keep = false; try { sessionStorage.removeItem(prepKey(a)); } catch (e) { /* nothing kept */ } }
    m.dlg.addEventListener('close', forget);
    if (saved) {
      op.mode = saved.mode === 'link' ? 'link' : 'random';
      if (saved.gen && saved.gen.units && saved.gen.link) op.gen = saved.gen;
      link.value = typeof saved.link === 'string' ? saved.link : '';
      if (saved.scale && Array.prototype.some.call(scale.options, function (o) { return o.value === String(saved.scale); })) scale.value = String(saved.scale);
      if (typeof saved.name === 'string') name.value = saved.name.slice(0, 60);
      if (typeof saved.kind === 'string' && !guided) kind.value = saved.kind.slice(0, 40);
      if (typeof saved.role === 'string' && Array.prototype.some.call(role.options, function (o) { return o.value === saved.role; })) role.value = saved.role;
    }
    if (!saved) { // opened afresh: the OpFor rolled last time for this track, if any, at its Scale
      var kept = loadKept(a);
      if (kept && Array.prototype.some.call(scale.options, function (o) { return o.value === String(kept.scale); })) { op.gen = kept.gen; scale.value = String(kept.scale); }
    }
    function opforValue() { return op.mode === 'random' ? (op.gen ? op.gen.link : '') : link.value.trim(); }
    function rollOpFor(redraw) {
      op.busy = true; op.error = '';
      redraw();
      updateNext();
      fetch('/api/hotspots/track/opfor', {
        method: 'POST', headers: { 'Content-Type': 'application/x-www-form-urlencoded' }, credentials: 'same-origin',
        body: 'campaign=' + encodeURIComponent(box.dataset.campaign) + '&scale=' + encodeURIComponent(scale.value)
      }).then(function (res) {
        if (res.ok) return res.json();
        return res.text().then(function (t) { throw new Error(t.trim() || 'Could not roll an OpFor.'); });
      }).then(function (g) { op.gen = g; }, function (e) { op.gen = null; op.error = e.message === 'Failed to fetch' ? 'Could not reach the server.' : e.message; })
        .then(function () { op.busy = false; redraw(); updateNext(); persist(); });
    }
    var hireBoxes = [];
    var rolled = []; // the command's complications rolls, each the dice's total
    if (saved && Array.isArray(saved.rolled)) saved.rolled.forEach(function (n, k) { n = parseInt(n, 10); if (n > 0 && n <= 12) rolled[k] = n; });
    // The track's terrain: the rolls made (each the dice's total, in the order the rules ask for them), and what the server's rules say of them.
    var terr = { rolls: [], state: null, scale: null, error: '' };
    if (saved && saved.terrain && Array.isArray(saved.terrain.rolls)) {
      terr.rolls = saved.terrain.rolls.map(function (n) { return parseInt(n, 10); }).filter(function (n) { return n > 0 && n <= 12; });
      terr.scale = String(saved.terrain.scale);
    }
    var typeText = guided ? gt.type : '';
    var roleText = guided ? gt.role || '' : '';

    // The OpFor as the review shows it: a Share link's name and units, else just that a MekBay link is set.
    function opforText() {
      if (op.mode === 'random') return op.gen ? op.gen.name + ' · ' + op.gen.units.length + ' units · ' + commas(op.gen.bv) + ' BV' : 'No OpFor yet';
      var v = link.value.trim(), u;
      try { u = new URL(v); } catch (e) { return v; }
      var n = u.searchParams.get('name'), units = u.searchParams.get('units');
      var count = units ? units.split(/[|,]/).filter(function (x) { return /^[0-9a-f-]{20,}/.test(x.replace(/^.*~/, '')); }).length : 0;
      if (n || count) return (n || 'MekBay force') + (count ? ' · ' + count + ' units' : '');
      return 'MekBay force, read when the track is prepared';
    }

    function leadLine() {
      var lead = el('p', 'track-guided');
      lead.appendChild(el('b', null, 'Track ' + gt.n + ': ' + gt.type));
      lead.appendChild(document.createTextNode(' · ' + (gt.role || 'your choice of role') + (gt.scale ? ' · Scale ' + gt.scale : '')));
      return lead;
    }

    var steps = [];
    var prog = null; // the progress bar and count under the step shown
    steps.push({ title: 'OpFor', render: function redrawStep(body) {
      // Redrawn on its own (without a body) when its mode changes or a roll arrives: not over a later step, and keeping the progress bar.
      if (!body && at !== 0) return;
      var redrawn = !body;
      body = body || m.body;
      body.textContent = '';
      if (guided) body.appendChild(leadLine());
      // The two ways to get an OpFor, as the start wizard's option rows.
      var modes = el('div', 'wiz-option-list track-opfor-modes');
      modes.setAttribute('role', 'radiogroup');
      modes.setAttribute('aria-label', 'OpFor');
      [['random', 'Random OpFor', 'The site rolls a force for the track: its BV, units and crews\u2019 skills are set by the track.'],
       ['link', 'Paste a MekBay link', 'Build the force in MekBay yourself, or use its Share link.']].forEach(function (x) {
        var on = op.mode === x[0];
        var row = el('button', 'option-row' + (on ? ' active' : ''));
        row.type = 'button';
        row.setAttribute('role', 'radio');
        row.setAttribute('aria-checked', on ? 'true' : 'false');
        row.dataset.mode = x[0];
        var text = el('span', 'option-text');
        text.appendChild(el('b', null, x[1]));
        text.appendChild(el('span', 'option-sub', x[2]));
        row.appendChild(text);
        row.addEventListener('click', function () {
          if (op.mode === x[0]) return;
          op.mode = x[0];
          if (op.mode === 'random' && !op.gen && !op.busy) rollOpFor(redrawStep); else redrawStep();
          updateNext();
        });
        modes.appendChild(row);
      });
      body.appendChild(modes);
      if (scales.length > 1) {
        scale.onchange = function () { if (op.mode !== 'random') return; op.gen = null; rollOpFor(redrawStep); updateNext(); };
        body.appendChild(field('Track Scale', scale, 'Up to the Contract Scale, agreed by the players: ' + commas(data.trackBV || 3500) + ' BV and 3 units a Scale.'));
      }
      if (op.mode === 'random') {
        if (op.busy) body.appendChild(el('p', 'muted', 'Rolling\u2026'));
        else if (op.error) body.appendChild(el('p', 'form-error', op.error));
        else if (op.gen) {
          var head = el('div', 'track-opfor-head');
          var sum = el('p', 'track-opfor-sum');
          sum.appendChild(el('b', null, op.gen.name));
          sum.appendChild(document.createTextNode(' \u00b7 ' + commas(op.gen.bv) + ' of ' + commas(op.gen.maxBV) + ' BV \u00b7 ' + op.gen.units.length + ' of ' + op.gen.maxUnits + ' units'));
          head.appendChild(sum);
          var again = el('button', 'op-icon op-refresh');
          again.type = 'button'; again.id = 'track-opfor-reroll';
          again.title = 'Reroll the OpFor'; again.setAttribute('aria-label', 'Reroll the OpFor');
          again.innerHTML = Dom.REFRESH_ICON; // a constant, never data
          again.addEventListener('click', function () { rollOpFor(redrawStep); updateNext(); });
          head.appendChild(again);
          body.appendChild(head);
          body.appendChild(ForceList.build(op.gen.units));
        }
        if (!op.gen && !op.busy && !op.error) rollOpFor(redrawStep);
      } else {
        body.appendChild(el('p', 'muted', 'Build the OpFor ' + (guided ? 'this track sets' : 'the book\u2019s track sets') + ' in MekBay and paste its link, or the link its Share button gives: the site copies it into the battle, so later changes in MekBay don\u2019t reach it.'));
        body.appendChild(field('OpFor link', link));
        link.oninput = updateNext;
        setTimeout(function () { link.focus(); }, 0);
      }
      if (redrawn && prog) body.appendChild(prog);
    }, ready: function () {
      if (op.mode === 'random') return op.gen && !op.busy ? true : op.error || 'Rolling the OpFor.';
      return !!link.value.trim() || 'Paste the OpFor\u2019s MekBay link.';
    } });

    steps.push({ title: 'Special rules', render: function (body) {
      if (guided) body.appendChild(leadLine());
      else {
        body.appendChild(field('Name', name, 'As the book names the track (optional).'));
        body.appendChild(field('Type', kind));
        body.appendChild(field('Your role', role));
      }
      if (guided && gt.note) body.appendChild(el('p', 'track-line', gt.note));
      if (guided && gt.optional) body.appendChild(el('p', 'track-line', 'The side may decline this track, which ends the contract’s tracks.'));
      var carry = (a.tracks || []).filter(function (t) { return t.next && t.carry; })[0];
      if (carry) body.appendChild(el('p', 'track-line', 'No repairs or rearming before this track.'));
      body.appendChild(el('p', 'track-line', 'Scale ' + scale.value + ': up to ' + commas((data.trackBV || 3500) * scale.value) + ' BV and ' + 3 * scale.value + ' units, with at most 4 named pilots.'));
      // The hot spot's temporary hires for this side: each a named pilot of the track's 4 with their own unit, its BV off the limit; a group (the Twins) is one box.
      if (a.hires && a.hires.length) {
        var hl = el('div', 'track-hires');
        hl.id = 'track-hires-pick';
        hl.appendChild(el('h3', 'track-hires-head', 'Temporary hires'));
        hl.appendChild(el('p', 'track-line', 'Each takes one of the 4 named pilots’ places, and your own units must stay under ' + commas(2000) + ' BV a Scale, unless you hired in an earlier track of this contract.'));
        var seen = {};
        if (!hireBoxes.length) {
          a.hires.forEach(function (h) {
            if (h.group && seen[h.group]) return;
            if (h.group) seen[h.group] = true;
            var cb = document.createElement('input');
            cb.type = 'checkbox'; cb.className = 'themed-box'; cb.value = h.id; cb.dataset.hire = h.id;
            cb.checked = !!(saved && Array.isArray(saved.hires) && saved.hires.indexOf(h.id) >= 0);
            cb.addEventListener('change', persist);
            hireBoxes.push(cb);
          });
          seen = {};
        }
        var k = 0;
        a.hires.forEach(function (h) {
          if (h.group && seen[h.group]) return;
          var members = h.group ? a.hires.filter(function (o) { return o.group === h.group; }) : [h];
          if (h.group) seen[h.group] = true;
          var l = el('label', 'check themed-check track-hire');
          l.appendChild(hireBoxes[k++]);
          var txt = el('span', 'track-hire-text');
          txt.appendChild(el('b', null, members.map(function (o) { return o.name; }).join(' and ')));
          txt.appendChild(el('span', 'track-hire-detail', members.map(function (o) { return o.unit + ' · ' + o.gunnery + '/' + o.piloting + ' · ' + commas(o.bv) + ' BV' + (o.abilities ? ' · ' + o.abilities.join(', ') : ''); }).join(' + ')));
          txt.appendChild(el('span', 'track-hire-detail', h.pay + (h.note ? ' · ' + h.note : '')));
          l.appendChild(txt);
          hl.appendChild(l);
        });
        body.appendChild(hl);
      }
    }, ready: function () { return !!guided || !!kind.value.trim() || 'Name the track’s type.'; } });

    if (comp) {
      function modText(mod) { return mod ? (mod > 0 ? '+' : '−') + Math.abs(mod) : ''; }
      steps.push({ title: 'Complications', render: function (body) {
        if (comp.you) body.appendChild(el('p', 'track-line', 'Roll ' + comp.dice + modText(comp.modifier) + ' before the track' + (comp.you > 1 ? ', ' + comp.you + ' times' : '') + '.' + (comp.note ? ' ' + comp.note : '')));
        else if (comp.note) body.appendChild(el('p', 'track-line', comp.note));
        if (comp.opforRolls && comp.opforRolls.length) body.appendChild(el('p', 'track-line', 'The OpFor rolls ' + comp.opforDice + modText(comp.opforModifier) + ' (' + comp.opforCommand + ' command rights, the other side’s terms or the standard terms), and the site rolls for it.'));
        function look(table, total) {
          var found = null;
          (table || []).forEach(function (r) { if (total >= r.from && (!r.to || total <= r.to)) found = r; });
          if (!found && table && table.length) found = total < table[0].from ? table[0] : table[table.length - 1];
          return found;
        }
        function row(label, key, total, dice, mod, table, locked) {
          var two = dice === '2D6';
          var r = el('div', 'complication-roll');
          var head = el('div', 'complication-head');
          var text = el('p', 'complication-text');
          function show(sum) {
            var f = look(table, sum + mod);
            text.textContent = f ? f.text : '';
            text.hidden = !f;
            text.classList.toggle('none', !!f && /^No complication/.test(f.text));
          }
          head.appendChild(el('span', 'complication-who', label));
          head.appendChild(Dice.check({
            label: 'Roll', name: label, count: two ? 2 : 1, title: 'Roll ' + dice + modText(mod),
            dice: total ? (two ? [Math.max(1, total - 6), total - Math.max(1, total - 6)] : [total]) : null, fixed: false,
            result: function (sum) { return { label: mod ? 'Result ' + (sum + mod) + ' (' + sum + modText(mod) + ')' : 'Result ' + sum, kind: 'warn' }; },
            onResult: function (d, sum) { rolled[key] = sum; show(sum); updateNext(); persist(); }
          }));
          if (locked) head.appendChild(el('span', 'muted complication-auto', 'rolled by the site'));
          r.appendChild(head);
          r.appendChild(text);
          show(total || 0);
          if (!total) text.hidden = true;
          return r;
        }
        var wrap = el('div', 'complication-rolls');
        wrap.id = 'track-complications';
        for (var k = 0; k < comp.you; k++) wrap.appendChild(row(comp.you > 1 ? 'You, roll ' + (k + 1) : 'You', k, rolled[k] || 0, comp.dice, comp.modifier, comp.table, false));
        (comp.opforRolls || []).forEach(function (t, k) { wrap.appendChild(row((comp.opforRolls.length > 1 ? 'OpFor, roll ' + (k + 1) : 'OpFor'), 'o' + k, t, comp.opforDice, comp.opforModifier, comp.opforTable, true)); });
        body.appendChild(wrap);
      }, ready: function () {
        for (var k = 0; k < comp.you; k++) if (!rolled[k]) return 'Roll the Command Complications.';
        return true;
      } });
    }

    if (a.terrain) steps.push({ title: 'Terrain', render: function (body) {
      var plan = a.terrain;
      // The Scale decides how many mapsheets there are, so rolls made for another Scale are forgotten.
      // The mapsheets depend on the Scale and, where the players name it, the track's type.
      var rolledFor = scale.value + (guided ? '' : '|' + kind.value.trim());
      if (terr.scale !== rolledFor) { terr.rolls = []; terr.state = null; terr.scale = rolledFor; }
      body.appendChild(el('p', 'track-line', plan.label ? 'The contract’s primary terrain is ' + plan.label + '.' : 'The contract names no primary terrain, so one is rolled.'));
      var wrap = el('div', 'complication-rolls terrain-rolls');
      wrap.id = 'track-terrain';
      body.appendChild(wrap);
      // A sheet as "Name (MP: City)": its name, and the pack or box it comes from.
      function sheetCard(name, roll, label) {
        var m = /^(.*?)\s*\((.*)\)$/.exec(name) || [name, name, ''];
        var card = el('div', 'terrain-sheet');
        card.appendChild(el('span', 'terrain-roll', String(roll)));
        var txt = el('div', 'terrain-sheet-text');
        txt.appendChild(el('b', null, m[1]));
        if (m[2]) txt.appendChild(el('span', 'muted', m[2]));
        card.appendChild(txt);
        if (label) card.appendChild(el('span', 'terrain-sheet-label muted', label));
        return card;
      }
      function draw() {
        wrap.textContent = '';
        var s = terr.state;
        if (terr.error) wrap.appendChild(el('p', 'track-line error', terr.error));
        if (!s) { if (!terr.error) wrap.appendChild(el('p', 'muted', 'Reading the terrain rules')); return; }
        var head = el('h3', 'terrain-head');
        wrap.appendChild(head);
        s.steps.forEach(function (st, k) {
          if (st.skip) {
            var dup = el('div', 'terrain-pick');
            dup.appendChild(el('span', 'terrain-roll', String(st.roll)));
            dup.appendChild(el('span', null, 'Already on the map, roll again'));
            wrap.appendChild(dup);
            return;
          }
          if (/^Mapsheet/.test(st.what)) { wrap.appendChild(sheetCard(st.result, st.roll, st.what.replace(/^Mapsheet (\d+) of (\d+)$/, 'Sheet $1 of $2'))); return; }
          var r = el('div', 'terrain-pick');
          r.appendChild(el('span', 'terrain-roll', String(st.roll)));
          r.appendChild(el('span', null, st.what + ': ' + st.result));
          wrap.appendChild(r);
        });
        if (s.next) {
          var r = el('div', 'terrain-ask');
          r.appendChild(el('span', 'terrain-ask-label', s.next.what));
          r.appendChild(Dice.check({
            label: 'Roll', name: s.next.what, count: s.next.dice === '2D6' ? 2 : 1, title: 'Roll ' + s.next.dice,
            dice: null, fixed: false, result: function (sum) { return { label: 'Result ' + sum, kind: 'warn' }; },
            onResult: function (d, sum) { if (busy) return; busy = true; terr.rolls.push(sum); persist(); refresh(); } // a second click before the rules answer would send a roll they don't expect yet
          }));
          wrap.appendChild(r);
        } else {
          head.classList.add('terrain-final');
        }
        if (s.terrain) head.textContent = s.terrain + (s.note ? ' (' + s.note + ')' : '') + (s.next ? '' : ' · ' + s.sheets.length + (s.sheets.length === 1 ? ' mapsheet' : ' mapsheets'));
        else head.hidden = true;
        updateNext();
      }
      var busy = false; // a roll is with the server
      function refresh() {
        fetch('/api/hotspots/track/terrain', {
          method: 'POST', headers: { 'Content-Type': 'application/x-www-form-urlencoded' }, credentials: 'same-origin',
          body: 'campaign=' + encodeURIComponent(box.dataset.campaign) + '&scale=' + encodeURIComponent(scale.value) + '&kind=' + encodeURIComponent(kind.value.trim()) + terr.rolls.map(function (n) { return '&roll=' + n; }).join('')
        }).then(function (res) {
          if (res.ok) return res.json();
          return res.text().then(function (t) { throw new Error(t.trim() || 'Could not read the terrain rules.'); });
        }).then(function (j) { terr.state = j; terr.error = ''; }, function (e) {
          terr.state = null; terr.rolls = []; terr.error = e.message === 'Failed to fetch' ? 'Could not reach the server.' : e.message;
        }).then(function () { busy = false; draw(); });
      }
      if (terr.state) draw(); else refresh();
    }, ready: function () { return !!(terr.state && !terr.state.next) || 'Roll the track’s terrain.'; } });

    steps.push({ title: 'Review', render: function (body) {
      var ul = el('dl', 'track-summary');
      function line(label, value) { ul.appendChild(el('dt', null, label)); var dd = el('dd'); (Array.isArray(value) ? value : [value]).forEach(function (v) { dd.appendChild(typeof v === 'string' ? el('div', null, v) : v); }); ul.appendChild(dd); }
      line('Track', guided ? 'Track ' + gt.n + ': ' + gt.type : (kind.value.trim() || '—'));
      var rl = guided ? gt.role : role.value;
      if (rl) line('Your role', rl);
      line('Scale', 'Scale ' + scale.value + ' · up to ' + commas((data.trackBV || 3500) * scale.value) + ' BV, ' + 3 * scale.value + ' units');
      line('OpFor', opforText());
      var hired = hireBoxes.filter(function (cb) { return cb.checked; }).map(function (cb) { return a.hires.filter(function (h) { return h.id === cb.value; })[0].name; });
      if (hired.length) line('Temporary hires', hired.join(', '));
      if (a.terrain && terr.state && !terr.state.next) line('Terrain', [terr.state.terrain + (terr.state.note ? ' (' + terr.state.note + ')' : '')].concat(terr.state.sheets));
      if (comp) {
        function lookup(table, total) {
          var found = null;
          (table || []).forEach(function (r) { if (total >= r.from && (!r.to || total <= r.to)) found = r; });
          if (!found && table && table.length) found = total < table[0].from ? table[0] : table[table.length - 1];
          return found ? found.text : '';
        }
        var items = [];
        function item(who, total, table) { var d = el('div', 'track-compl'); d.appendChild(el('b', null, who + ' (' + total + ') ')); d.appendChild(document.createTextNode(lookup(table, total))); items.push(d); }
        rolled.slice(0, comp.you).forEach(function (n) { item('You', n + comp.modifier, comp.table); });
        (comp.opforRolls || []).forEach(function (n) { item('OpFor', n + comp.opforModifier, comp.opforTable); });
        line('Complications', items);
      }
      body.appendChild(ul);
    } });

    var at = 0;
    var back = button('Back', 'wizard-secondary', function () { go(at - 1); }); // a plain button, as the other wizards' Back is
    var next = button('Next', 'button', function () {
      var ok = steps[at].ready ? steps[at].ready() : true;
      if (ok !== true) { m.error(ok); return; }
      go(at + 1);
    });
    next.id = 'track-next';
    var save = button('Prepare track', 'button');
    save.id = 'track-prepare-go';
    save.addEventListener('click', function () {
      save.disabled = true; save.textContent = 'Reading the OpFor';
      m.error('');
      fetch('/api/hotspots/track/plan', {
        method: 'POST', headers: { 'Content-Type': 'application/x-www-form-urlencoded' }, credentials: 'same-origin',
        body: 'campaign=' + encodeURIComponent(box.dataset.campaign) + '&' + form({ name: name.value.trim(), kind: guided ? typeText : kind.value.trim(), role: guided ? roleText : role.value, scale: scale.value, opfor: opforValue(), random: op.mode === 'random' ? '1' : '0' }) +
          hireBoxes.filter(function (cb) { return cb.checked; }).map(function (cb) { return '&hire=' + encodeURIComponent(cb.value); }).join('') +
          (comp ? rolled.slice(0, comp.you).map(function (n) { return '&roll_you=' + n; }).join('') : '') +
          (a.terrain ? terr.rolls.map(function (n) { return '&terrain_roll=' + n; }).join('') : '')
      }).then(function (res) {
        if (res.ok) return res.json().then(function (j) { forget(); try { localStorage.removeItem(keptKey(a)); } catch (e) { /* nothing kept */ } location.href = j.url; });
        return res.text().then(function (t) { throw new Error(t.trim() || 'Could not prepare the track.'); });
      }).catch(function (e) { save.disabled = false; save.textContent = 'Prepare track'; m.error(e.message === 'Failed to fetch' ? 'Could not reach the server.' : e.message); });
    });
    var cancel = button('Cancel', 'wizard-secondary', function () { forget(); m.close(); }); // forgotten at once: the dialog's close event comes a moment later
    function updateNext() { var ok = steps[at].ready ? steps[at].ready() : true; next.disabled = ok !== true; }
    function go(i) {
      at = Math.max(0, Math.min(steps.length - 1, i));
      prog = null;
      m.error('');
      m.body.textContent = '';
      m.actions.textContent = '';
      title.textContent = 'Prepare track · ' + steps[at].title;
      steps[at].render(m.body);
      // The progress bar and count the other wizards show above their buttons (the Deploy wizard's).
      prog = el('div', 'deploy-progress');
      var track = el('div', 'wiz-progress');
      track.setAttribute('role', 'progressbar');
      track.setAttribute('aria-valuemin', '0'); track.setAttribute('aria-valuemax', String(steps.length)); track.setAttribute('aria-valuenow', String(at + 1));
      var bar = el('span');
      bar.style.width = Math.round(((at + 1) / steps.length) * 100) + '%';
      track.appendChild(bar);
      prog.appendChild(track);
      var count = el('span', 'deploy-progress-count', 'Step ' + (at + 1) + ' of ' + steps.length);
      count.id = 'track-step';
      prog.appendChild(count);
      m.body.appendChild(prog);
      if (at > 0) m.actions.appendChild(back);
      m.actions.appendChild(at === steps.length - 1 ? save : next);
      m.actions.appendChild(cancel);
      updateNext();
      persist();
    }
    link.addEventListener('input', updateNext);
    kind.addEventListener('input', updateNext);
    [link, name, kind].forEach(function (x) { x.addEventListener('input', persist); });
    [role, scale].forEach(function (x) { x.addEventListener('change', persist); });
    // A restored wizard opens on its step, unless a step before it is no longer ready (then on that one, as its Next would have stopped there).
    var to = saved ? Math.max(0, Math.min(steps.length - 1, parseInt(saved.at, 10) || 0)) : 0;
    for (var st = 0; st < to; st++) { at = st; if (steps[st].ready && steps[st].ready() !== true) { to = st; break; } }
    at = 0;
    go(to);
    m.open();
  }

  // --- Next month ---
  // Travel: the rest of the trip at once, each month's maintenance and pay listed, then the totals; the last month arrives, and the contract begins.
  function travelAll() {
    var a = data.active, j = data.journey, items = [], w = data.warchest, d = data.debt, gained = 0, spent = 0, penalties = 0, dm = data.debtMonths;
    var dest = j ? j.toLabel : a.destination, seaFox = j && j.kind === 'seafox';
    data.trip.forEach(function (t, k) {
      var last = k === data.trip.length - 1;
      items.push({ label: t.month + (last ? ': arrives at ' + t.at : seaFox ? ': in transit' : ': jumps to ' + t.at), value: (a ? (t.pay ? sp(t.pay) : 'no pay') + ', ' : '') + sp(-t.maintenance) });
      if (d) { dm++; if (dm % data.debtLimit === 0) penalties++; } // as the server: a month further into debt, each 6th costing 1 Reputation
      var after = settle(w, d, t.pay, t.maintenance);
      if (!d || !after.debt) dm = 0; // out of debt, or newly into it this month
      w = after.warchest; d = after.debt; gained += t.pay; spent += t.maintenance;
    });
    if (data.trip.length > 1) { // the totals, when there's more than the one month to add up
      if (a) items.push({ label: 'Pay, ' + months(data.trip.length), value: sp(gained) });
      items.push({ label: 'Maintenance, ' + months(data.trip.length), value: sp(-spent) });
    }
    items.push({ label: 'Warchest', value: commas(data.warchest) + ' → ' + commas(w) + ' SP' });
    if (data.debt || d) items.push({ label: 'Warchest Debt', value: commas(data.debt) + ' → ' + commas(d) + ' SP' });
    if (penalties) items.push({ label: 'Months in debt', value: 'Reputation −' + penalties });
    Confirm.ask({
      title: 'Travel to ' + dest + '?',
      message: (seaFox ? 'Clan Sea Fox carries the command to ' + dest + ', in the ' + j.region + ',' : 'The command jumps to ' + dest) + ' over ' + months(data.trip.length) + ', arriving in ' +
        data.trip[data.trip.length - 1].month + (a ? ', when ' + a.name + ' begins.' : '.') + ' Maintenance is paid every month of it.',
      items: items, confirmLabel: 'Travel', busyLabel: 'Travelling',
      action: function () { return post('/api/hotspots/month/next', form({ travel: '1' })).then(function (msg) { if (!msg) window.location.reload(); return msg; }); }
    });
  }

  // Passes over the next track, one its brief lets the attacker leave alone: the track after it comes.
  function passTrack(a) {
    var t = a.guide.next;
    Confirm.ask({
      title: 'Pass over ' + t.type + '?',
      message: 'Track ' + t.n + ' isn’t fought: nobody completes it and it pays nothing. The contract goes on to the track after it.',
      confirmLabel: 'Pass over', busyLabel: 'Passing over',
      action: function () { return post('/api/hotspots/track/pass', '').then(function (msg) { if (!msg) window.location.reload(); return msg; }); }
    });
  }

  // Travel between contracts: the region's other hiring halls and Sea Fox ports, and from a port Clan Sea Fox's passages to the other region, as cards beside
  // a star map of the picked one's route.
  function travelDialog() {
    var m = modal('Travel', 'contract-offers-dialog contract-travel-dialog');
    m.actions.appendChild(button('Close', '', function () { m.close(); }));
    m.open();
    var map = routeMap({ system: data.destinations[0].to, systemLabel: data.destinations[0].toLabel }), mapView = null;
    if (map) map.classList.add('contract-offers-map');
    var cards = [];
    function pick(o, card) {
      cards.forEach(function (c) { c.classList.toggle('picked', c === card); c.setAttribute('aria-pressed', c === card ? 'true' : 'false'); });
      if (!map) return;
      var sea = o.kind === 'seafox'; // a passage to the other region: no jump route to draw
      map.querySelector('canvas').setAttribute('aria-label', sea ? 'The command at ' + data.systemLabel : 'The jump route from ' + (data.systemLabel || 'the command') + ' to ' + o.toLabel);
      if (mapView) mapView.routeTo(sea ? data.system : o.to);
    }
    var list = el('div', 'contract-offers');
    list.id = 'travel-options';
    var cue = Dom.scrollCue(list, '.contract-offer');
    data.destinations.forEach(function (o) {
      var card = el('article', 'panel contract-offer contract-travel-option' + (o.kind === 'seafox' ? ' contract-offer-random' : ''));
      card.dataset.to = o.to + (o.service ? ':' + o.service : '');
      if (map) {
        card.tabIndex = 0;
        card.setAttribute('role', 'button');
        card.setAttribute('aria-label', 'Show the route to ' + o.toLabel);
        card.addEventListener('click', function (e) { if (!e.target.closest('button')) pick(o, card); });
        card.addEventListener('keydown', function (e) { if (e.target === card && (e.key === 'Enter' || e.key === ' ')) { e.preventDefault(); pick(o, card); } });
      }
      cards.push(card);
      var head = el('header', 'contract-offer-head');
      head.appendChild(el('span', 'contract-offer-tag', o.kind === 'seafox' ? 'Clan Sea Fox · ' + o.serviceName : o.what));
      head.appendChild(el('h3', null, o.toLabel));
      var how = [];
      if (o.kind === 'seafox') how.push('to the ' + o.region);
      else if (o.jumps != null) how.push(jumps(o.jumps));
      how.push(o.months ? months(o.months) + (o.kind === 'seafox' ? '' : ' of travel') : 'under a month');
      head.appendChild(el('p', 'muted contract-offer-where', how.join(' · ')));
      card.appendChild(head);
      // The cost, then how it's worked out: Sea Fox's fare by the Scale the force fills; Tracking Jumps' 50 SP + 50 SP a jump; else the generic 300 SP, by Scale.
      var price = el('p', 'contract-travel-cost');
      price.appendChild(document.createTextNode(o.kind === 'seafox' ? 'Passage ' : 'Transport '));
      price.appendChild(el('b', null, commas(o.cost) + ' SP'));
      price.appendChild(el('span', 'muted', o.kind === 'seafox' ? ' · Scale ' + o.scale + ', the largest the force fills' :
        o.jumps != null && data.trackingJumps ? ' · 50 SP + 50 SP a jump, × Scale ' + o.scale : ' · 300 SP × Scale ' + o.scale));
      card.appendChild(price);
      var go = button('Travel', 'button button-outline', function () { m.close(); setOut(o); });
      go.dataset.travel = card.dataset.to;
      card.appendChild(go);
      list.appendChild(card);
    });
    var left = m.body;
    if (map) {
      var cols = el('div', 'contract-offers-cols');
      left = el('div', 'contract-offers-left');
      cols.appendChild(left);
      cols.appendChild(map);
      m.body.appendChild(cols);
      m.dlg.classList.add('with-map');
    }
    left.appendChild(cue.wrap);
    left.appendChild(cue.more);
    pick(data.destinations[0], cards[0]);
    requestAnimationFrame(cue.update);
    if (map) mapView = StarMap.mount(map);
  }

  function setOut(o) {
    var after = settle(data.warchest, data.debt, 0, o.cost);
    var items = [{ label: 'Transport', value: sp(-o.cost) }, { label: 'Warchest', value: commas(data.warchest) + ' → ' + commas(after.warchest) + ' SP' }];
    if (data.debt || after.debt) items.push({ label: 'Warchest Debt', value: commas(data.debt) + ' → ' + commas(after.debt) + ' SP' });
    if (o.months) items.push({ label: 'Then', value: months(o.months) + ' of travel, maintenance paid each' });
    Confirm.ask({
      title: (o.kind === 'seafox' ? 'Book the ' + o.serviceName.toLowerCase() + ' passage to ' : 'Travel to ') + o.toLabel + '?',
      message: o.kind === 'seafox' ? 'Clan Sea Fox carries the command to ' + o.toLabel + ', in the ' + o.region + ', in ' + months(o.months) + '. It signs no contract on the way.' :
        o.months ? 'The command sets out now and arrives in ' + months(o.months) + ' (Travel). It signs no contract on the way.' : 'The command is there within the month.',
      items: items, confirmLabel: 'Travel', busyLabel: 'Travelling',
      action: function () { return post('/api/hotspots/travel', form({ to: o.to, service: o.service || '' })).then(function (msg) { if (!msg) window.location.reload(); return msg; }); }
    });
  }

  function nextMonth() {
    var a = data.active, items = [], pay = 0;
    if (a) {
      var i = a.monthsPaid + 1;
      pay = monthPay(i, a.travel, a.months, a.basePay, a.travelPay);
      items.push({ label: i <= a.travel ? 'Travelling to ' + a.name + ' (month ' + i + ' of ' + a.travel + ')' : 'Base Pay (' + a.name + ', month ' + (i - a.travel) + ' of ' + a.months + ')', value: pay ? sp(pay) : 'nothing' });
    }
    var defer = a && a.defers; // the pirate's maintenance waits for the contract's end
    items.push({ label: data.nextMonth + ' maintenance', value: defer ? 'deferred (' + commas((a.deferred || 0) + data.maintenance) + ' SP owed at the end)' : sp(-data.maintenance) });
    var after = settle(data.warchest, data.debt, pay, defer ? 0 : data.maintenance);
    items.push({ label: 'Warchest', value: commas(data.warchest) + ' → ' + commas(after.warchest) + ' SP' });
    if (data.debt || after.debt) items.push({ label: 'Warchest Debt', value: commas(data.debt) + ' → ' + commas(after.debt) + ' SP' });
    if (data.debt && after.debt && (data.debtMonths + 1) % data.debtLimit === 0) items.push({ label: 'In debt ' + months(data.debtMonths + 1), value: 'Reputation −1' });
    Confirm.ask({
      title: 'Move on to ' + data.nextMonth + '?',
      message: a ? 'The month’s maintenance is paid and what ' + a.name + ' pays collected.' : 'Without a contract the command pays its maintenance and collects nothing.',
      items: items, confirmLabel: 'Next month', busyLabel: 'Paying',
      action: function () { return post('/api/hotspots/month/next', '').then(function (msg) { if (!msg) window.location.reload(); return msg; }); }
    });
  }

  // --- Complete, end and break ---
  // The units the other side salvaged on the contract's tracks, to ransom as it ends (ransom.go): a box each with its price, and their total. The money is
  // checked by the server, against the warchest once the contract's last payments are in. query() is the chosen units' part of the form.
  function ransomList(m, a) {
    var chosen = {};
    if (a.ransom && a.ransom.length) {
      var part = el('div', 'contract-ransom');
      part.id = 'contract-ransom';
      part.appendChild(el('p', 'track-units-head', 'Salvaged by the other side. Buy any of them back at half their BV; they return as damaged as they were lost.'));
      var list = el('ul', 'track-units');
      var total = el('p', 'muted contract-ransom-total');
      var count = function () {
        var cost = 0;
        a.ransom.forEach(function (u) { if (chosen[u.key]) cost += u.value; });
        total.textContent = 'Ransom: ' + commas(cost) + ' SP, paid from the warchest (' + commas(data.warchest) + ' SP now) after the contract’s last payments.' + (data.debt ? ' It can’t be paid while in Warchest Debt.' : '');
      };
      a.ransom.forEach(function (u) {
        var li = el('li', 'track-unit');
        li.appendChild(MechRow.build({ name: u.name, model: u.model, icon: u.icon, bv: u.bv, condition: u.condition, conditionNote: u.note, destroyed: u.condition === 'destroyed' }));
        li.appendChild(el('span', 'track-unit-value', commas(u.value) + ' SP'));
        var lab = el('label', 'check themed-check');
        var cb = document.createElement('input');
        cb.type = 'checkbox'; cb.className = 'themed-box'; cb.dataset.ransom = u.key;
        cb.setAttribute('aria-label', 'Ransom ' + (u.name + ' ' + u.model).trim());
        cb.addEventListener('change', function () { chosen[u.key] = cb.checked; count(); });
        lab.appendChild(cb);
        lab.appendChild(el('span', null, 'Ransom'));
        li.appendChild(lab);
        list.appendChild(li);
      });
      count();
      part.appendChild(list);
      part.appendChild(total);
      m.body.appendChild(part);
    }
    return { query: function () { return Object.keys(chosen).filter(function (k) { return chosen[k]; }).map(function (k) { return '&' + form({ ransom: k }); }).join(''); } };
  }

  // Complete contract: a guided contract's tracks are over, so it ends: the months it has left are paid, and it is a victory as its brief says.
  function completeContract(a) {
    var left = a.travel + a.months - a.monthsPaid, pay = 0, items = [];
    for (var i = a.monthsPaid + 1; i <= a.travel + a.months; i++) pay += monthPay(i, a.travel, a.months, a.basePay, a.travelPay);
    var maint = a.defers ? 0 : left * data.maintenance;
    if (left > 0) {
      items.push({ label: months(left) + ' of ' + a.name + ' still to pay', value: sp(pay) });
      items.push({ label: 'Maintenance', value: a.defers ? 'deferred' : sp(-maint) });
    }
    var after = settle(data.warchest, data.debt, pay, maint);
    if (left > 0) items.push({ label: 'Warchest', value: commas(data.warchest) + ' → ' + commas(after.warchest) + ' SP' });
    var g = a.guide || {};
    var victory = g.known ? g.victory : false;
    var m = modal('Complete ' + a.name + '?');
    m.body.appendChild(el('p', 'muted', (a.victoryNote ? a.victoryNote + ' ' : '') + (g.known ? 'By the tracks fought, the contract is ' + (victory ? 'a victory' : 'not a victory') + '.' : 'Whether the contract was a victory is the mission briefing’s to say.') + ' A victory raises the Reputation by 1.'));
    if (a.special === 'piracy') m.body.appendChild(el('p', 'muted', 'The pirates are paid for their goods and components now, and roll whether word of the piracy costs them Reputation.'));
    if (a.deferred || a.defers) m.body.appendChild(el('p', 'form-note contract-deferred', 'Its deferred maintenance is paid as it ends, after the payment; what the warchest can’t cover becomes Warchest Debt.'));
    if (items.length) {
      var ul = el('ul', 'confirm-items');
      items.forEach(function (it) { var li = el('li'); li.appendChild(el('span', null, it.label)); li.appendChild(el('b', null, it.value)); ul.appendChild(li); });
      m.body.appendChild(ul);
    }
    var yes = null;
    if (!g.known) { // a random contract: the books don't say what a victory is
      var vl = el('label', 'check themed-check');
      yes = document.createElement('input');
      yes.type = 'checkbox'; yes.className = 'themed-box'; yes.id = 'contract-victory';
      vl.appendChild(yes);
      vl.appendChild(document.createTextNode(' A victory '));
      vl.appendChild(el('span', 'muted', '(Reputation +1)'));
      m.body.appendChild(vl);
    }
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
    var ransom = ransomList(m, a);
    var save = button('Complete contract', 'button');
    save.id = 'contract-complete-go';
    save.addEventListener('click', function () { run(save, 'Completing', '/api/hotspots/contract/complete', form({ victory: yes && yes.checked ? '1' : '', 'return': back && back.checked ? '1' : '' }) + ransom.query(), m); });
    m.actions.appendChild(save);
    m.actions.appendChild(button('Cancel', '', function () { m.close(); }));
    m.open();
  }

  function endContract(a) {
    var m = modal('End ' + a.name + '?');
    var left = a.travel + a.months - a.monthsPaid;
    if (left > 0) m.body.appendChild(el('p', 'form-note', a.name + ' still has ' + months(left) + ' to run. End it now only if its tracks are done.'));
    if (a.deferred) m.body.appendChild(el('p', 'form-note contract-deferred', 'Its deferred maintenance, ' + commas(a.deferred) + ' SP, is paid as it ends, after the piracy payment; what the warchest can’t cover becomes Warchest Debt.'));
    if (a.scheduled) { // a hot spot's brief says who won: proposed, the players may still say otherwise
      m.body.appendChild(el('p', 'muted', (a.victoryNote ? a.victoryNote + ' ' : '') + 'By the tracks fought, the contract is ' + (a.victory ? 'a victory' : 'not a victory') + '. A victory raises the Reputation by 1.'));
    } else {
      m.body.appendChild(el('p', 'muted', 'Whether the contract was a victory is the mission briefing’s to say. A victory raises the Reputation by 1.'));
    }
    if (a.special === 'piracy') m.body.appendChild(el('p', 'muted', 'The pirates are paid for their goods and components now, and roll whether word of the piracy costs them Reputation.'));
    if (a.special === 'duels' && a.victory) m.body.appendChild(el('p', 'muted', 'A victory wins the tournament trophy: the standard combat pay times the class of the duels won.'));
    var group = el('div', 'contract-outcomes');
    group.setAttribute('role', 'radiogroup');
    var chosen = '';
    [{ v: 'victory', label: 'Victory', note: 'Reputation +1' }, { v: 'completed', label: 'Completed', note: 'No victory: Reputation unchanged' }].forEach(function (o) {
      var l = el('label', 'check themed-check');
      var r = document.createElement('input');
      r.type = 'radio'; r.name = 'contract-outcome'; r.value = o.v; r.className = 'themed-box';
      r.addEventListener('change', function () { chosen = o.v; save.disabled = false; });
      l.appendChild(r);
      l.appendChild(document.createTextNode(' ' + o.label + ' '));
      l.appendChild(el('span', 'muted', '(' + o.note + ')'));
      group.appendChild(l);
      if (a.scheduled && (o.v === 'victory') === !!a.victory) { r.checked = true; chosen = o.v; }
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
    var ransom = ransomList(m, a);
    var save = button('End contract', 'button');
    save.disabled = !chosen;
    save.addEventListener('click', function () { run(save, 'Ending', '/api/hotspots/contract/end', form({ outcome: chosen, 'return': back && back.checked ? '1' : '' }) + ransom.query(), m); });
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
    var ransom = ransomList(m, a);
    var save = button('Break contract', 'button danger');
    save.addEventListener('click', function () { run(save, 'Breaking', '/api/hotspots/contract/end', form({ outcome: 'broken', escape: cb.checked ? '1' : '' }) + ransom.query(), m); });
    m.actions.appendChild(save);
    m.actions.appendChild(button('Cancel', '', function () { m.close(); }));
    m.open();
  }

  // --- Sign contract ---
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

  // The Sign dialog for a contract on offer: its terms as offered, negotiated on sliders within its limits (terms that aren't negotiable stay; floors hold),
  // at a Contract Scale (fixed when the contract says), and what signing does to the warchest, with the trip to its system.
  // The jump route to a contract's system on a star map beside the negotiation (starmap.js's route map, data-to), from the force page's own map's data; null
  // when the page has no map.
  function routeMap(o) {
    var page = document.getElementById('starmap');
    if (!page || !window.StarMap) return null;
    var map = el('div', 'starmap starmap-inline starmap-route contract-sign-map');
    ['src', 'era', 'here', 'force', 'emblems', 'full'].forEach(function (k) { if (page.dataset[k] !== undefined) map.dataset[k] = page.dataset[k]; });
    map.dataset.inline = '1';
    map.dataset.to = o.system;
    var canvas = el('canvas');
    canvas.dataset.sm = 'canvas';
    canvas.setAttribute('role', 'img');
    canvas.setAttribute('aria-label', 'The jump route from ' + (data.systemLabel || 'the command') + ' to ' + o.systemLabel);
    map.appendChild(canvas);
    map.appendChild(el('div', 'target-frame')).setAttribute('aria-hidden', 'true');
    var zoom = el('div', 'starmap-zoom');
    zoom.setAttribute('role', 'group');
    zoom.setAttribute('aria-label', 'Zoom');
    [['zoom-in', '+', 'Zoom in'], ['zoom-out', '−', 'Zoom out'], ['fit', '⌂', 'The whole route']].forEach(function (z) {
      var b = el('button', null, z[1]);
      b.type = 'button';
      b.dataset.sm = z[0];
      b.setAttribute('aria-label', z[2]);
      zoom.appendChild(b);
    });
    map.appendChild(zoom);
    var loading = el('p', 'starmap-loading', 'Loading the map…');
    loading.dataset.sm = 'loading';
    map.appendChild(loading);
    return map;
  }

  function signContract(o, ct) {
    var m = modal('Sign ' + ct.name, 'contract-sign');
    var side = el('div', 'contract-sign-terms'), map = routeMap(o), cue = null;
    if (map) { // the terms scroll on their own beside the map, with the edge shadows and "▾ N more" of every list that scrolls
      var cols = el('div', 'contract-sign-cols');
      var left = el('div', 'contract-sign-left');
      cue = Dom.scrollCue(side);
      left.appendChild(cue.wrap); // its shadows only: the terms aren't a list of items to count (no "▾ N more")
      cols.appendChild(left);
      cols.appendChild(map);
      m.body.appendChild(cols);
      m.dlg.classList.add('with-map');
    } else m.body.appendChild(side);
    side.appendChild(el('p', 'contract-sign-who', ct.employer + ' · ' + ct.type + ' · ' + months(ct.months) + ' · ' + (o.planet ? o.planet + ' (' + o.systemLabel + ')' : o.systemLabel)));
    side.appendChild(el('p', 'muted', 'Negotiate with the Agreed sliders: Reputation raises terms, and pulling a term down frees steps for others.'));
    var limits = ct.limits || {}, fixed = limits.fixed || [], floor = limits.floor || {};
    var scales = [];
    for (var i = 1; i <= data.maxScale; i++) if (!ct.scale || ct.scale === i) scales.push({ value: i, label: 'Scale ' + i + ' (' + commas(3000 * i) + ' BV)' });
    var scale = select(scales, ct.scale || Math.max(1, Math.min(data.scale || 1, data.maxScale)));
    scale.id = 'contract-scale';
    scale.disabled = scales.length === 1;
    var grid = el('div', 'contract-fields');
    grid.appendChild(field('Contract Scale', scale, ct.scale ? 'This contract must be taken at Scale ' + ct.scale + '.' : ''));
    side.appendChild(grid);
    var trip = el('p', 'contract-trip-plan');
    trip.id = 'contract-trip';
    trip.setAttribute('aria-live', 'polite');
    side.appendChild(trip);
    // With Tracking Jumps, the route to the contract's system from where the command is, asked of the server.
    var to = o.system, route = null, routeError = '';
    if (data.trackingJumps && data.system) {
      fetch('/api/starmap/route?era=' + encodeURIComponent(data.era) + '&from=' + encodeURIComponent(data.system) + '&to=' + encodeURIComponent(to)).then(function (r) {
        return r.ok ? r.json() : r.text().then(function (t) { throw new Error(t.trim()); });
      }).then(function (rt) { route = rt; refresh(); }, function (e) { routeError = e.message || 'No route.'; refresh(); });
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
    side.appendChild(power);
    var list = el('div', 'contract-terms-edit');
    var head = el('div', 'contract-term contract-term-head');
    ['Term', 'Offered', 'Agreed', ''].forEach(function (h) { head.appendChild(el('span', null, h)); });
    list.appendChild(head);
    data.terms.forEach(function (t) {
      offered[t.key] = agreed[t.key] = ct.offered[t.key];
      // Base Pay's step 0 (none) is only a contract's that offers no Base Pay (Act of Piracy, the Game Worlds), never a step to give it up to.
      t = Object.assign({}, t, { steps: t.steps.filter(function (s) { return s.step > 0 || ct.offered[t.key] === 0; }) });
      var first = t.steps[0].step, last = t.steps[t.steps.length - 1].step;
      var offer = el('span', 'contract-offered');
      offer.appendChild(stepValue(stepOf(t, offered[t.key]).label, offered[t.key]));
      offer.id = 'offered-' + t.key;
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
      row.appendChild(offer);
      if (fixed.indexOf(t.key) >= 0) { slider.disabled = true; row.classList.add('fixed'); value.title = 'Not negotiable'; }
      var mid = el('div', 'contract-term-slider');
      mid.appendChild(track);
      row.appendChild(mid);
      row.appendChild(value);
      list.appendChild(row);
      rows[t.key] = { row: row, slider: slider, mark: mark, label: label, delta: delta, first: first, last: last, term: t };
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
        agreed[t.key] = Math.max(Math.min(v, reach(t)), lowest(t));
        refresh();
      });
    });
    side.appendChild(list);
    var summary = el('p', 'contract-negotiation');
    summary.id = 'contract-negotiation';
    var money = el('div', 'contract-money');
    money.id = 'contract-money';
    side.appendChild(summary);
    side.appendChild(money);
    var save = button('Sign contract', 'button');
    m.actions.appendChild(save);
    m.actions.appendChild(button('Back', '', function () { m.close(); offerList(o.id); })); // to the contracts on offer, this one picked

    function pct(key) { var s = stepOf(termByKey(key), agreed[key]); return s ? s.percent : 0; }
    // The highest step a term can be agreed at with the others as they are: the cap and the power left decide. When the terms already break the rules (the
    // Scale was lowered after negotiating), a term can only come down.
    function reach(t) {
      var sc = +scale.value;
      for (var i = t.steps.length - 1; i >= 0; i--) {
        var test = Object.assign({}, agreed);
        test[t.key] = t.steps[i].step;
        if (fixed.indexOf(t.key) >= 0) return offered[t.key];
        if (!negotiate(offered, test, sc).problem) return t.steps[i].step;
      }
      return agreed[t.key];
    }
    // The lowest step a term can be agreed at: its offer if it isn't negotiable, else its floor.
    function lowest(t) {
      if (fixed.indexOf(t.key) >= 0) return offered[t.key];
      var f = floor[t.key];
      if (!f) return t.steps[0].step;
      for (var i = 0; i < t.steps.length; i++) if (t.steps[i].step >= f) return t.steps[i].step;
      return t.steps[t.steps.length - 1].step;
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
        stepValue(stepOf(t, agreed[t.key]).label, agreed[t.key], r.label);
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
      var full = data.trackingJumps ? (route ? (50 + 50 * route.jumps) * sc : null) : 300 * sc;
      var transport = full === null ? 0 : Math.ceil(full * (100 - pct('transport')) / 100);
      trip.textContent = '';
      trip.classList.toggle('form-error', !!routeError);
      if (routeError) trip.textContent = routeError;
      else if (data.trackingJumps && route) {
        if (!route.jumps) trip.textContent = 'The command is already at ' + o.systemLabel + ': no jumps.';
        else {
          var via = route.path.slice(1, -1);
          trip.appendChild(el('b', null, jumps(route.jumps)));
          trip.appendChild(document.createTextNode(' from ' + data.systemLabel + ' · ' + route.ly.toFixed(1) + ' LY · ' + travel(route.jumps) + (via.length ? ' · via ' + via.join(', ') : '')));
        }
      } else if (data.trackingJumps && data.system) trip.textContent = 'Plotting the route…';
      else trip.textContent = 'The command moves to ' + o.systemLabel + '.';
      var basePay = pct('base_pay') * 500 * sc / 100;
      var tmonths = data.trackingJumps && route ? Math.floor(route.jumps / 4) : 0; // months of travel before the contract's own
      var tpay = Math.floor(basePay * pct('transport') / 100);
      var firstPay = monthPay(1, tmonths, ct.months, basePay, tpay);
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
        full === null ? 'Plotting the route' : transport ? '' : 'Covered by the employer');
      if (tmonths) line(data.month + ', travelling', firstPay, firstPay ? '' : 'No Base Pay');
      else line(data.month + ' Base Pay', basePay);
      var after = settle(data.warchest, data.debt, firstPay, transport);
      var total = el('div', 'contract-money-line contract-money-total');
      total.appendChild(el('span', null, 'Warchest'));
      var t = el('span', 'contract-amount');
      t.appendChild(document.createTextNode(commas(data.warchest) + ' → '));
      t.appendChild(el('b', null, commas(after.warchest) + ' SP'));
      total.appendChild(t);
      money.appendChild(total);
      if (data.debt || after.debt) line('Warchest Debt', 0, commas(data.debt) + ' → ' + commas(after.debt) + ' SP');
      if (tmonths) line(months(tmonths) + ' of travel', 0, tpay && Math.min(tmonths, Math.floor(ct.months / 3)) ? commas(tpay) + ' SP for ' + months(Math.min(tmonths, Math.floor(ct.months / 3))) + ' (transportation term)' : 'No Base Pay');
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
      save.disabled = !!n.problem || (data.trackingJumps && data.system && !route);
      m.error('');
    }
    scale.addEventListener('change', refresh);
    save.addEventListener('click', function () {
      var body = { contract: ct.id, scale: scale.value };
      data.terms.forEach(function (t) { body['agreed_' + t.key] = agreed[t.key]; });
      run(save, 'Signing', '/api/hotspots/contract/sign', form(body), m);
    });
    refresh();
    m.open();
    if (cue) { requestAnimationFrame(cue.update); new ResizeObserver(cue.update).observe(side); }
    if (map) StarMap.mount(map);
  }

  draw();
  // A reload with Prepare track open reopens it as it was (see prepKey), once the page's other scripts (ForceList, loaded after this one) are in.
  function reopen() {
    var a = data.active;
    if (!a || !box.querySelector('#track-prepare')) return;
    var saved = loadPrep(a);
    if (saved) prepareTrack(a, saved);
  }
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', reopen); else setTimeout(reopen, 0);
})();
