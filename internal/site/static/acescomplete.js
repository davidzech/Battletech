// Complete sortie: an Aces sortie launched in MekBay, completed by the rulebook's After-Sortie Steps (pp.32-35) and its Sortie Log, as a wizard with a step
// for each: Outcome (the objectives met; a sortie whose primary objective wasn't met failed, and only the loss is recorded), Damage (each unit's, from MekBay,
// and why each unit removed in MekBay was removed), Salvage Checks and Crew Checks (each destroyed unit's, rolled here or set by hand; never rolled for the
// players), Expenses (the waypoints' SP; the rest worked out), Named pilots (the MVP, and the SP each pilot earns: their share of the earnings) and Review (the
// Sortie Log as the paper one has it). Opened from the Operation view (mekbay.js in its Aces mode), it reads the sortie's report (GET
// /api/aces/sortie/report); committing (POST /api/aces/sortie/complete) logs the sortie, grants its keywords and ends it, the server working the same sums
// out again. What has been entered is kept in the page's fragment (#complete=...), so a reload brings the wizard back where it was.
(function () {
  var dialog = document.getElementById('aces-complete-dialog');
  var open = document.getElementById('aces-complete-open');
  if (!dialog || !open || typeof dialog.showModal !== 'function') return;
  var body = document.getElementById('aces-complete-body');
  var stepTitle = document.getElementById('aces-complete-step');
  var error = document.getElementById('aces-complete-error');
  var progress = document.getElementById('aces-complete-progress');
  var bar = document.getElementById('aces-complete-bar');
  var count = document.getElementById('aces-complete-count');
  var back = document.getElementById('aces-complete-back');
  var next = document.getElementById('aces-complete-next');
  var commit = document.getElementById('aces-complete-commit');
  var el = Dom.el, commas = Dom.commas;
  var CREW = [{ value: 'fine', label: 'Crew unscathed' }, { value: 'wounded', label: 'Crew wounded' }, { value: 'killed', label: 'Crew killed' }];
  var HASH = '#complete=';
  var rep = null, state = null, step = 0;
  // How the current step was reached: 'next' (from the step before), 'back' (from the step after) or '' (opened, or restored). A check step clears its rolls
  // only when reached with Next, so going back past it and returning lets them be rolled again, while stepping back to it from the next step keeps them.
  var arrived = '';

  function percent(n, pct) { return Math.floor((n * pct + 50) / 100); } // aces.Percent
  function today() { var d = new Date(); return d.getFullYear() + '-' + String(d.getMonth() + 1).padStart(2, '0') + '-' + String(d.getDate()).padStart(2, '0'); }
  function roll2d6() { var a = 1 + Math.floor(Math.random() * 6), b = 1 + Math.floor(Math.random() * 6); return { a: a, b: b, sum: a + b }; }
  function crewResult(sum) { return sum <= 3 ? 'killed' : sum <= 6 ? 'wounded' : 'fine'; } // aces.CrewResult
  function minus(n) { return '−' + commas(n) + ' SP'; }
  function signed(n) { return (n < 0 ? '−' : '') + commas(Math.abs(n)) + ' SP'; }

  function check(label, checked, onChange, cls) {
    var wrap = el('label', 'outcome-field check themed-check' + (cls ? ' ' + cls : ''));
    var box = document.createElement('input');
    box.type = 'checkbox'; box.className = 'themed-box'; box.checked = !!checked;
    box.addEventListener('change', function () { onChange(box.checked); });
    wrap.appendChild(box);
    wrap.appendChild(el('span', null, label));
    return wrap;
  }
  function number(label, value, onChange) {
    var wrap = el('label', 'outcome-field');
    wrap.appendChild(el('span', 'outcome-label', label));
    var box = document.createElement('input');
    box.type = 'number'; box.min = 0; box.step = 1; box.inputMode = 'numeric'; box.value = value || '';
    box.placeholder = '0';
    box.setAttribute('aria-label', label);
    box.addEventListener('input', function () { var n = parseInt(box.value, 10); onChange(isNaN(n) || n < 0 ? 0 : n); });
    wrap.appendChild(box);
    return wrap;
  }
  function select(options, value, label, onChange) {
    var sel = document.createElement('select');
    sel.setAttribute('aria-label', label);
    options.forEach(function (o) { var opt = el('option', null, o.label); opt.value = o.value; if (o.value === value) opt.selected = true; sel.appendChild(opt); });
    sel.addEventListener('change', function () { onChange(sel.value); });
    return sel;
  }
  function unitRow(u) {
    var row = MechRow.build(u.view);
    if (typeof UnitCard !== 'undefined') MechRow.attachCard(row, function () { return UnitCard.forUnit(u.view); });
    return row;
  }

  // A book's primary objectives: those marked primary (alternatives: one is met), else the first.
  function primaries() {
    var out = [];
    rep.objectives.forEach(function (o, i) { if (o.primary) out.push(i); });
    return out.length || !rep.objectives.length ? out : [0];
  }
  // The most an objective can count with what is ticked (05's Show of Force: 1 with an ally), 0 for no limit; and its count, held to that.
  function limit(i) {
    var n = (rep.objectives[i] && rep.objectives[i].maxCount) || 0;
    rep.objectives.forEach(function (o, j) {
      var m = o.limits && o.limits[i];
      if (m && state.objectives[j] && (!n || m < n)) n = m;
    });
    return n;
  }
  function countOf(i) { return Math.min(state.counts[i] || 0, limit(i) || 999); }
  // A book's objective ticked, unless what it counts reached its failing count (06: 8 destroyed buildings), which fails it.
  function failed(i) { var o = rep.objectives[i]; return !!(o && o.failsAt && countOf(i) >= o.failsAt); }
  // Ticked, unless the objective that removes it is ticked too (04's Capture the Convoy removes Smooth Ride).
  function removed(i) { var o = rep.objectives[i]; return !!(o && o.notWith != null && state.objectives[o.notWith]); }
  function ticked(i) { return !!state.objectives[i] && !removed(i); }
  function isMet(i) { return ticked(i) && !failed(i); }
  // An objective met that still needs something counted.
  function uncounted() { return rep.objectives.filter(function (o, i) { return o.needsCount && isMet(i) && !countOf(i); })[0]; }
  // An objective met whose SP the players still have to enter from their book.
  function unpriced() { return rep.objectives.filter(function (o, i) { return o.spFromBook && isMet(i) && state.counts[i] == null; })[0]; }
  function primaryMet() { return rep.book ? primaries().some(isMet) : state.primaryMet; }
  // What a book's objective earns when met: its SP, and its SP for each one counted (never below 0 unless it may be).
  function earned(o, i) {
    if (o.spFromBook) return state.counts[i] || 0;
    var sp = o.sp + (o.eachSp ? o.eachSp * countOf(i) : 0);
    return sp < 0 && !o.negative ? 0 : sp;
  }
  // The destroyed units in the order the Damage step shows them: those still in the battle, then those removed in MekBay. The checks list them so too.
  function destroyed() {
    var gone = rep.units.filter(function (u) { return state.units[u.id].damage === 'destroyed'; });
    return gone.filter(function (u) { return !out(u); }).concat(gone.filter(out));
  }
  function pilotOf(unitID) { return rep.pilots.filter(function (p) { return p.unitId === unitID; })[0]; }
  function crewOf(p) { return p.unitId ? fateOf(state.units[p.unitId]) : 'fine'; } // a named pilot's fate: their unit's crew's
  // A crew's fate: a destroyed unit's, its Crew Check (or the critical hit that decided it); a unit that survived takes no check, its crew as its critical hits
  // left it (one crew hit wounds; two would have destroyed it).
  function fateOf(st) {
    if (!st) return 'fine';
    if (st.damage === 'destroyed') return st.crew || 'fine';
    return st.crew === 'wounded' ? 'wounded' : 'fine';
  }
  // What a destroyed unit's removal reason decides, which its rolls then can't: a crew-killing critical hit kills the crew; an Ammo hit without CASE or a
  // crash destroys the unit truly (no Salvage Check).
  function crewFixed(st) { return st.removed === 'crew-crit'; }
  // A unit out of play by a critical hit MekBay can't mark: deleted from the battle there (missing), or reported from its crit-roll dialog (reported).
  function out(u) { return !!(u.missing || u.reported); }
  function trulyFixed(st) { return st.removed === 'ammo' || st.removed === 'crash'; }
  // A unit that survived rolls nothing: its crew is as the report has it (u.crew: wounded by a crew hit, or stunned), also when the wizard is restored.
  function settle(st, u) {
    if (st.damage !== 'destroyed') { st.lost = false; st.crew = u.crew || 'fine'; st.salvageRoll = st.crewRoll = ''; return; }
    if (crewFixed(st)) { st.crew = 'killed'; st.crewRoll = ''; }
    if (trulyFixed(st)) { st.lost = true; st.salvageRoll = ''; }
  }

  // The Sortie Log and the pilots' shares as they stand (aces.SortieLog, aces.PilotShares): what the running line, the pilots' step and the review show.
  function compute() {
    var c = { primary: 0, other: 0, rearm: 0, wounded: 0, sizes: { destroyed: 0, crippled: 0, structure: 0, armor: 0 }, grants: rep.grants.slice() };
    if (rep.book) {
      var prim = primaries();
      rep.objectives.forEach(function (o, i) {
        if (!isMet(i)) return;
        if (prim.indexOf(i) >= 0) c.primary += earned(o, i); else c.other += earned(o, i);
        c.grants = c.grants.concat(o.grants);
      });
      (rep.results || []).forEach(function (r, i) {
        if (!state.results[i]) return;
        c.other += r.sp;
        if (r.salvageHalf) c.sizes.destroyed += r.salvageHalf; // salvage claimed: repaired as a destroyed unit
        c.grants = c.grants.concat(r.grants);
      });
      rep.outcomes.forEach(function (o) { if (o.id === state.outcome) c.grants.push(o.name); });
      rep.keywords.forEach(function (k) { if (state.keywords.indexOf(k.id) >= 0) c.grants.push(k.name); }); // ticked on the Keywords step
    } else { c.primary = state.primary; c.other = state.other; }
    c.income = percent(c.primary + c.other, rep.spPercent);
    rep.units.forEach(function (u) {
      var st = state.units[u.id];
      if (st.lost) return; // truly destroyed: gone, not rearmed or repaired
      if (u.rearm) c.rearm++;
      if (st.damage) c.sizes[st.damage] += u.halfSize;
    });
    rep.units.forEach(function (u) {
      var fate = fateOf(state.units[u.id]);
      if (fate === 'fine') return;
      if (!pilotOf(u.id) || fate === 'wounded') c.wounded++; // an unnamed crew wounded or killed is replaced; a named pilot wounded is treated
    });
    c.repairs = 0;
    Object.keys(c.sizes).forEach(function (k) { c.repairs += c.sizes[k] * rep.rates[k]; });
    c.repairs /= 2;
    c.expenses = rep.recon + (state.waypoints || 0) + c.rearm * rep.rates.rearm + c.wounded * rep.rates.wounded + (rep.newPilots || 0) * rep.rates.newPilot + c.repairs;
    c.earnings = c.income - c.expenses;
    c.took = 0; c.satOut = 0;
    rep.pilots.forEach(function (p) { if (!p.played) c.satOut++; else if (crewOf(p) !== 'killed') c.took++; });
    c.cap = rep.book ? rep.pilotSPCap : state.cap;
    c.full = 0; c.half = 0;
    if (c.earnings > 0 && rep.warchest + c.earnings > 0 && c.cap > 0 && c.took + c.satOut > 0) {
      if (c.cap * c.took + Math.floor(c.cap / 2) * c.satOut <= c.earnings) { c.full = c.cap; c.half = Math.floor(c.cap / 2); }
      else { c.full = Math.floor(2 * c.earnings / (2 * c.took + c.satOut)); c.half = Math.floor(c.full / 2); }
    }
    c.sp = function (p) { return !p.played ? c.half : crewOf(p) === 'killed' ? 0 : c.full; };
    c.pilotsSP = 0;
    rep.pilots.forEach(function (p) { c.pilotsSP += c.sp(p); });
    c.after = rep.warchest + c.earnings - c.pilotsSP;
    return c;
  }

  // The steps. Each draws its page into the body and says what still keeps Next (or Complete) back; a step with nothing to do is left out.
  var STEPS = [
    { id: 'outcome', title: 'Outcome', draw: drawOutcome, problem: function () {
      if (!rep.book || !primaryMet()) return '';
      var u = uncounted();
      if (u) return 'Count at least one for ' + u.label + ', or untick it.';
      var p = unpriced();
      if (p) return 'Enter the SP your book gives for ' + p.label + '.';
      return rep.outcomes.length && !state.outcome ? 'Choose how the sortie ended.' : '';
    } },
    { id: 'failed', title: 'Sortie failed', draw: drawFailed, only: function () { return !primaryMet(); } },
    { id: 'keywords', title: 'Keywords', draw: drawKeywords, success: true, only: function () { return rep.book && primaryMet(); } },
    { id: 'damage', title: 'Damage', draw: drawDamage, success: true, problem: function () {
      var u = rep.units.filter(function (x) { return out(x) && !state.units[x.id].removed; })[0];
      return u ? 'Provide a reason why ' + u.name + ' was removed from MekBay.' : '';
    } },
    { id: 'salvage', title: 'Salvage Checks', draw: drawSalvage, success: true, only: function () { return primaryMet() && destroyed().length > 0; }, problem: function () {
      var u = destroyed().filter(function (x) { return !trulyFixed(state.units[x.id]) && !state.units[x.id].salvageRoll; })[0];
      return u ? 'Roll the Salvage Check for ' + u.name + '.' : '';
    } },
    { id: 'crew', title: 'Crew Checks', draw: drawCrew, success: true, only: function () { return primaryMet() && destroyed().length > 0; }, problem: function () {
      var u = destroyed().filter(function (x) { var st = state.units[x.id]; return !crewFixed(st) && !x.crew && !st.crewRoll; })[0];
      return u ? 'Roll the Crew Check for ' + u.name + '.' : '';
    } },
    { id: 'pilots', title: 'Named pilots', draw: drawPilots, success: true, problem: function () {
      return compute().took > 0 && !state.mvp ? 'Choose the sortie’s MVP: a named pilot who took part and survived.' : '';
    } },
    { id: 'expenses', title: 'Expenses', draw: drawExpenses, success: true, problem: function () {
      return state.waypoints == null ? 'Enter the SP the waypoints read during the sortie cost (0 if none).' : '';
    } },
    { id: 'review', title: 'Review', draw: drawReview, success: true }
  ];
  function steps() { return STEPS.filter(function (s) { return s.only ? s.only() : !s.success || primaryMet(); }); }
  function cur() { var list = steps(); step = Math.max(0, Math.min(step, list.length - 1)); return list[step]; }

  function render() {
    var list = steps(), s = cur();
    error.textContent = '';
    body.textContent = '';
    if (step === 0) {
      body.appendChild(el('p', 'aces-complete-label', rep.label));
      if (rep.mekbay) body.appendChild(el('p', 'deploy-note', rep.mekbay));
    }
    stepTitle.hidden = false;
    stepTitle.textContent = s.title;
    s.draw();
    refresh();
    save();
  }
  // What depends on the entries without redrawing the page: how many steps there are (a destroyed unit adds the checks), the buttons, the running earnings,
  // and whether the step can be left.
  function refresh() {
    var list = steps(), s = cur(), problem = s.problem ? s.problem() : '';
    var last = step === list.length - 1;
    back.hidden = step === 0;
    next.hidden = last;
    commit.hidden = !last;
    commit.textContent = s.id === 'failed' ? 'Record the failure' : 'Complete sortie';
    progress.hidden = false;
    count.textContent = 'Step ' + (step + 1) + ' of ' + list.length;
    bar.style.width = Math.round(((step + 1) / list.length) * 100) + '%';
    next.disabled = commit.disabled = !!problem;
    next.title = commit.title = problem;
    // The sortie's earnings so far, beside the step's title, on every step of a sortie that succeeded; under the page, only what keeps Next back.
    var earnings = document.getElementById('aces-complete-earnings');
    earnings.hidden = !primaryMet() || s.id === 'review'; // the Review shows them in its Earnings block
    if (!earnings.hidden) {
      var e = compute().earnings;
      earnings.textContent = '';
      earnings.appendChild(el('span', null, 'Earnings: '));
      earnings.appendChild(el('b', e < 0 ? 'bad' : null, signed(e)));
    }
    // What keeps Next back is shown by the inputs themselves (they pulse until filled in), and in Next's tip.
  }
  function changed() { refresh(); save(); }

  // 2. Keywords (a book's sortie that succeeded): what it grants by the data (its fixed keywords, the objectives met, the outcome), locked; then the book's
  // other keywords the force doesn't hold, to tick what the book's outcome text gives that the data doesn't (Early Warning, Sendoff, ...).
  function drawKeywords() {
    var box = el('div', 'outcome-mission aces-complete-section');
    var auto = compute().grants.filter(function (n) { return !rep.keywords.some(function (k) { return k.name === n && state.keywords.indexOf(k.id) >= 0; }); });
    box.appendChild(el('h3', 'alloc-head', 'Granted by this sortie'));
    if (auto.length) {
      var got = el('ul', 'keyword-list');
      var fixes = rep.corrections.filter(function (c) { return auto.indexOf(c.grant) >= 0; });
      auto.forEach(function (n) { got.appendChild(el('li', 'keyword-chip', n + (fixes.some(function (c) { return c.grant === n; }) ? '*' : ''))); });
      box.appendChild(got);
      fixes.forEach(function (c) { box.appendChild(el('p', 'aces-correction', '* Our correction. ' + c.text)); });
    } else box.appendChild(el('p', 'muted', 'None, by the objectives you met.'));
    // The book's keywords our data doesn't grant anywhere yet, as toggle chips: added (filled, ticked) when the book's outcome text grants one.
    if (rep.keywords.length) {
      box.appendChild(el('h3', 'alloc-head', 'Also granted by the book'));
      box.appendChild(el('p', 'muted', 'If the sortie\u2019s outcome in the book grants one of these, add it.'));
      var list = el('div', 'keyword-picks');
      list.setAttribute('role', 'group');
      list.setAttribute('aria-label', 'Keywords the book grants');
      rep.keywords.forEach(function (k) {
        var on = state.keywords.indexOf(k.id) >= 0;
        var b = el('button', 'keyword-pick' + (on ? ' on' : ''), k.name);
        b.type = 'button';
        b.setAttribute('aria-pressed', on ? 'true' : 'false');
        b.addEventListener('click', function () {
          on = !on;
          state.keywords = state.keywords.filter(function (x) { return x !== k.id; });
          if (on) state.keywords.push(k.id);
          b.classList.toggle('on', on);
          b.setAttribute('aria-pressed', on ? 'true' : 'false');
          changed();
        });
        list.appendChild(b);
      });
      box.appendChild(list);
    }
    body.appendChild(box);
  }

  // 1. The outcome: the objectives met (a book's, the first its primary; a free-form force's SP as its book gives them) and how it ended.
  function drawOutcome() {
    var goals = el('div', 'outcome-mission aces-complete-section');
    if (rep.book) {
      // Several primaries are alternatives: ticking one unticks the others.
      var prim = primaries();
      rep.objectives.forEach(function (o, i) {
        var row = el('div', 'aces-complete-goal');
        var isPrimary = prim.indexOf(i) >= 0;
        var box = check(o.label + (isPrimary ? (prim.length > 1 ? ' (primary, choose one)' : ' (primary)') : ''), ticked(i), function (on) {
          if (on && isPrimary) prim.forEach(function (j) { if (j !== i) state.objectives[j] = false; });
          state.objectives[i] = on; render();
        });
        // What it counts, under its name until it is ticked (then the count asks for it); how else it fails; and, past its failing count, that it did.
        if (o.note && !(o.eachSp && ticked(i))) box.lastChild.appendChild(el('span', 'aces-objective-note', o.note));
        if (o.failNote) box.lastChild.appendChild(el('span', 'aces-objective-note aces-fail-note', o.failNote));
        if (failed(i)) box.lastChild.appendChild(el('span', 'aces-objective-note aces-fail-note', 'Failed: ' + o.failsAt + ' or more.'));
        if (removed(i)) {
          box.firstChild.disabled = true;
          box.lastChild.appendChild(el('span', 'aces-objective-note', 'Not with ' + rep.objectives[o.notWith].label + '.'));
        } else if (o.needsCount) box.lastChild.appendChild(el('span', 'aces-objective-note', 'Needs at least one.'));
        row.appendChild(box);
        if (o.grants.length) {
          var chips = el('ul', 'keyword-list');
          o.grants.forEach(function (k) { chips.appendChild(el('li', 'keyword-chip', k)); });
          row.appendChild(chips);
        }
        // An objective that counts: how many, once it is met, its SP following the count. One whose SP is the book's asks for it.
        var sp = el('b', 'aces-objective-sp', commas(ticked(i) ? earned(o, i) : (o.eachSp && !o.sp ? o.eachSp : o.sp)) + ' SP' + (o.eachSp && !o.sp && !ticked(i) ? ' each' : ''));
        if (o.spFromBook && !ticked(i)) sp.textContent = 'SP in the book';
        if (o.spFromBook && ticked(i)) {
          var priced = number('SP the book gives', state.counts[i], function () {
            var n = parseInt(price.value, 10);
            if (isNaN(n) || n < 0) delete state.counts[i]; else state.counts[i] = Math.min(9999, n);
            if (n > 9999) price.value = 9999;
            price.classList.toggle('needs-input', state.counts[i] == null);
            sp.textContent = commas(earned(o, i)) + ' SP';
            changed();
          });
          var price = priced.querySelector('input');
          price.max = 9999; price.placeholder = '';
          if (state.counts[i] === 0) price.value = 0;
          price.classList.toggle('needs-input', state.counts[i] == null);
          priced.classList.add('aces-goal-count');
          row.appendChild(priced);
        }
        if (o.eachSp && ticked(i)) {
          var most = limit(i);
          var count = number('How many: ' + o.of, state.counts[i] && countOf(i), function (n) {
            state.counts[i] = Math.min(most || 999, n);
            if (n > state.counts[i]) count.querySelector('input').value = state.counts[i];
            sp.textContent = commas(earned(o, i)) + ' SP';
            changed();
          });
          count.classList.add('aces-goal-count');
          if (most) count.querySelector('input').max = most;
          row.appendChild(count);
        }
        row.appendChild(sp);
        goals.appendChild(row);
      });
      // What the outcome text rewards beyond the objectives, ticked when it happened.
      if ((rep.results || []).some(function (r) { return !r.closed; }) && primaryMet()) {
        goals.appendChild(el('span', 'outcome-label', 'Also rewarded'));
        rep.results.forEach(function (r, i) {
          if (r.closed) return; // its Reconnaissance option wasn't taken
          var row = el('div', 'aces-complete-goal');
          row.appendChild(check(r.label, state.results[i], function (on) { state.results[i] = on; render(); }));
          if (r.grants.length) {
            var chips = el('ul', 'keyword-list');
            r.grants.forEach(function (k) { chips.appendChild(el('li', 'keyword-chip', k)); });
            row.appendChild(chips);
          }
          if (r.sp) row.appendChild(el('b', 'aces-objective-sp', commas(r.sp) + ' SP'));
          if (r.salvage) row.appendChild(el('span', 'aces-objective-note', r.salvage + ' joins your roster, its repairs as a destroyed unit on this log.'));
          goals.appendChild(row);
        });
      }
      if (rep.outcomes.length && primaryMet()) {
        var how = el('div', 'aces-complete-outcomes');
        how.setAttribute('role', 'radiogroup');
        how.appendChild(el('span', 'outcome-label', 'How it ended'));
        var name = 'aces-outcome-' + Math.random().toString(36).slice(2);
        rep.outcomes.forEach(function (o) {
          var wrap = el('label', 'outcome-field check themed-check');
          var r = document.createElement('input');
          r.type = 'radio'; r.name = name; r.value = o.id; r.className = 'themed-box'; r.checked = state.outcome === o.id;
          r.addEventListener('change', function () {
            if (!r.checked) return;
            state.outcome = o.id;
            how.querySelectorAll('input').forEach(function (i) { i.classList.remove('needs-input'); });
            changed();
          });
          if (!state.outcome) r.classList.add('needs-input');
          wrap.appendChild(r);
          wrap.appendChild(el('span', null, o.name));
          how.appendChild(wrap);
        });
        goals.appendChild(how);
      }
    } else {
      var met = el('div', 'outcome-fields');
      met.appendChild(check('Primary objective met', state.primaryMet, function (on) { state.primaryMet = on; render(); }));
      goals.appendChild(met);
      var f = el('div', 'outcome-fields');
      f.appendChild(number('Primary objective SP', state.primary, function (n) { state.primary = n; changed(); }));
      f.appendChild(number('Other objectives SP', state.other, function (n) { state.other = n; changed(); }));
      goals.appendChild(f);
    }
    if (!primaryMet()) goals.appendChild(el('p', 'deploy-note op-missing', 'Primary objective not met: the sortie failed.'));
    body.appendChild(goals);
  }

  // A failed sortie: only the loss is recorded, and it is replayed.
  function drawFailed() {
    body.appendChild(el('p', 'deploy-note op-missing', 'The primary objective wasn’t met, so the sortie failed. Only the loss is recorded: no income, expenses, keywords or pilot SP, and every unit stays as it was. The sortie must be replayed.'));
    var log = el('div', 'repair-cost aces-complete-total');
    line(log, 'Warchest', commas(rep.warchest) + ' SP, unchanged', 'aces-complete-net');
    body.appendChild(log);
  }

  // 2. Damage: each unit that took part, as MekBay's record sheets leave it (its condition chip: armor, structure or criticals, crippled or destroyed; none when
  // it is untouched; the chip's tip says what it took). A unit removed in MekBay is destroyed, and is listed apart, with why it was removed to choose.
  function damagedView(u) {
    var v = {};
    Object.keys(u.view).forEach(function (k) { v[k] = u.view[k]; });
    var d = state.units[u.id].damage;
    v.condition = d || 'pristine'; // undamaged, said so
    v.conditionNote = u.reported ? u.reportedCrit + ': reported from MekBay' : u.missing ? 'Removed from the battle in MekBay' : d ? u.detail || '' : 'Came through the sortie without damage: nothing to repair.';
    v.destroyed = d === 'destroyed';
    return v;
  }
  function drawDamage() {
    var box = el('div', 'outcome-mission aces-complete-section');
    var kept = rep.units.filter(function (u) { return !out(u); }), removed = rep.units.filter(out);
    var list = el('ul', 'mech-list aces-damage-list');
    kept.forEach(function (u) {
      var li = el('li');
      li.dataset.unit = u.id;
      var row = MechRow.build(damagedView(u));
      if (typeof UnitCard !== 'undefined') MechRow.attachCard(row, function () { return UnitCard.forUnit(u.view); });
      li.appendChild(row);
      list.appendChild(li);
    });
    box.appendChild(list);
    if (!rep.units.length) box.appendChild(el('p', 'muted', 'No units took part.'));
    body.appendChild(box);
    if (!removed.length) return;
    var gone = el('div', 'outcome-mission aces-complete-section aces-removed');
    gone.appendChild(el('h3', 'alloc-head', 'Out of play by a critical hit'));
    gone.appendChild(el('p', 'muted', removed.some(function (u) { return u.reported; })
      ? 'Destroyed by a critical hit MekBay doesn\u2019t record on the card. Those reported from MekBay\u2019s dialog have their reason chosen; provide it for the others.'
      : 'Destroyed by a critical hit MekBay doesn\u2019t record. Provide the reason for each.'));
    var goneList = el('ul', 'mech-list aces-damage-list');
    removed.forEach(function (u) {
      var st = state.units[u.id];
      var li = el('li');
      li.dataset.unit = u.id;
      var why = select([{ value: '', label: '\u2014' }].concat(u.removal || []), st.removed, 'Why ' + u.name + ' was removed', function (v) {
        st.removed = v; settle(st, u); why.classList.toggle('needs-input', !v); changed();
      });
      why.classList.add('aces-removed-why');
      why.classList.toggle('needs-input', !st.removed);
      why.addEventListener('click', function (e) { e.stopPropagation(); });
      var v = damagedView(u);
      v.side = why; // the reason, in the row's right end
      var mech = MechRow.build(v);
      if (typeof UnitCard !== 'undefined') MechRow.attachCard(mech, function () { return UnitCard.forUnit(u.view); });
      li.appendChild(mech);
      goneList.appendChild(li);
    });
    gone.appendChild(goneList);
    body.appendChild(gone);
  }

  // 3. Salvage Checks: each destroyed unit's (2D6, by its type; failed, it is truly destroyed: gone, not rearmed or repaired). Each row shows its chip:
  // Destroyed, or Truly destroyed once a roll fails, or at once for a unit no roll can save (an Ammo hit without CASE, a crash), whose Roll is greyed out.
  // A roll is made once per visit: coming back to the step (Back, then Next) clears them, so they can be rolled again.
  function salvageView(u) {
    var v = damagedView(u);
    if (state.units[u.id].lost) { v.condition = 'truly'; v.conditionNote = 'Unit is permanently removed from the campaign'; }
    return v;
  }
  function drawSalvage() {
    if (arrived === 'next') destroyed().forEach(function (u) {
      var st = state.units[u.id];
      if (!trulyFixed(st)) { st.lost = false; st.salvageRoll = ''; st.salvageDice = null; }
    });
    var box = el('div', 'outcome-mission aces-complete-section');
    box.appendChild(el('p', 'muted', 'Roll 2D6 for each destroyed unit, here or with your own dice: the number shown or more and it is salvaged, repaired as destroyed; less and it is truly destroyed, gone from the force.'));
    destroyed().forEach(function (u) {
      var st = state.units[u.id];
      var row = el('div', 'aces-complete-unit');
      row.dataset.unit = u.id;
      var slot = el('div', 'aces-unit-slot');
      function showRow() {
        slot.textContent = '';
        var mech = MechRow.build(salvageView(u));
        if (typeof UnitCard !== 'undefined') MechRow.attachCard(mech, function () { return UnitCard.forUnit(u.view); });
        slot.appendChild(mech);
      }
      showRow();
      row.appendChild(slot);
      row.appendChild(Dice.check({
        label: 'Roll', title: 'Salvage Check: 2D6, ' + u.salvage + '+ to salvage it', name: u.name,
        fixed: trulyFixed(st), dice: st.salvageDice,
        result: function (sum) { return sum >= u.salvage ? { label: 'Salvaged', kind: 'good' } : { label: 'Truly destroyed', kind: 'bad' }; },
        onResult: function (dice, sum) {
          st.salvageDice = dice;
          st.lost = sum < u.salvage;
          st.salvageRoll = sum + ' (' + dice[0] + '+' + dice[1] + '): ' + (st.lost ? 'truly destroyed' : 'salvaged');
          showRow();
          changed();
        }
      }));
      box.appendChild(row);
    });
    body.appendChild(box);
  }

  // 4. Crew Checks: each destroyed unit's crew (2D6: 2-3 killed, 4-6 wounded, 7+ unscathed), with the same dice as the Salvage Checks, unless a critical
  // hit decided it (no roll: its result shown, greyed out). A named pilot can't reroll it with Edge. Coming back to the step clears the rolls.
  // The crew a check is for, as a row the height of a unit's: a named pilot's portrait and callsign, or an unnamed crew (its unit's icon), with the unit
  // they were in and their Skill.
  function crewRow(u, p) {
    var row = personRow(p, 'In ' + u.name + (p ? '' : ' \u00b7 Skill ' + (u.view.gunnery != null ? u.view.gunnery : 4)), u.view.icon);
    row.fate(state.units[u.id].crewDice || crewFixed(state.units[u.id]) || u.crew ? state.units[u.id].crew : '');
    return row;
  }
  // A person's row (Crew Checks, Named pilots): a named pilot's portrait, callsign, a line under it and their stat strip as the Start wizard's pilot slots
  // show it (Skill, Edge, Abilities), with their pilot card on hover; or an unnamed crew with its unit's icon. row.fate(fate) puts their fate over the
  // portrait (Dom.portraitFate).
  function personRow(p, sub, icon, subClass) {
    var row = el('div', 'aces-crew-row' + (p ? ' named' : ''));
    var img = document.createElement('img');
    img.src = p ? p.portrait : icon; img.alt = '';
    img.className = p ? 'aces-crew-face' : 'aces-crew-icon';
    var face = el('span', 'aces-crew-portrait');
    face.appendChild(img);
    row.appendChild(face);
    row.fate = function (fate) { Dom.portraitFate(face, fate); };
    var who = el('div', 'aces-crew-who');
    who.appendChild(el('b', null, p ? p.callsign : 'Unnamed crew'));
    who.appendChild(el('span', subClass || null, sub));
    row.appendChild(who);
    if (p && typeof PilotCard !== 'undefined') {
      row.appendChild(PilotCard.strip(p.card));
      PilotCard.attach(row, p.card);
    }
    return row;
  }
  var CREW_RESULT = { fine: { label: 'Unscathed', kind: 'good' }, wounded: { label: 'Wounded', kind: 'warn' }, killed: { label: 'Killed', kind: 'bad' } };
  function drawCrew() {
    if (arrived === 'next') destroyed().forEach(function (u) {
      var st = state.units[u.id];
      if (!crewFixed(st) && !u.crew) { st.crew = 'fine'; st.crewRoll = ''; st.crewDice = null; }
    });
    var box = el('div', 'outcome-mission aces-complete-section');
    box.appendChild(el('p', 'muted', 'Roll 2D6 for the crew of each destroyed unit, truly destroyed or not: 2\u20133 killed, 4\u20136 wounded, 7+ unscathed. A named pilot can\u2019t reroll it with Edge.'));
    destroyed().forEach(function (u) {
      var st = state.units[u.id];
      var p = pilotOf(u.id);
      var row = el('div', 'aces-complete-unit');
      row.dataset.unit = u.id;
      var crew = crewRow(u, p);
      row.appendChild(crew);
      var fixed = crewFixed(st) || !!u.crew;
      row.appendChild(Dice.check({
        label: 'Roll', title: 'Crew: 2D6, 2\u20133 killed, 4\u20136 wounded, 7+ unscathed', name: (p ? p.callsign : u.name) + ' crew',
        fixed: fixed, fixedResult: fixed ? CREW_RESULT[st.crew] : null, dice: st.crewDice,
        result: function (sum) { return CREW_RESULT[crewResult(sum)]; },
        onResult: function (dice, sum) {
          st.crewDice = dice;
          st.crew = crewResult(sum);
          st.crewRoll = sum + ' (' + dice[0] + '+' + dice[1] + '): ' + (st.crew === 'fine' ? 'unscathed' : st.crew);
          crew.fate(st.crew);
          changed();
        }
      }));
      box.appendChild(row);
    });
    body.appendChild(box);
  }

  // The Sortie Log sheet, as Expenses and the Review lay it out: a block per entry (its name and what it counts), each line count × rate = SP, and sums
  // (captioned boxes joined by + − =, the last the result). Its boxes are filled from compute() by fill(), again whenever an entry changes.
  function logSheet() {
    var sheet = el('div', 'aces-log');
    var lines = [], fills = [];
    function sp(cls) { return el('output', 'aces-log-box aces-log-sp' + (cls ? ' ' + cls : '')); }
    function head(b, name, note) {
      var h = el('div', 'aces-log-head');
      h.appendChild(el('h4', null, name));
      h.appendChild(el('p', null, note));
      b.appendChild(h);
    }
    function signedOut(out, v) { out.textContent = (v < 0 ? '\u2212' : '') + commas(Math.abs(v)); out.classList.toggle('bad', v < 0); }
    var api = {
      el: sheet,
      // lines: { label, then value(c) | qty(c) and rate (a number or rate(c)) | field (an element, the entry) }
      block: function (name, note, ls) {
        var b = el('section', 'aces-log-block');
        head(b, name, note);
        var rows = el('div', 'aces-log-lines');
        ls.forEach(function (ln) {
          var r = el('div', 'aces-log-line');
          r.appendChild(el('span', 'aces-log-label', ln.label));
          if (ln.rate != null) {
            ln.qtyOut = el('output', 'aces-log-box aces-log-qty');
            ln.rateOut = el('span', 'aces-log-op');
            r.appendChild(ln.qtyOut);
            r.appendChild(ln.rateOut);
          } else { r.appendChild(el('span')); r.appendChild(el('span')); }
          r.appendChild(el('span', 'aces-log-op', '='));
          if (ln.field) r.appendChild(ln.field);
          else { ln.out = sp(); r.appendChild(ln.out); lines.push(ln); }
          rows.appendChild(r);
        });
        b.appendChild(rows);
        sheet.appendChild(b);
      },
      // parts: { cap, value(c) } boxes and the operators between them, as strings; the last box is the result.
      sum: function (cls, name, note, parts) {
        var b = el('section', 'aces-log-block ' + cls);
        head(b, name, note);
        var eq = el('div', 'aces-log-sum');
        parts.forEach(function (g, n) {
          if (typeof g === 'string') { eq.appendChild(el('span', 'aces-log-op', g)); return; }
          var cell = el('div', 'aces-log-cell');
          cell.appendChild(el('span', 'aces-log-cap', g.cap));
          var out = sp(n === parts.length - 1 ? 'total' : '');
          cell.appendChild(out);
          eq.appendChild(cell);
          fills.push(function (c) { signedOut(out, g.value(c)); });
        });
        b.appendChild(eq);
        sheet.appendChild(b);
      },
      total: function (label, value) {
        var t = el('div', 'aces-log-total');
        t.appendChild(el('span', null, label));
        var out = sp('total');
        t.appendChild(out);
        sheet.appendChild(t);
        fills.push(function (c) { signedOut(out, value(c)); });
      },
      fill: function () {
        var c = compute();
        lines.forEach(function (ln) {
          var rate = typeof ln.rate === 'function' ? ln.rate(c) : ln.rate;
          if (ln.rateOut) {
            ln.rateOut.textContent = '\u00d7 ' + commas(rate);
            var q = ln.qty(c);
            ln.qtyOut.textContent = commas(q);
            ln.qtyOut.classList.toggle('zero', !q);
          }
          var v = ln.qty ? ln.qty(c) * rate : ln.value(c);
          ln.out.textContent = commas(v);
          ln.out.classList.toggle('zero', !v);
        });
        fills.forEach(function (f) { f(c); });
      }
    };
    return api;
  }

  // 5. Expenses, laid out as the Sortie Log sheet: a block per expense; only the waypoints' SP is entered, the rest is worked out from the sortie.
  function drawExpenses() {
    var box = el('div', 'outcome-mission aces-complete-section');
    var log = logSheet();
    log.el.id = 'aces-expense-log';
    // The waypoints' SP: required (0 when no waypoint cost anything), empty until entered. Read as typed; tidied (digits only, no leading zeros) on leaving
    // the box, so the caret never jumps.
    var inp = document.createElement('input');
    inp.type = 'text'; inp.inputMode = 'numeric'; inp.className = 'aces-log-input';
    inp.value = state.waypoints == null ? '' : String(state.waypoints); inp.setAttribute('aria-label', 'Waypoints SP');
    var field = el('span', 'aces-log-box aces-log-field');
    field.addEventListener('click', function () { inp.focus(); });
    field.appendChild(inp);
    field.appendChild(el('span', 'aces-log-unit', 'SP'));
    field.classList.toggle('needs-input', state.waypoints == null);
    inp.addEventListener('input', function () {
      var d = inp.value.replace(/\D/g, '');
      state.waypoints = d === '' ? null : parseInt(d, 10);
      field.classList.toggle('needs-input', state.waypoints == null);
      log.fill(); changed();
    });
    inp.addEventListener('change', function () { inp.value = state.waypoints == null ? '' : String(state.waypoints); });
    var R = rep.rates;
    log.block('Reconnaissance', 'SP cost of the reconnaissance options chosen before the sortie', [{ label: 'Chosen at launch', value: function () { return rep.recon; } }]);
    log.block('Waypoints', 'SP amounts from waypoint text read during the sortie', [{ label: 'Waypoints read', field: field }]);
    log.block('Rearming', 'Units without the ENE special that took part (not truly destroyed)', [
      { label: 'Units', rate: R.rearm, qty: function (c) { return c.rearm; } }]);
    log.block('Personnel', 'Unnamed crews wounded or killed, named pilots wounded, and named pilots recruited', [
      { label: 'Wounded (or killed) crew', rate: R.wounded, qty: function (c) { return c.wounded; } },
      { label: 'New named pilots', rate: R.newPilot, qty: function () { return rep.newPilots || 0; } }]);
    log.block('Repairs', 'Total size per category; units other than \u2019Mechs count as half size', [
      ['destroyed', 'Destroyed units'], ['crippled', 'Crippled units'], ['structure', 'Structure damage or criticals'], ['armor', 'Only armor damage']
    ].map(function (k) { return { label: k[1], rate: R[k[0]], qty: function (c) { return c.sizes[k[0]] / 2; } }; }));
    log.total('Total expenses', function (c) { return c.expenses; });
    box.appendChild(log.el);
    body.appendChild(box);
    log.fill();
  }
  function line(box, label, value, cls) {
    var row = el('div', 'outcome-total-row' + (cls ? ' ' + cls : ''));
    row.appendChild(el('span', null, label));
    row.appendChild(el('b', value.charAt(0) === '\u2212' ? 'neg' : null, value)); // a cost, in red
    box.appendChild(row);
  }


  // 6. The named pilots: who took part, what befell them, the SP each earns (their share of the earnings; allocated later, on the force's page), and the MVP.
  function drawPilots() {
    var box = el('div', 'outcome-mission aces-complete-section');
    if (!rep.book) {
      var f = el('div', 'outcome-fields');
      f.appendChild(number('Pilots’ maximum SP', state.cap, function (n) { state.cap = n; drawPilotCards(); changed(); }));
      box.appendChild(f);
      box.appendChild(el('p', 'muted', 'The most SP a named pilot earns on this sortie, as its outcome gives it.'));
    }
    box.appendChild(el('p', 'muted', 'Pick the sortie’s MVP, a named pilot who took part and survived: they earn +' + rep.rates.mvp + ' SP more, which doesn’t come out of the earnings. Each pilot’s share of the earnings is on the Review.'));
    var cards = el('div', 'aces-pilot-cards');
    cards.id = 'aces-pilot-cards';
    box.appendChild(cards);
    body.appendChild(box);
    drawPilotCards();
  }
  function drawPilotCards() {
    var cards = document.getElementById('aces-pilot-cards');
    if (!cards) return;
    cards.textContent = '';
    var c = compute();
    if (state.mvp && rep.pilots.some(function (p) { return p.id === state.mvp && (!p.played || crewOf(p) === 'killed'); })) state.mvp = '';
    // With one pilot who can be the MVP (took part, survived), they are.
    var eligible = rep.pilots.filter(function (p) { return p.played && crewOf(p) !== 'killed'; });
    if (eligible.length === 1 && state.mvp !== eligible[0].id) { state.mvp = eligible[0].id; save(); }
    rep.pilots.forEach(function (p) {
      var fate = crewOf(p), isMVP = state.mvp === p.id;
      var line = el('div', 'aces-complete-unit aces-pilot-line outcome-pilot' + (isMVP ? ' aces-mvp' : ''));
      line.dataset.pilot = p.id;
      var sub = p.played ? 'In ' + (p.unit || 'the sortie') : 'Sat this one out';
      if (p.played && fate !== 'fine') sub += ' \u00b7 ' + (fate === 'killed' ? 'Killed in action' : 'Wounded');
      var row = personRow(p, sub, '', 'outcome-took' + (p.played && fate !== 'fine' ? ' outcome-bad' : ''));
      row.fate(p.played ? fate : '');
      line.appendChild(row);
      // The MVP pick, beside the row: only a pilot who took part and survived can be it.
      var side = el('div', 'aces-mvp-side');
      if (p.played && fate !== 'killed') {
        var mvp = check('MVP +' + rep.rates.mvp + ' SP', isMVP, function (on) { state.mvp = on ? p.id : ''; drawPilotCards(); changed(); }, 'outcome-mvp-pick');
        var box = mvp.querySelector('input');
        box.setAttribute('aria-label', 'MVP');
        box.dataset.mvp = p.id;
        if (!state.mvp) box.classList.add('needs-input'); // the MVP is required: every eligible box pulses until one is picked
        side.appendChild(mvp);
        // The pilot's row picks them too (the checkbox alone can untick).
        line.classList.add('aces-mvp-choice');
        row.addEventListener('click', function () {
          if (state.mvp === p.id) return;
          state.mvp = p.id; drawPilotCards(); changed();
        });
      }
      line.appendChild(side);
      cards.appendChild(line);
    });
    if (!rep.pilots.length) cards.appendChild(el('p', 'muted', 'You have no living named pilots.'));
  }

  // 7. The review: the rest of the Sortie Log (the earnings, the named pilots' shares, the warchest), then what the sortie does to the force.
  function drawReview() {
    var c = compute();
    var log = logSheet();
    log.sum('aces-log-earnings', 'Earnings', 'Total income minus total expenses', [
      { cap: 'Income', value: function (x) { return x.income; } }, '\u2212', { cap: 'Expenses', value: function (x) { return x.expenses; } }, '=',
      { cap: 'Earnings', value: function (x) { return x.earnings; } }]);
    // The named pilots' shares, out of the earnings: the sortie's cap each (half for one who sat out, none if killed), divided evenly when it falls short.
    log.block('Named pilots', 'Mandatory pilot SP drawn from earnings', [
      { label: 'Took part in sortie', rate: function (x) { return x.full; }, qty: function (x) { return x.took; } },
      { label: 'Sat out of sortie', rate: function (x) { return x.half; }, qty: function (x) { return x.satOut; } }]);
    log.sum('aces-log-warchest', 'Warchest', 'Previous warchest balance, plus the earnings after assigning Pilot SP', [
      { cap: 'Warchest', value: function () { return rep.warchest; } }, '+', { cap: 'Earnings', value: function (x) { return x.earnings; } }, '\u2212',
      { cap: 'Pilots', value: function (x) { return x.pilotsSP; } }, '=', { cap: 'Warchest after', value: function (x) { return x.after; } }]);
    log.fill();
    body.appendChild(log.el);
    var facts = el('ul', 'aces-review-facts');
    function fact(label, items) {
      if (!items.length) return;
      var li = el('li');
      li.appendChild(el('b', null, label + ': '));
      li.appendChild(document.createTextNode(items.join(', ')));
      facts.appendChild(li);
    }
    fact('Keywords granted', c.grants);
    var mvp = rep.pilots.filter(function (p) { return p.id === state.mvp; })[0];
    if (mvp) fact('MVP', [mvp.callsign + ' (+' + rep.rates.mvp + ' SP)']);
    fact('Named pilots\u2019 SP', rep.pilots.map(function (p) {
      return p.callsign + ' +' + (c.sp(p) + (p.id === state.mvp ? rep.rates.mvp : 0)) + (p.played ? '' : ' (sat out)');
    }));
    fact('Killed in action', rep.pilots.filter(function (p) { return crewOf(p) === 'killed'; }).map(function (p) { return p.callsign; }));
    fact('Wounded', rep.pilots.filter(function (p) { return crewOf(p) === 'wounded'; }).map(function (p) { return p.callsign; }));
    fact('Truly destroyed (to the Memorial)', rep.units.filter(function (u) { return state.units[u.id].lost; }).map(function (u) { return u.name; }));
    if (rep.missing && rep.missing.length) fact('Removed from the battle in MekBay', rep.missing);
    body.appendChild(facts);
  }

  // The fragment: what has been entered, and the step.
  function save() {
    if (!window.history || !history.replaceState || !state) return;
    history.replaceState(history.state, '', location.pathname + location.search + HASH + encodeURIComponent(JSON.stringify({ s: step, v: state })));
  }
  function clearSaved() {
    if (location.hash.indexOf(HASH) === 0 && window.history && history.replaceState) history.replaceState(history.state, '', location.pathname + location.search);
  }
  function fresh() {
    var st = { objectives: {}, counts: {}, results: {}, outcome: '', keywords: [], primaryMet: true, primary: 0, other: 0, cap: 0, waypoints: null, units: {}, mvp: '' };
    rep.units.forEach(function (u) { st.units[u.id] = { damage: u.damage || '', lost: false, crew: u.crew || 'fine', removed: u.reported || '', salvageRoll: '', crewRoll: '' }; if (u.reported) settle(st.units[u.id], u); });
    (rep.preset || []).forEach(function (i) { st.objectives[i] = true; }); // the primary the Reconnaissance chose (05)
    return st;
  }
  // A saved state is taken back only where it still fits the report: its units, its pilots, a number where a number goes.
  function restored(saved) {
    var st = fresh();
    if (!saved || typeof saved !== 'object') return st;
    if (typeof saved.primaryMet === 'boolean') st.primaryMet = saved.primaryMet;
    ['primary', 'other', 'cap', 'waypoints'].forEach(function (k) { if (typeof saved[k] === 'number' && saved[k] >= 0) st[k] = Math.floor(saved[k]); });
    if (saved.objectives && typeof saved.objectives === 'object') Object.keys(saved.objectives).forEach(function (i) { if (rep.objectives[i]) st.objectives[i] = !!saved.objectives[i]; });
    if (saved.counts && typeof saved.counts === 'object') Object.keys(saved.counts).forEach(function (i) {
      var n = parseInt(saved.counts[i], 10);
      if (rep.objectives[i] && rep.objectives[i].eachSp && n >= 0) st.counts[i] = Math.min(999, n);
      if (rep.objectives[i] && rep.objectives[i].spFromBook && n >= 0) st.counts[i] = Math.min(9999, n);
    });
    if (saved.results && typeof saved.results === 'object') Object.keys(saved.results).forEach(function (i) { if ((rep.results || [])[i] && !rep.results[i].closed) st.results[i] = !!saved.results[i]; });
    if (rep.outcomes.some(function (o) { return o.id === saved.outcome; })) st.outcome = saved.outcome;
    if (rep.pilots.some(function (p) { return p.id === saved.mvp; })) st.mvp = saved.mvp;
    if (Array.isArray(saved.keywords)) st.keywords = saved.keywords.filter(function (id) { return rep.keywords.some(function (k) { return k.id === id; }); });
    rep.units.forEach(function (u) {
      var s = saved.units && saved.units[u.id], t = st.units[u.id];
      if (!s || typeof s !== 'object') return;
      t.lost = !!s.lost;
      if (!u.crew && CREW.some(function (x) { return x.value === s.crew; })) t.crew = s.crew;
      if ((u.removal || []).some(function (r) { return r.value === s.removed; })) t.removed = s.removed;
      t.salvageRoll = typeof s.salvageRoll === 'string' ? s.salvageRoll.slice(0, 80) : '';
      ['salvageDice', 'crewDice'].forEach(function (k) {
        if (Array.isArray(s[k]) && s[k].length === 2) t[k] = s[k].map(function (n) { return Math.max(1, Math.min(6, parseInt(n, 10) || 1)); });
      });
      t.crewRoll = typeof s.crewRoll === 'string' ? s.crewRoll.slice(0, 80) : '';
      settle(t, u);
    });
    return st;
  }

  function request() {
    var objectives = [], counts = {}, results = [];
    Object.keys(state.objectives).forEach(function (i) {
      if (!ticked(i)) return;
      objectives.push(parseInt(i, 10));
      if (rep.objectives[i] && rep.objectives[i].eachSp) counts[i] = countOf(i);
      if (rep.objectives[i] && rep.objectives[i].spFromBook && state.counts[i] != null) counts[i] = state.counts[i];
    });
    Object.keys(state.results).forEach(function (i) { if (state.results[i] && primaryMet()) results.push(parseInt(i, 10)); });
    var units = {};
    Object.keys(state.units).forEach(function (id) { var u = state.units[id]; units[id] = { damage: u.damage, lost: u.lost, crew: u.crew, removed: u.removed }; });
    return {
      force: dialog.dataset.force, playedOn: today(), objectives: objectives, counts: counts, results: results, outcome: state.outcome,
      primaryMet: state.primaryMet, primary: state.primary, other: state.other, cap: state.cap,
      waypoints: state.waypoints || 0, units: units, mvp: state.mvp, keywords: rep.book ? state.keywords : []
    };
  }

  function start(saved) {
    error.textContent = '';
    body.textContent = '';
    stepTitle.hidden = true;
    progress.hidden = true;
    back.hidden = next.hidden = commit.hidden = true;
    body.appendChild(el('p', 'muted outcome-battle-note', 'Reading the sortie from MekBay'));
    dialog.showModal();
    fetch('/api/aces/sortie/report?force=' + encodeURIComponent(dialog.dataset.force), { credentials: 'same-origin' }).then(function (res) {
      if (!res.ok) return res.text().then(function (t) { throw new Error(t.trim() || 'Could not read the sortie.'); });
      return res.json();
    }).then(function (data) {
      if (!dialog.open) return;
      rep = data;
      state = restored(saved && saved.v);
      step = saved && typeof saved.s === 'number' ? saved.s : 0;
      render();
    }, function (err) {
      body.textContent = '';
      error.textContent = (err && err.message) || 'Could not read the sortie.';
    });
  }

  open.addEventListener('click', function () { start(null); });
  next.addEventListener('click', function () { if (next.disabled || next.hidden) return; step++; arrived = 'next'; render(); arrived = ''; });
  back.addEventListener('click', function () { if (back.hidden || step === 0) return; step--; arrived = 'back'; render(); arrived = ''; });
  document.getElementById('aces-complete-cancel').addEventListener('click', function () { dialog.close(); });
  dialog.addEventListener('click', function (e) { if (e.target === dialog) dialog.close(); });
  dialog.addEventListener('close', function () { clearSaved(); });
  document.getElementById('aces-complete-form').addEventListener('submit', function (e) {
    e.preventDefault();
    if (commit.disabled || commit.hidden || !rep) return;
    var failed = !primaryMet();
    Confirm.ask(failed ? {
      title: 'Record the failure?',
      message: 'The sortie is recorded as a loss: nothing else changes, its battle is deleted in MekBay, and you play it again.',
      confirmLabel: 'Record the failure', danger: true
    } : {
      title: 'Complete this sortie?',
      message: 'Are you sure you want to complete this sortie? You can roll it back in History.', // removed units were accounted for on the Damage step
      confirmLabel: 'Complete', danger: true
    }).then(function (yes) {
      if (!yes) return;
      commit.disabled = true;
      fetch('/api/aces/sortie/complete', {
        method: 'POST', headers: { 'Content-Type': 'application/json' }, credentials: 'same-origin', body: JSON.stringify(request())
      }).then(function (res) {
        if (res.ok) { clearSaved(); location.reload(); return; }
        commit.disabled = false;
        return res.text().then(function (t) { error.textContent = t.trim() || 'Could not complete the sortie.'; });
      }, function () { commit.disabled = false; error.textContent = 'Could not reach the server.'; });
    });
  });

  // A reload (or a bookmark) with the wizard in the URL opens it again where it was, while the sortie is still in progress.
  if (location.hash.indexOf(HASH) === 0) {
    var saved = null, deploy = document.getElementById('deploy-dialog');
    try { saved = JSON.parse(decodeURIComponent(location.hash.slice(HASH.length))); } catch (e) { saved = null; }
    if (saved && deploy && deploy.dataset.inProgress === '1') start(saved); else clearSaved();
  }
})();
