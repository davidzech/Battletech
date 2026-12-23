// A Hot Spots track's page (track.html): its OpFor as unit rows, Cancel track, and the Complete track wizard the Operation view's Complete button opens.
//
// The wizard reads the battle from the server (POST /api/hotspots/track/report: who took part and what their crews took, both sides' units and conditions, the
// contract's salvage and support rights, the combat pay by outcome), then asks, a step each: the outcome (and whether the OpFor succeeded when the command
// didn't, and any bonus pay); the named pilots (wounds and deaths are MekBay's; the MVP is chosen); the salvage (the OpFor's destroyed and crippled units,
// paid at the contract's rate, bought at half their BV; or the command's units the OpFor salvages); then a review. POST /api/hotspots/track/complete commits it.
(function () {
  var el = Dom.el, commas = Dom.commas;

  // The OpFor, as unit rows.
  var opfor = document.getElementById('track-opfor');
  if (opfor && window.MechRow) {
    var units = [];
    try { units = JSON.parse(opfor.dataset.units || '[]'); } catch (e) { units = []; }
    units.forEach(function (u) {
      var li = el('li');
      var row = MechRow.build(u); // with its crew’s skills, which its BV counts
      if (window.UnitCard) MechRow.attachCard(row, function () { return UnitCard.forUnit(u); });
      li.appendChild(row);
      opfor.appendChild(li);
    });
  }

  // Cancel track: only while its battle hasn't started.
  var cancelBtn = document.getElementById('track-cancel');
  if (cancelBtn) cancelBtn.addEventListener('click', function () {
    Confirm.ask({
      title: 'Cancel this track?', message: 'The prepared track and its OpFor are dropped. You can prepare it again from the contract.', confirmLabel: 'Cancel track', cancelLabel: 'Keep it', danger: true, busyLabel: 'Cancelling',
      action: function () {
        var body = new URLSearchParams({ campaign: cancelBtn.dataset.campaign, track: cancelBtn.dataset.track });
        return fetch('/api/hotspots/track/cancel', { method: 'POST', body: body, credentials: 'same-origin' }).then(function (res) {
          return res.ok ? '' : res.text().then(function (t) { return t.trim() || 'Could not cancel the track.'; });
        }, function () { return 'Could not reach the server.'; });
      }
    }).then(function (done) { if (done) location.href = cancelBtn.dataset.back; });
  });

  var dialog = document.getElementById('track-complete');
  if (!dialog || typeof dialog.showModal !== 'function') return;
  var body = document.getElementById('track-complete-body');
  var stepLine = document.getElementById('track-complete-step');
  var error = document.getElementById('track-complete-error');
  var back = document.getElementById('track-complete-back');
  var next = document.getElementById('track-complete-next');
  var go = document.getElementById('track-complete-go');
  var term = dialog.dataset.term || 'track';

  var LABELS = { nothing: 'Nothing done', unsuccessful: 'Unsuccessful', successful: 'Successful', all: 'Every objective' };
  var HELP = {
    nothing: 'No objective completed and none of your units crippled or destroyed: no pay.',
    unsuccessful: 'Fought and failed: half pay.',
    successful: 'At least one objective, and more victory points than the other side.',
    all: 'Every objective (with only one, it and the other side none).'
  };
  var rep = null, step = 0;
  var state = { result: '', opforWon: false, bonus: 0, mvp: '', buy: {}, counters: {}, kills: {} };

  function sp(n) { return commas(n) + ' SP'; }
  function won() { return state.result === 'successful' || state.result === 'all'; }
  // A duel (the Game Worlds) pays its VP at the world's rate, whatever the outcome; another track its outcome's pay.
  function pay() { return !rep ? 0 : rep.duelRate ? Math.floor((parseInt(state.counters.vp, 10) || 0) * rep.duelRate) : rep.pay[state.result] || 0; }
  function counterOK(c) { var v = state.counters[c.id]; return v !== undefined && /^\d+$/.test(v) && (!c.max || +v <= c.max); }
  function share() {
    var n = rep.pilots.length;
    return n ? Math.min(Math.floor(Math.min(pay(), rep.pilotPool) / n), rep.pilotMax) : 0;
  }
  function survivors() { return rep.pilots.filter(function (p) { return !p.kia; }); }
  function salvageUnits() { return rep.opfor.filter(function (u) { return u.salvage; }); }
  function lostUnits() { return rep.ours.filter(function (u) { return u.salvage && !u.missing; }); }
  function hasSalvageStep() { return (won() && !rep.salvage.None && salvageUnits().length > 0) || (!won() && state.opforWon && lostUnits().length > 0); }
  function steps() {
    var s = ['outcome'];
    if (rep.pilots.length) s.push('pilots');
    if (rep.hires && rep.hires.length) s.push('hires');
    if (hasSalvageStep()) s.push('salvage');
    s.push('review');
    return s;
  }
  function money() {
    var m = { pay: pay(), pilots: share() * rep.pilots.length, salvage: 0, credit: 0, support: 0, bonus: state.bonus || 0, bought: 0 };
    if (won() && !rep.salvage.None) {
      var value = 0;
      salvageUnits().forEach(function (u) { value += u.value; if (state.buy[u.id]) m.bought += u.value; });
      var got = Math.floor(value * rep.salvage.Percent / 100);
      if (rep.salvage.Exchange) m.credit = got; else m.salvage = got;
    }
    rep.ours.forEach(function (u) { if (u.truly) m.support += Math.floor(u.bv * rep.support.BattleLoss / 100); });
    m.gain = m.pay - m.pilots + m.salvage + m.support + m.bonus;
    m.hires = 0;
    (rep.hires || []).forEach(function (h) { m.hires += owed(h); });
    return m;
  }
  // What a temporary hire's track costs: their pay by the outcome and the units they destroyed, then their repairs, healing and rearming (hires.go hireOwed).
  function owed(h) {
    var kills = h.killPay ? parseInt(state.kills[h.id], 10) || 0 : 0;
    var pay = (h.pay || 0) + (h.internalPay || 0) + kills * (h.killPay || 0) + (won() ? h.successPay || 0 : h.failurePay || 0);
    return Math.max(pay, 0) + (h.repair || 0) + (h.heal || 0) + (h.rearm || 0);
  }
  function renderHires() {
    body.appendChild(el('p', 'muted', 'The command pays its temporary hires their terms, and their repairs, healing and losses: a unit lost is replaced at its BV. Their damage is read from MekBay.'));
    var ul = el('ul', 'track-hires');
    rep.hires.forEach(function (h) {
      var li = el('li', 'track-hire-row');
      li.dataset.hire = h.id;
      li.appendChild(el('b', null, h.name));
      var facts = [h.unit + ': ' + (h.missing ? 'removed from the battle, lost' : h.condition)];
      if (h.killed) facts.push('killed'); else if (h.wounds) facts.push(h.wounds + (h.wounds === 1 ? ' wound' : ' wounds') + ', ' + sp(h.heal) + ' to heal');
      if (h.repair) facts.push((h.repairNote || 'repairs') + ', ' + sp(h.repair));
      if (h.rearm) facts.push('rearming ' + sp(h.rearm));
      if (h.internalPay) facts.push('internal damage in more than one location, +' + sp(h.internalPay));
      li.appendChild(el('span', 'muted', ' ' + facts.join(' · ')));
      if (h.killPay) {
        var f = el('label', 'outcome-field');
        f.appendChild(el('span', 'outcome-label', 'Units ' + h.name + ' destroyed'));
        var n = document.createElement('input');
        n.type = 'number'; n.min = 0; n.step = 1; n.inputMode = 'numeric'; n.name = 'hire_kills_' + h.id; n.value = state.kills[h.id] || '';
        n.addEventListener('input', function () { state.kills[h.id] = n.value.trim(); cost.textContent = sp(owed(h)); renderFooter(); });
        f.appendChild(n);
        f.appendChild(el('span', 'muted outcome-help', (h.killPay > 0 ? '+' : '−') + sp(Math.abs(h.killPay)) + ' each.'));
        li.appendChild(f);
      }
      var cost = el('b', 'track-hire-cost', sp(owed(h)));
      var tot = el('p', null, 'Owed: ');
      tot.appendChild(cost);
      li.appendChild(tot);
      ul.appendChild(li);
    });
    body.appendChild(ul);
  }
  function needsMVP() { return rep.mvpSp > 0 && survivors().length > 0; }
  function ready(name) {
    if (name === 'outcome') return !!state.result && (rep.counters || []).every(counterOK);
    if (name === 'pilots') return !needsMVP() || !!state.mvp;
    if (name === 'hires') return rep.hires.every(function (h) { return !h.killPay || /^\d+$/.test(state.kills[h.id] || ''); });
    return true;
  }

  function unitList(list, extra) {
    var ul = el('ul', 'track-units');
    list.forEach(function (u) {
      var li = el('li', 'track-unit');
      li.appendChild(MechRow.build({ name: u.name, model: u.model, icon: u.icon, bv: u.bv, destroyed: u.condition === 'destroyed' || u.condition === 'truly' }));
      if (u.condition !== 'destroyed' || u.missing) { // the row shows Destroyed itself
        var chip = el('span', 'mr-chip cond-' + u.condition, u.missing ? 'Removed in MekBay' : u.condition === 'truly' ? 'Truly destroyed' : u.condition.charAt(0).toUpperCase() + u.condition.slice(1));
        if (u.note) chip.title = u.note;
        li.appendChild(chip);
      }
      if (extra) extra(li, u);
      ul.appendChild(li);
    });
    return ul;
  }

  function renderOutcome() {
    body.appendChild(el('p', 'muted', 'How did the ' + term + ' go? The book’s objectives decide it.' + (rep.cadre ? ' Cadre Duty: the pay is a quarter.' : '')));
    var group = el('div', 'track-results');
    ['nothing', 'unsuccessful', 'successful', 'all'].forEach(function (r) {
      var lab = el('label', 'track-result-pick check themed-check');
      var box = document.createElement('input');
      box.type = 'radio'; box.name = 'track-result'; box.value = r; box.className = 'themed-box'; box.checked = state.result === r;
      box.addEventListener('change', function () { state.result = r; if (won()) state.opforWon = false; render(); });
      lab.appendChild(box);
      lab.appendChild(el('b', null, LABELS[r]));
      if (!rep.duelRate) lab.appendChild(el('span', 'track-result-pay', sp(rep.pay[r])));
      lab.appendChild(el('span', 'muted outcome-help', HELP[r]));
      group.appendChild(lab);
    });
    body.appendChild(group);
    if (state.result && !won()) {
      var lab = el('label', 'check themed-check track-opfor-won');
      var box = document.createElement('input');
      box.type = 'checkbox'; box.className = 'themed-box'; box.checked = state.opforWon;
      box.addEventListener('change', function () { state.opforWon = box.checked; render(); });
      lab.appendChild(box);
      lab.appendChild(el('span', null, 'The OpFor succeeded: it salvages your destroyed and crippled units.'));
      body.appendChild(lab);
    }
    // The hot spot's counts (components pirated, defectors lost, a duel's VP and class), kept over the contract.
    (rep.counters || []).forEach(function (c) {
      var f = el('label', 'outcome-field track-counter');
      f.appendChild(el('span', 'outcome-label', c.name));
      var n = document.createElement('input');
      n.type = 'number'; n.min = 0; n.step = 1; n.inputMode = 'numeric'; n.name = 'counter_' + c.id;
      if (c.max) n.max = c.max;
      if (state.counters[c.id] !== undefined) n.value = state.counters[c.id];
      n.addEventListener('input', function () { state.counters[c.id] = n.value.trim(); renderFooter(); });
      f.appendChild(n);
      if (c.id === 'vp' && rep.duelRate) f.appendChild(el('span', 'muted outcome-help', 'Paid as combat pay at ' + Math.round(rep.duelRate * 100) + '% (the Reputation bonus' + (rep.duelRate > 1 ? ' and the world’s own' : '') + ').'));
      body.appendChild(f);
    });
    var bonus = el('label', 'outcome-field track-bonus');
    bonus.appendChild(el('span', 'outcome-label', 'Bonus pay'));
    var input = document.createElement('input');
    input.type = 'number'; input.min = 0; input.step = 1; input.inputMode = 'numeric'; input.value = state.bonus || '';
    input.addEventListener('input', function () { var n = parseInt(input.value, 10); state.bonus = isNaN(n) || n < 0 ? 0 : n; renderFooter(); });
    bonus.appendChild(input);
    bonus.appendChild(el('span', 'muted outcome-help', 'SP a complication or the track’s own rules pay on top, if any.'));
    body.appendChild(bonus);
  }

  function renderPilots() {
    var s = share();
    body.appendChild(el('p', 'muted', 'The named pilots who took part share up to ' + sp(rep.pilotPool) + ' of the combat pay, at most ' + sp(rep.pilotMax) + ' each: ' + sp(s) + ' each this time. Wounds and deaths are read from MekBay.' + (needsMVP() ? ' Choose the MVP: +' + sp(rep.mvpSp) + '.' : '')));
    // The same rows as Complete sortie's Named pilots: portrait (with its fate), name and line, the stat strip and pilot card on hover, the MVP box beside.
    var cards = {};
    try { JSON.parse((document.getElementById('deploy-dialog') || { dataset: {} }).dataset.pilots || '[]').forEach(function (c) { cards[c.name] = c; }); } catch (e) { cards = {}; }
    var list = el('div', 'aces-pilot-cards');
    rep.pilots.forEach(function (p) {
      var fate = p.kia ? 'killed' : p.wounded ? 'wounded' : '', isMVP = state.mvp === p.id, canMVP = needsMVP() && !p.kia;
      var line = el('div', 'aces-complete-unit aces-pilot-line outcome-pilot' + (isMVP ? ' aces-mvp' : ''));
      line.dataset.pilot = p.id;
      var row = el('div', 'aces-crew-row named');
      var face = el('span', 'aces-crew-portrait');
      var img = document.createElement('img');
      img.src = p.portrait || ''; img.alt = ''; img.className = 'aces-crew-face';
      face.appendChild(img);
      row.appendChild(face);
      Dom.portraitFate(face, fate);
      var who = el('div', 'aces-crew-who');
      who.appendChild(el('b', null, p.name));
      var sub = (p.unit ? 'In ' + p.unit : 'Took part') + (p.kia ? ' · Killed in action' : p.wounded ? ' · Wounded (' + p.hits + ' hit' + (p.hits === 1 ? '' : 's') + ')' : '');
      who.appendChild(el('span', p.kia ? 'outcome-bad' : null, sub));
      row.appendChild(who);
      var card = cards[p.name];
      if (card && typeof PilotCard !== 'undefined') { row.appendChild(PilotCard.strip(card)); PilotCard.attach(row, card); }
      line.appendChild(row);
      var side = el('div', 'aces-mvp-side');
      if (canMVP) {
        var lab = el('label', 'outcome-field check themed-check outcome-mvp-pick');
        var box = document.createElement('input');
        box.type = 'checkbox'; box.className = 'themed-box'; box.checked = isMVP;
        box.setAttribute('aria-label', 'MVP');
        box.dataset.mvp = p.id;
        if (!state.mvp) box.classList.add('needs-input');
        box.addEventListener('change', function () { state.mvp = box.checked ? p.id : ''; render(); });
        lab.appendChild(box);
        lab.appendChild(el('span', null, 'MVP +' + rep.mvpSp + ' SP'));
        side.appendChild(lab);
        line.classList.add('aces-mvp-choice');
        row.addEventListener('click', function () { if (state.mvp !== p.id) { state.mvp = p.id; render(); } });
      }
      line.appendChild(side);
      list.appendChild(line);
    });
    body.appendChild(list);
  }

  function renderSalvage() {
    if (won()) {
      var units = salvageUnits(), value = 0;
      units.forEach(function (u) { value += u.value; });
      var text = 'The OpFor’s destroyed and crippled units are your salvage, worth ' + sp(value) + ' (half their BV). ';
      if (rep.salvage.Exchange) text += 'Exchange rights: ' + sp(Math.floor(value / 4)) + ' to spend on repairs this month; none of it can be bought.';
      else text += 'The contract pays ' + rep.salvage.Percent + '% of it: ' + sp(Math.floor(value * rep.salvage.Percent / 100)) + '.' + (rep.canBuy ? ' Buy any of it at its value; it joins the hangar damaged as it is.' : '');
      body.appendChild(el('p', 'muted', text));
      body.appendChild(unitList(units, function (li, u) {
        li.appendChild(el('span', 'track-unit-value', sp(u.value)));
        if (!rep.canBuy) return;
        var lab = el('label', 'check themed-check');
        var box = document.createElement('input');
        box.type = 'checkbox'; box.className = 'themed-box'; box.checked = !!state.buy[u.id];
        box.addEventListener('change', function () { if (box.checked) state.buy[u.id] = true; else delete state.buy[u.id]; renderFooter(); });
        lab.appendChild(box);
        lab.appendChild(el('span', null, 'Buy'));
        li.appendChild(lab);
      }));
      return;
    }
    body.appendChild(el('p', 'muted', 'The OpFor salvages your destroyed and crippled units: they leave the hangar. You may ransom them when the contract ends.'));
    body.appendChild(unitList(lostUnits()));
  }

  function line(dl, label, value, cls) {
    var row = el('div', cls || null);
    row.appendChild(el('dt', null, label));
    row.appendChild(el('dd', null, value));
    dl.appendChild(row);
  }
  function renderReview() {
    var m = money();
    var dl = el('dl', 'track-review');
    line(dl, 'Outcome', LABELS[state.result] + (state.opforWon ? ', the OpFor succeeded' : ''));
    line(dl, 'Combat pay', sp(m.pay));
    if (m.pilots) line(dl, 'To the pilots', sp(-m.pilots));
    if (m.salvage) line(dl, 'Salvage', sp(m.salvage));
    if (m.credit) line(dl, 'Exchange salvage', sp(m.credit) + ' for repairs this month');
    if (m.support) line(dl, 'Support for units truly destroyed', sp(m.support));
    if (m.bonus) line(dl, 'Bonus pay', sp(m.bonus));
    line(dl, 'Warchest', '+' + sp(m.gain), 'track-review-total');
    if (m.hires) line(dl, 'Temporary hires', sp(-m.hires));
    if (m.bought) line(dl, 'Salvage bought', sp(-m.bought));
    var after = rep.warchest + m.gain - m.hires - m.bought;
    line(dl, 'Warchest after', rep.debt ? 'In debt: half of what comes in goes to it' : after < 0 ? 'Empty: ' + sp(-after) + ' into Warchest Debt' : sp(after), after < 0 && !rep.debt ? 'bad' : null);
    body.appendChild(dl);
    var mvp = rep.pilots.filter(function (p) { return p.id === state.mvp; })[0];
    var notes = [];
    if (mvp) notes.push(mvp.name + ' is the MVP.');
    rep.pilots.forEach(function (p) { if (p.kia) notes.push(p.name + ' was killed.'); else if (p.wounded) notes.push(p.name + ' is wounded and sits out the next ' + term + '.'); });
    if (state.opforWon) lostUnits().forEach(function (u) { notes.push(u.name + ' ' + u.model + ' is salvaged by the other side.'); });
    if (rep.cadre) notes.push('Cadre Duty: the battle’s damage doesn’t stay.');
    notes.forEach(function (n) { body.appendChild(el('p', 'muted', n)); });
  }

  function render() {
    var list = steps();
    step = Math.min(step, list.length - 1);
    var name = list[step];
    body.textContent = '';
    error.textContent = '';
    stepLine.hidden = list.length < 2;
    stepLine.textContent = 'Step ' + (step + 1) + ' of ' + list.length + ': ' + { outcome: 'Outcome', pilots: 'Named pilots', hires: 'Temporary hires', salvage: 'Salvage', review: 'Review' }[name];
    ({ outcome: renderOutcome, pilots: renderPilots, hires: renderHires, salvage: renderSalvage, review: renderReview })[name]();
    renderFooter();
  }
  function renderFooter() {
    var list = steps(), last = step === list.length - 1;
    back.hidden = step === 0;
    next.hidden = last;
    go.hidden = !last;
    next.disabled = !ready(list[step]);
    go.disabled = !list.every(ready);
  }

  function load() {
    body.textContent = '';
    body.appendChild(el('p', 'muted', 'Reading the battle from MekBay…'));
    next.disabled = true; go.hidden = true; back.hidden = true; stepLine.hidden = true;
    var form = new URLSearchParams({ campaign: dialog.dataset.campaign, track: dialog.dataset.track });
    fetch('/api/hotspots/track/report', { method: 'POST', body: form, credentials: 'same-origin' }).then(function (res) {
      if (!res.ok) return res.text().then(function (t) { throw new Error(t.trim() || 'Could not read the battle.'); });
      return res.json();
    }).then(function (r) {
      rep = r;
      if (rep.pilots.length === 1 || survivors().length === 1) state.mvp = state.mvp || (survivors()[0] || {}).id || '';
      render();
    }, function (e) { body.textContent = ''; error.textContent = e.message; });
  }

  var open = document.getElementById('outcome-open');
  if (open) open.addEventListener('click', function () {
    step = 0;
    dialog.showModal();
    load();
  });
  back.addEventListener('click', function () { if (step > 0) { step--; render(); } });
  next.addEventListener('click', function () { if (!next.disabled) { step++; render(); } });
  document.getElementById('track-complete-cancel').addEventListener('click', function () { dialog.close(); });
  go.addEventListener('click', function () {
    if (go.disabled) return;
    Confirm.ask({ title: 'Complete this ' + term + '?', message: 'Its pay, pilots, damage and salvage are recorded. You can roll it back in History.', confirmLabel: 'Complete', danger: true }).then(function (yes) {
      if (!yes) return;
      go.disabled = true;
      var form = new URLSearchParams({ campaign: dialog.dataset.campaign, track: dialog.dataset.track, result: state.result, opfor_won: state.opforWon ? '1' : '', mvp: state.mvp, bonus: String(state.bonus || 0) });
      if (won()) Object.keys(state.buy).forEach(function (id) { form.append('buy', id); });
      (rep.counters || []).forEach(function (c) { form.append('counter_' + c.id, state.counters[c.id]); });
      (rep.hires || []).forEach(function (h) { if (h.killPay) form.append('hire_kills_' + h.id, state.kills[h.id] || '0'); });
      fetch('/api/hotspots/track/complete', { method: 'POST', body: form, credentials: 'same-origin' }).then(function (res) {
        if (res.ok) { location.href = location.pathname; return; }
        go.disabled = false;
        return res.text().then(function (t) { error.textContent = t.trim() || 'Could not complete the ' + term + '.'; });
      }, function () { go.disabled = false; error.textContent = 'Could not reach the server.'; });
    });
  });
})();
