// Scenario page: the Deploy wizard. The force's mechs (its MekBay hangar) and named pilots are one shared pool, and the players divide it: each takes the mechs
// and pilots they want from what the players before them left, and the last step reviews the whole plan.
//
//   1 player:  a step to pick mechs and assign pilots, then the review (and Start battle).
//   2-4:       a "Players" picker on the first step (within the campaign's min_players and max_players), then one step per player, then the review.
// A progress bar and "Step n of m" run along the bottom.
//
// A player's mechs are the ones they tick; the Pilots tray above the list holds the named pilots nobody else has taken. Drag a pilot onto a ticked mech's slot to
// assign them (or click the pilot, then the slot, which also works by keyboard and on touch screens). A pilot drives one mech, so assigning them again moves them;
// dropping a pilot on the tray, or the x on a slot, takes them off. A mech another player took is not offered, and neither is a pilot they took.
//
// A force over the BV limit can still go on: the limit holds back only Start battle. On the review, each omnimech taken has a Reconfigure button, which opens
// the shared Reconfigure dialog (swapdialog.js) to propose another variant, typically to bring the force under the limit. A hangar's omnimechs are proposed at
// the Manage page's price (the hangar data's `paidSwaps`; it has to be fully repaired and rearmed), and the review adds the prices up as the drop cost, paid
// by Start battle from the warchest when it makes the swaps in the hangar; a scenario's own mechs (Setup.md provided_swaps) are free, and only to the variants
// the campaign's faction fields in its era. A chosen variant changes the mech everywhere (its row, BV and card, the commander strip and the review) and is sent
// as variant_unit / variant_to with the plan. Unticking a mech puts it back on its own variant.
//
// After the players' steps comes a Commander step, when the scenario chooses one (data-commander) and two or more named pilots are deployed: a click on one of
// them makes them the force's commander, whose mech MekBay marks on the record sheet (with one named pilot deployed, they command without being asked).
// The last step, Start battle, sends the whole plan to POST /api/battle/start, which checks it on the server (the same rules, over every player's mechs together), builds a
// force for each player and one for the OpFor in MekBay, saves the operation that sets them against each other, and answers with the one MekBay link the whole table opens,
// which the Operation in progress pane shows (enterOperation), with the battle's live status read every 10 seconds (refreshStatus) and the mission's actions:
// Complete mission (outcome.js) and Abort mission (roll back, or just close).
//
// The same wizard launches a BattleTech: Aces sortie from an Aces force's page (data-mode="aces", aces.go): the force's units and its named pilots who aren't
// wounded, counted in PV against the sortie's limit (the book's PV for the sortie, entered on the first page with its number and name, times the force's
// Player Force PV %), each named pilot only in a unit of their type (a BattleMech pilot in a 'Mech, a Combat Vehicle pilot in a vehicle...), a Commander step,
// and Launch sortie, which builds an Alpha Strike force per player in MekBay and one operation for them (no OpFor: Aces plays it from its AI cards). Its
// Operation view shows the link; completing the sortie is the sortie log's.
(function () {
  var dialog = document.getElementById('deploy-dialog');
  var openBtn = document.getElementById('deploy-open');
  if (!dialog || !openBtn || typeof dialog.showModal !== 'function') return;

  // The mission log's IN PROGRESS state opens the operation, like the View operation button.
  var logOpen = document.getElementById('mission-log-open');
  if (logOpen) logOpen.addEventListener('click', function () { openBtn.click(); });

  var list = document.getElementById('deploy-list');
  var meter = document.getElementById('deploy-meter');
  var status = document.getElementById('deploy-status');
  var error = document.getElementById('deploy-error');
  var go = document.getElementById('deploy-go');
  var next = document.getElementById('deploy-next');
  var back = document.getElementById('deploy-back');
  var cancel = document.getElementById('deploy-cancel');
  var tray = document.getElementById('deploy-pilots');
  var trayList = document.getElementById('deploy-pilots-list');
  var playersBox = document.getElementById('deploy-players');
  var playersPick = document.getElementById('deploy-players-pick');
  var stepTitle = document.getElementById('deploy-step');
  var review = document.getElementById('deploy-review');
  var progress = document.getElementById('deploy-progress');
  var progressTrack = document.getElementById('deploy-progress-track');
  var bar = document.getElementById('deploy-bar');
  var count = document.getElementById('deploy-count');

  var limit = parseInt(dialog.dataset.limit, 10) || 0;
  var unitLimit = parseInt(dialog.dataset.unitLimit, 10) || 0;      // the most mechs in all (a scenario rule), 0 for none
  var needPilots = dialog.dataset.pilotsRequired === '1';           // every mech taken needs a named pilot (a scenario rule)
  var maxPilots = parseInt(dialog.dataset.maxPilots, 10) || 0;      // the most named pilots in all (a Hot Spots track's 4), 0 for no limit
  var choosesCommander = dialog.dataset.commander === '1';          // the scenario has one of the deployed named pilots command the force
  var commander = '';     // the named pilot chosen on the Commander step (a name), '' until one is chosen
  var aces = dialog.dataset.mode === 'aces';
  // What the campaign calls the thing started here: "scenario" (a Classic campaign's mission_term) or "sortie" (Aces). Classic and Aces word their start,
  // view, complete and abort steps the same way, with it.
  var term = dialog.dataset.term || (aces ? 'sortie' : 'scenario');
  var Term = term.charAt(0).toUpperCase() + term.slice(1);
  var query = aces ? 'force=' + encodeURIComponent(dialog.dataset.force) : 'campaign=' + encodeURIComponent(dialog.dataset.campaign) + '&scenario=' + encodeURIComponent(dialog.dataset.scenario);
  var POINTS = aces ? 'PV' : 'BV';                                   // what the force is counted in
  var UNIT = aces ? ['unit', 'units'] : ['mech', 'mechs'];           // what it is made of, singular and plural
  function units_(n) { return n === 1 ? UNIT[0] : UNIT[1]; }
  var loadUrl = aces ? dialog.dataset.loadUrl : '/api/mekbay/hangar?' + query;
  var startUrl = aces ? dialog.dataset.startUrl : '/api/battle/start';
  var abortUrl = aces ? dialog.dataset.abortUrl : '/api/battle/abort';
  var statusUrl = aces ? '/api/aces/sortie/status?force=' + encodeURIComponent(dialog.dataset.force) : '/api/battle/status?' + query; // how it stands, read live
  // An Aces sortie's own fields, on the first page: its number and name in the book, and the PV the book lets the force field, which the force's Player Force
  // PV % scales into the limit.
  var pvPercent = parseInt(dialog.dataset.pvPercent, 10) || 100;
  // A coded campaign's sortie page launches that sortie: its number, name and book PV come with the dialog (data-sortie-*) and can't be changed.
  var sortieFixed = aces && !!dialog.dataset.sortieName;
  var sortie = sortieFixed ? { number: dialog.dataset.sortieNumber || '', name: dialog.dataset.sortieName, bookPV: dialog.dataset.sortiePv || '', recon: '' } : { number: '', name: '', bookPV: '', recon: '' };
  // A book sortie's Reconnaissance options the force may take (data-sortie-recon: [{i, label, cost, max, read}]), ticked instead of typing what was spent;
  // null when the book gives none. reconPicks: option index -> how many times taken.
  var reconOptions = null;
  try { if (dialog.dataset.sortieRecon) reconOptions = JSON.parse(dialog.dataset.sortieRecon); } catch (e) { reconOptions = null; }
  var reconPicks = {};
  var reconOne = !!dialog.dataset.sortieReconOne; // the book has the players take exactly one option (05): radio buttons, and the wizard waits for one
  function reconTotal() {
    var t = 0;
    (reconOptions || []).forEach(function (o) { t += (reconPicks[o.i] || 0) * o.cost; });
    return t;
  }
  function sortieLimit() { var n = parseInt(sortie.bookPV, 10); return n > 0 ? Math.round(n * pvPercent / 100) : 0; }
  function sortieProblem() {
    if (!aces) return '';
    if (!String(sortie.name).trim()) return 'Give the sortie its name.';
    if (!sortieLimit()) return 'Enter the PV the book lists for this sortie.';
    if (reconOne && reconOptions && reconOptions.length && !reconOptions.some(function (o) { return reconPicks[o.i] > 0; })) return 'Choose one of the sortie\u2019s Reconnaissance options.';
    return '';
  }
  // Which units a named pilot can take (Aces): a pilot's type against the unit's Alpha Strike type. VTOLs are combat vehicles; a support vehicle counts as one.
  var FLIES = { BM: ['BM', 'IM'], CV: ['CV', 'SV'], BA: ['BA'] };
  function canFly(p, u) { return !aces || !p || !u || (FLIES[p.type] || []).indexOf(u.asType) >= 0; }
  function pts(u) { return aces ? (u.pv || 0) : u.bv; }
  var dragging = ''; // the pilot being dragged, so a row can tell (dragover can't read the drag's data) whether it takes them
  var MAX = 6; // the most players a battle can have (mekbay.MaxPlayers on the server; a Classic campaign allows at most 4, an Aces campaign 6)
  var maxPlayers = Math.min(MAX, Math.max(1, parseInt(dialog.dataset.maxPlayers, 10) || 1));
  var minPlayers = Math.min(maxPlayers, Math.max(1, parseInt(dialog.dataset.minPlayers, 10) || 1));

  var units = [];         // the hangar's mechs, as the server describes them
  var provided = false;   // the scenario provides its own mechs in place of the hangar
  var swaps = false;      // the review offers to reconfigure the omnimechs taken (see the top of the file)
  var paidSwaps = false;  // ... at a price, paid by Start battle (a hangar's mechs; a scenario's own are free)
  var warchest = 0;       // the SP there is to pay for them
  var variants = {};      // unit ID -> the MekBay unit ID of the variant it was reconfigured to (only for a unit that was)
  var original = {};      // unit ID -> the named pilot the hangar has in it now, if any
  var plans = [];         // per player: { selected: { unitId: true }, crew: { unitId: pilot name } }
  // The count chosen when the campaign was started is where every deploy begins (the picker can change it for one deploy); a run from before that was
  // asked, or a count outside the range, starts at the minimum.
  var defaultPlayers = Math.min(maxPlayers, Math.max(minPlayers, parseInt(dialog.dataset.defaultPlayers, 10) || minPlayers));
  var playerCount = defaultPlayers;
  var step = 0;
  var finished = null;    // the server's answer once the battle has been started: the link the table opens
  var title = document.getElementById('deploy-title');
  var cachedStatus = null; // the last status read of the battle, embedded by the page: it paints at once while a fresh read is made
  try { cachedStatus = dialog.dataset.cachedStatus ? JSON.parse(dialog.dataset.cachedStatus) : null; } catch (e) { cachedStatus = null; }
  var operationUrl = dialog.dataset.operationUrl || ''; // the table's link, known from the page, so it shows before anything is read from MekBay
  var inProgress = dialog.dataset.inProgress === '1'; // the scenario has a battle going: the dialog opens on its Operation in progress view
  var opActions = document.getElementById('op-actions');
  var abortOpen = document.getElementById('abort-open');
  var statusData = null;  // the battle's live status as the server last read it from MekBay: { url, operation, forces: [{ name, alignment, units }], updatedAt }
  var statusBusy = false;
  var statusTimer = null;
  // The copy-to-clipboard icon (two overlapping sheets), and the check it turns into once the link is copied.
  var COPY_ICON = '<svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="9" y="9" width="12" height="12" rx="1.5"/><path d="M5 15H4.5A1.5 1.5 0 0 1 3 13.5v-9A1.5 1.5 0 0 1 4.5 3h9A1.5 1.5 0 0 1 15 4.5V5"/></svg>';
  var COPIED_ICON = '<svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M20 6 9 17l-5-5"/></svg>';
  var QR_ICON = '<svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3" y="3" width="7" height="7"/><rect x="14" y="3" width="7" height="7"/><rect x="3" y="14" width="7" height="7"/><path d="M14 14h3v3h-3zM20 14v.01M14 20h.01M17 20h4v-3"/></svg>';
  var POLL_MS = 10000;    // how often an open Operation in progress view asks again
  var touched = false;    // the player has changed something, so a fresh read of the hangar must not undo it
  var busy = false;
  var held = '';          // a pilot picked up by clicking, waiting to be put in a mech
  // The hangar as the page loaded it, embedded in it: shown at once when the popup opens, then replaced by the server's current one (it may have changed since).
  var cachedData = null;
  try { cachedData = JSON.parse(dialog.dataset.hangar || 'null'); } catch (e) { cachedData = null; }

  // The campaign's living named pilots, as Page.PilotsJSON sends them.
  var pilots = [];
  try { pilots = JSON.parse(dialog.dataset.pilots || '[]') || []; } catch (e) { pilots = []; }
  // A wounded pilot sits this mission out (the server refuses them too): shown in the tray, greyed and not to be assigned, but out of the pilots to place.
  var woundedPilots = pilots.filter(function (p) { return p.wounded; });
  pilots = pilots.filter(function (p) { return !p.wounded; });
  // (An Aces force's page sets the catalog itself, aces.js, and gives no data-abilities.)
  if (typeof AbilityCard !== 'undefined' && dialog.dataset.abilities) { try { AbilityCard.setCatalog(JSON.parse(dialog.dataset.abilities || '[]')); } catch (e) { /* no catalog: the chips just won't explain themselves */ } }

  var fmt = Dom.commas;
  var el = Dom.el;

  // ---- The plan
  function plan(i) { if (!plans[i]) plans[i] = { selected: {}, crew: {} }; return plans[i]; }
  // An Aces sortie has a page of its own first (its players, number, name and PV), before the players' steps: lead is how many steps come before them, and ps()
  // the player whose step it is.
  var lead = aces ? 1 : 0;
  function ps() { return step - lead; }
  function isSortieStep() { return aces && step === 0; }
  function cur() { return plan(ps()); }
  // The steps: one per player, then the Commander step when there is a commander to choose, then the review.
  function stepCount() { return lead + playerCount + (needCommander() ? 1 : 0) + 1; }
  function isPlayerStep() { return step >= lead && ps() < playerCount; }
  function isCommanderStep() { return needCommander() && step === lead + playerCount; }
  // A mech the review offers to reconfigure: the scenario or the hangar allows it and the mech has another variant (for a scenario's own mechs, one the
  // campaign's faction fields; the Manage page's dialog lists a hangar's all, behind a box).
  function configurable(u) { return swaps && (u.swapOptions || []).some(function (o) { return paidSwaps || o.available !== false; }); }
  // What reconfiguring a mech to its proposed variant costs (0 when it isn't, or for a scenario's own mechs), and the whole plan's: the drop cost.
  function swapCost(u) {
    var o = paidSwaps && u && variants[u.id] && VariantPicker.option(u, variants[u.id]);
    return o ? o.cost : 0;
  }
  function dropCost() {
    var t = 0;
    for (var i = 0; i < playerCount; i++) units.forEach(function (u) { if (plan(i).selected[u.id]) t += swapCost(u); });
    return t;
  }
  // A mech as it will be flown: reconfigured to its chosen variant (name, model, BV, role, icon, card), or as it is. It keeps its ID, so ticks and pilots stay on it.
  function effective(u) {
    var o = u && variants[u.id] && VariantPicker.option(u, variants[u.id]);
    if (!o) return u;
    var v = {};
    Object.keys(u).forEach(function (k) { v[k] = u[k]; });
    ['name', 'model', 'bv', 'role', 'icon', 'class', 'tons', 'mekbayUrl', 'card', 'pv', 'asSize', 'asType', 'asCard'].forEach(function (k) { if (k in o || !aces) v[k] = o[k]; });
    v.from = u.model;
    return v;
  }
  // A row's view of a mech: a reconfigured one says which variant it was and is ("Prime → A").
  function labelled(v) {
    if (!v || !v.from) return v;
    var out = {};
    Object.keys(v).forEach(function (k) { out[k] = v[k]; });
    out.model = (v.from || 'Standard') + ' \u2192 ' + (v.model || '');
    return out;
  }
  function isReview() { return step === stepCount() - 1; }
  function isLast() { return step === stepCount() - 1; }
  // The named pilots in the plan's mechs, in player and mech order: [{ name, unit, player }].
  function deployedPilots() {
    var out = [];
    for (var i = 0; i < playerCount; i++) {
      units.forEach(function (u) {
        var name = plan(i).selected[u.id] && plan(i).crew[u.id];
        if (name && pilotNamed(name)) out.push({ name: pilotNamed(name).name, unit: effective(u), player: i + 1 });
      });
    }
    return out;
  }
  function needCommander() { return choosesCommander && deployedPilots().length > 1; }
  // Who commands the force: nobody when the scenario has no commander or no named pilot is deployed, the only one when there is one, else the one chosen
  // (while they are still deployed).
  function effectiveCommander() {
    var d = deployedPilots();
    if (!choosesCommander || !d.length) return '';
    if (d.length === 1) return d[0].name;
    for (var i = 0; i < d.length; i++) if (same(d[i].name, commander)) return d[i].name;
    return '';
  }
  function unitById(id) { for (var i = 0; i < units.length; i++) if (units[i].id === id) return units[i]; return null; }
  function pilotNamed(name) {
    var lower = String(name || '').toLowerCase();
    for (var i = 0; i < pilots.length; i++) if (pilots[i].name.toLowerCase() === lower) return pilots[i];
    return null;
  }
  function same(a, b) { return String(a).toLowerCase() === String(b).toLowerCase(); }
  function takenElsewhere(id) {
    for (var j = 0; j < playerCount; j++) if (j !== ps() && plan(j).selected[id]) return true;
    return false;
  }
  function pilotElsewhere(name) {
    for (var j = 0; j < playerCount; j++) {
      if (j === ps()) continue;
      for (var id in plan(j).crew) if (plan(j).crew[id] && same(plan(j).crew[id], name)) return true;
    }
    return false;
  }
  function unitOf(name) {
    var crew = cur().crew;
    for (var id in crew) if (crew[id] && same(crew[id], name)) return id;
    return '';
  }
  function bvOf(i) {
    var bv = 0;
    units.forEach(function (u) { if (plan(i).selected[u.id]) bv += pts(effective(u)); });
    return bv;
  }
  function countOf(i) {
    var n = 0;
    units.forEach(function (u) { if (plan(i).selected[u.id]) n++; });
    return n;
  }
  // Whether players 1 to i+1 between them leave fewer mechs than there are players after them: each later player needs one to take (a destroyed mech, or
  // one the catalog doesn't know, can't be). It holds that player's Next back.
  function leavesTooFew(i) {
    var later = playerCount - 1 - i;
    if (later <= 0) return false;
    var left = 0;
    units.forEach(function (u) {
      if (u.destroyed || u.unknown) return;
      for (var j = 0; j <= i; j++) if (plan(j).selected[u.id]) return;
      left++;
    });
    return left < later;
  }
  function totalBV() { var t = 0; for (var i = 0; i < playerCount; i++) t += bvOf(i); return t; }
  function totalCount() { var t = 0; for (var i = 0; i < playerCount; i++) t += countOf(i); return t; }
  function overBV() { return limit > 0 && totalBV() > limit; }
  function overUnits() { return unitLimit > 0 && totalCount() > unitLimit; }
  function over() { return overBV() || overUnits(); }
  // A mech not taken yet that would bring the force past its BV (PV) limit: it can't be taken until others make room (or it is reconfigured to a cheaper
  // variant, which its Reconfigure button still offers), so the force normally never goes over.
  function tooDear(u) { return limit > 0 && !cur().selected[u.id] && totalBV() + pts(effective(u)) > limit; }
  function blocked(u) { return countOf(ps()) >= roomFor(ps()) || tooDear(u); } // a mech not taken yet can't be: no room for it
  // The most mechs player i may take under the scenario's unit limit: every other player needs at least one, so a player who has taken none yet still
  // holds a place (with a limit of 2 and two players, each takes one). Infinity without a limit.
  function roomFor(i) {
    if (!(unitLimit > 0)) return Infinity;
    var others = 0;
    for (var j = 0; j < playerCount; j++) if (j !== i) others += Math.max(countOf(j), 1);
    return unitLimit - others;
  }
  // Mechs a player has taken that have no named pilot, when the scenario requires one on each.
  function unmanned(i) {
    if (!needPilots) return 0;
    var n = 0;
    units.forEach(function (u) { if (plan(i).selected[u.id] && !plan(i).crew[u.id]) n++; });
    return n;
  }
  function anyUnmanned() { for (var i = 0; i < playerCount; i++) if (unmanned(i)) return true; return false; }

  // ---- Assigning pilots (to the current player's mechs)
  // Puts a named pilot in one of this player's mechs. A mech not taken yet is taken by it (one action: take the mech and crew it), when the scenario's unit limit
  // leaves room, the same rule as its checkbox.
  function assign(unitId, name) {
    var p = pilotNamed(name);
    if (!p || pilotElsewhere(p.name)) return;
    if (!canFly(p, unitById(unitId))) { error.textContent = p.name + ' is a ' + (p.rank || p.type) + ' pilot and can only pilot units of that type.'; held = ''; render(); return; }
    if (maxPilots && !unitOf(p.name) && pilotsAssigned() >= maxPilots) { error.textContent = 'At most ' + maxPilots + ' named pilots take part.'; held = ''; render(); return; }
    if (!cur().selected[unitId]) {
      var u = unitById(unitId);
      if (!u || u.destroyed || u.unknown || takenElsewhere(unitId) || blocked(u)) return;
      cur().selected[unitId] = true;
    }
    for (var id in cur().crew) if (cur().crew[id] && same(cur().crew[id], p.name)) delete cur().crew[id]; // one pilot, one mech
    cur().crew[unitId] = p.name;
    touched = true;
    held = '';
    error.textContent = '';
    render();
  }
  // Named pilots assigned in all, by every player.
  function pilotsAssigned() {
    var n = 0;
    for (var i = 0; i < playerCount; i++) for (var id in plan(i).crew) if (plan(i).crew[id]) n++;
    return n;
  }
  function unassign(name) {
    var id = unitOf(name);
    if (id) delete cur().crew[id];
    touched = true;
    held = '';
    render();
  }
  function dragName(e) {
    var raw = e.dataTransfer ? e.dataTransfer.getData('text/plain') : '';
    return raw.indexOf('pilot:') === 0 ? raw.slice(6) : '';
  }
  function makeDraggable(node, name) {
    node.draggable = true;
    node.addEventListener('dragstart', function (e) {
      e.dataTransfer.setData('text/plain', 'pilot:' + name);
      dragging = name;
      markCompatible(name);
      e.dataTransfer.effectAllowed = 'move';
      node.classList.add('dragging');
      dialog.classList.add('pilot-dragging'); // while a pilot is dragged, only the slot it would go in lights up (style.css)
    });
    node.addEventListener('dragend', function () {
      dragging = '';
      markCompatible(held);
      stopDragScroll();
      node.classList.remove('dragging');
      dialog.classList.remove('pilot-dragging');
      // A drag given up (Escape, or let go elsewhere) leaves no drop target lit. Only the drop targets: the BV meter and the totals use .over too, for over the limit.
      dialog.querySelectorAll('.deploy-slot.over, .deploy-pilots.over').forEach(function (o) { o.classList.remove('over'); });
    });
  }

  // While a pilot is dragged or held (Aces: a pilot takes only units of their type), the rows of the units they can't take are greyed out; nothing otherwise.
  function markCompatible(name) {
    var p = name ? pilotNamed(name) : null;
    Object.keys(rows).forEach(function (id) {
      var r = rows[id];
      r.li.classList.toggle('incompatible', !!p && !r.unavailable && !canFly(p, r.u));
    });
  }

  // The compact pilot card's parts (pilotcard.js): the portrait, name and a line, and the strip of four levels.
  var statSummary = PilotCard.summary, statStrip = PilotCard.strip, pilotTop = PilotCard.top;

  // The tray: the named pilots no other player has taken. One already in this player's mech says which, and can be picked up to move or remove them.
  function renderTray() {
    var mine = pilots.filter(function (p) { return !pilotElsewhere(p.name); });
    tray.hidden = !(pilots.length || woundedPilots.length) || !isPlayerStep() || !!finished;
    trayList.textContent = '';
    mine.forEach(function (p) {
      var inUnit = unitById(unitOf(p.name));
      var chip = el('button', 'deploy-pilot' + (held === p.name ? ' held' : '') + (inUnit ? ' assigned' : ''));
      chip.type = 'button';
      chip.setAttribute('aria-pressed', held === p.name ? 'true' : 'false');
      chip.setAttribute('aria-label', p.name + ', ' + statSummary(p) + (inUnit ? ', in ' + inUnit.name : ''));
      chip.appendChild(pilotTop(p, inUnit ? 'in ' + inUnit.name : (p.rank || 'Unassigned')));
      chip.appendChild(statStrip(p));
      if (typeof PilotCard !== 'undefined') PilotCard.attach(chip, p);
      chip.addEventListener('click', function () { held = held === p.name ? '' : p.name; render(); });
      makeDraggable(chip, p.name);
      trayList.appendChild(chip);
    });
    // The wounded, after them: the same chip, greyed, with the wounded cross on the portrait; not to be picked up or dragged.
    woundedPilots.forEach(function (p) {
      var chip = el('div', 'deploy-pilot wounded');
      chip.setAttribute('aria-disabled', 'true');
      chip.setAttribute('aria-label', p.name + ', wounded: sits this one out');
      chip.title = p.name + ' is wounded and sits this one out.';
      var top = pilotTop(p, 'Wounded');
      var img = top.querySelector('.deploy-portrait');
      if (img) {
        var face = el('span', 'deploy-portrait-wrap');
        img.parentNode.insertBefore(face, img);
        face.appendChild(img);
        Dom.portraitFate(face, 'wounded');
      }
      chip.appendChild(top);
      chip.appendChild(statStrip(p));
      if (typeof PilotCard !== 'undefined') PilotCard.attach(chip, p);
      trayList.appendChild(chip);
    });
    dialog.classList.toggle('holding-pilot', !!held);
  }
  // The tray also takes a pilot back off a mech.
  tray.addEventListener('dragover', function (e) { if (dragName(e) || (e.dataTransfer && e.dataTransfer.types && e.dataTransfer.types.indexOf('text/plain') >= 0)) { e.preventDefault(); tray.classList.add('over'); } });
  tray.addEventListener('dragleave', function () { tray.classList.remove('over'); });
  tray.addEventListener('drop', function (e) {
    e.preventDefault();
    tray.classList.remove('over');
    var name = dragName(e);
    if (name && unitOf(name)) unassign(name);
  });

  // A mech's pilot slot: the pilot in it (draggable, with an x), a dashed place to drop one, or, for a mech this player isn't taking, a disabled hint.
  function slot(u, unavailable) {
    var box = el('div', 'deploy-slot' + (unavailable ? ' unavailable' : ''));
    if (!pilots.length || unavailable) return box;
    var picked = !!cur().selected[u.id];
    // A mech not taken yet still takes a pilot (which takes the mech too), unless the unit limit or the BV (PV) limit leaves no room for it.
    if (!picked && blocked(u)) {
      box.classList.add('disabled');
      box.appendChild(el('span', 'deploy-slot-empty', countOf(ps()) >= roomFor(ps()) ? 'Mech limit reached' : 'Over the ' + POINTS + ' limit'));
      return box;
    }
    if (!picked) box.classList.add('unpicked');
    var p = picked ? pilotNamed(cur().crew[u.id]) : null;
    if (p) {
      box.classList.add('filled');
      var top = pilotTop(p, p.rank || 'Pilot');
      var x = el('button', 'deploy-slot-x', '×');
      x.type = 'button';
      x.title = 'Take ' + p.name + ' out of this mech';
      x.setAttribute('aria-label', 'Take ' + p.name + ' out of ' + u.name);
      x.addEventListener('click', function (e) { e.stopPropagation(); unassign(p.name); });
      top.appendChild(x);
      box.appendChild(top);
      box.appendChild(statStrip(p));
      makeDraggable(box, p.name);
    } else {
      var heldPilot = held && pilotNamed(held);
      if (heldPilot && !canFly(heldPilot, u)) { box.classList.add('incompatible'); box.appendChild(el('span', 'deploy-slot-empty', 'Not a ' + (heldPilot.rank || heldPilot.type) + ' unit')); }
      else box.appendChild(el('span', 'deploy-slot-empty', held ? 'Put ' + held + ' here' : 'Drop a pilot here'));
    }
    // A click puts the pilot being held in this mech (this is also how it works by keyboard or on a touch screen). The slot itself stays a plain box (the drop
    // target, and the drag source of the pilot in it): a real button (.deploy-slot-put), stretched over the whole slot, takes the click and the keyboard focus,
    // and the × sits above it beside it rather than inside it, so no button is nested in another.
    var putBtn = el('button', 'deploy-slot-put');
    putBtn.type = 'button';
    putBtn.setAttribute('aria-label', 'Pilot for ' + u.name + (p ? ': ' + p.name + ', ' + statSummary(p) : picked ? '' : ' (not taken yet: a pilot placed here takes it)'));
    // Enter with no pilot held is left to the wizard (Next, wizardkeys.js), as on the rest of the step.
    putBtn.setAttribute('data-wizard-enter', '');
    function put() { if (held) assign(u.id, held); }
    putBtn.addEventListener('click', put);
    // While a pilot is held, Enter and Space put them here (and the wizard leaves Enter alone).
    putBtn.addEventListener('keydown', function (e) { if (held && (e.key === 'Enter' || e.key === ' ')) { e.preventDefault(); put(); } });
    box.insertBefore(putBtn, box.firstChild); // first, so it comes before the × in the tab order
    // The pilot's card shows on hovering or focusing the button, which covers the slot (style.css lights the slot while it is open).
    if (p && typeof PilotCard !== 'undefined') PilotCard.attach(putBtn, p); // dropping a pilot is taken by the whole row (dropOnRow)
    return box;
  }

  // A pilot can be dropped anywhere on a mech's row, its mech as well as its slot: the slot is what lights up, as it is where the pilot goes. A row whose slot
  // can't take one (an unavailable mech, or the mech limit reached) takes no drop.
  function dropOnRow(li, u) {
    function target() {
      var s = li.querySelector(':scope > .deploy-slot');
      if (dragging && !canFly(pilotNamed(dragging), u)) return null; // a pilot of another type: this unit takes no drop
      return s && !s.classList.contains('unavailable') && !s.classList.contains('disabled') ? s : null;
    }
    li.addEventListener('dragover', function (e) {
      var s = target();
      if (!s) return;
      e.preventDefault();
      s.classList.add('over');
    });
    // Moving between the row's parts fires dragleave on the row too: only leaving the row itself takes the highlight off.
    li.addEventListener('dragleave', function (e) {
      if (e.relatedTarget && li.contains(e.relatedTarget)) return;
      var s = li.querySelector(':scope > .deploy-slot');
      if (s) s.classList.remove('over');
    });
    li.addEventListener('drop', function (e) {
      var s = target();
      if (!s) return;
      e.preventDefault();
      s.classList.remove('over');
      var name = dragName(e);
      if (name) assign(u.id, name);
    });
  }

  // Hovering (or focusing) a mech row of the review or the Operation in progress view shows the unit's card, as the Manage page's Hangar rows do: under the row,
  // right-aligned with it, the row lit while it is open; the row's status pills have cards of their own, so coming back off a pill brings the unit's card back.
  // A row of the review or the Operation in progress view: the mech row with the small "opens in a new tab" icon after the name, to the unit's page on MekBay
  // (as the Hangar rows have; the steps where mechs are ticked and crewed don't), and the unit's hover card.
  function infoRow(view, u) {
    var v = {};
    Object.keys(view).forEach(function (k) { v[k] = view[k]; });
    if (u && u.mekbayUrl) v.externalUrl = u.mekbayUrl;
    var row = MechRow.build(v);
    if (u && typeof UnitCard !== 'undefined') MechRow.attachCard(row, function () { return UnitCard.forUnit(u); });
    return row;
  }

  var viewOf = MechRow.withoutPilot;

  function row(u) {
    var unavailable = u.destroyed || u.unknown || u.resting; // a resting mech was repaired this month and misses this track
    var li = el('li', 'deploy-unit' + (unavailable ? ' unavailable' : '') + (cur().selected[u.id] ? ' picked' : '') + (!unavailable && tooDear(u) ? ' too-dear' : ''));
    var label = el('label');
    var box = document.createElement('input');
    box.type = 'checkbox';
    box.className = 'themed-box';
    box.checked = !!cur().selected[u.id];
    // A scenario's unit limit is reached (counting a mech kept for every other player), or a mech would bring the force past its BV (PV) limit: the mechs
    // not yet taken that way can't be.
    box.disabled = unavailable || (!cur().selected[u.id] && blocked(u));
    box.title = !unavailable && tooDear(u) ? 'Taking this ' + UNIT[0] + ' would go over the ' + POINTS + ' limit: put another back to make room.' : '';
    if (u.resting) { li.title = box.title = 'Repaired this month: it misses this track.'; }
    box.addEventListener('change', function () {
      touched = true;
      var reconfigured = !!variants[u.id];
      if (box.checked) cur().selected[u.id] = true; else { delete cur().selected[u.id]; delete cur().crew[u.id]; delete variants[u.id]; } // a mech not being taken has no pilot, and is back on its own variant
      error.textContent = '';
      ticked(u.id, reconfigured);
    });
    label.appendChild(box);
    var mech = mechRowOf(u);
    label.appendChild(mech);
    li.appendChild(label);
    var place = null;
    if (pilots.length) {
      li.classList.add('has-slot');
      place = slot(u, unavailable);
      li.appendChild(place);
      dropOnRow(li, u);
    }
    rows[u.id] = { u: u, li: li, box: box, mech: mech, slot: place, unavailable: unavailable };
    return li;
  }

  // A mech step's row for a mech, as it will be flown (the pilot's skills are shown in the slot), with its Reconfigure button when it is an omnimech. The button
  // sits in the row's label, but a click on it doesn't tick the box (a label ignores clicks on buttons inside it). Its unit card shows on hover, in the
  // configuration it will be flown in.
  function mechRowOf(u) {
    var shown = labelled(effective(u));
    var view = {};
    var base = pilots.length ? viewOf(shown) : shown;
    Object.keys(base).forEach(function (k) { view[k] = base[k]; });
    if (configurable(u)) view.actions = [reconfigureAction(u)];
    var built = MechRow.build(view);
    if (typeof UnitCard !== 'undefined') MechRow.attachCard(built, function () { var e = effective(u); return UnitCard.forUnit(pilots.length ? viewOf(e) : e); });
    return built;
  }

  // The list's rows by unit ID, so ticking a mech can update the list in place: rebuilding every row on each tick made the icons and portraits flash.
  var rows = {};

  // ticked updates the list after a mech is taken or put back, keeping every row that hasn't changed. The ticked row takes its new state (and, if it
  // was reconfigured, its own variant back); for the others only the tickbox and an empty slot can change, when the unit limit is reached or freed (a
  // filled slot belongs to a taken mech, which a tick elsewhere leaves alone).
  function ticked(id, reconfigured) {
    if (typeof MechRow.hideTip === 'function') MechRow.hideTip(); // the ticked row's slot is about to be replaced, so a card open on it would point at nothing
    Object.keys(rows).forEach(function (k) {
      var r = rows[k];
      if (!r.li.isConnected) { delete rows[k]; return; }
      var taken = !!cur().selected[k];
      r.li.classList.toggle('picked', taken);
      r.box.checked = taken;
      r.box.disabled = r.unavailable || (!taken && blocked(r.u));
      r.li.classList.toggle('too-dear', !taken && !r.unavailable && tooDear(r.u));
      r.box.title = !taken && !r.unavailable && tooDear(r.u) ? 'Taking this ' + UNIT[0] + ' would go over the ' + POINTS + ' limit: put another back to make room.' : '';
      if (k === id && reconfigured) {
        var mech = mechRowOf(r.u);
        r.mech.replaceWith(mech);
        r.mech = mech;
      }
      // The Reconfigure button follows the tickbox: a mech that can't be taken can't be reconfigured into the force either.
      var btn = r.mech.querySelector('.mr-action');
      if (btn) {
        var state = reconfigureState(r.u);
        btn.disabled = state.disabled;
        btn.title = state.title;
      }
      if (r.slot && (k === id || !taken)) {
        var place = slot(r.u, r.unavailable);
        r.slot.replaceWith(place);
        r.slot = place;
      }
    });
    setMeter();
    renderTray();
    renderFooter();
    saveState();
    updateMore();
    markCompatible(dragging || held);
  }

  // ---- Showing a step
  // The meter: on a player step, what this player has taken and the force total against the limit (two figures, set apart); with one player, one figure.
  // The BV bar under a force total: how much of the scenario's BV limit the force takes. With several players, others is what the other players have taken,
  // drawn dimmer before this player's share; over the limit the bar is full and red.
  // The meter and the review are drawn afresh on every change, and a new element has nothing to animate from: so each bar (by key) starts at the widths it was
  // last drawn with and moves to its new ones a frame later, which the stylesheet's transition animates.
  var barWidths = {};
  function bvBar(key, total, others) {
    var over = total > limit;
    var bar = el('span', 'bv-bar' + (over ? ' over' : ''));
    bar.setAttribute('role', 'meter');
    bar.setAttribute('aria-label', 'Force BV against the limit');
    bar.setAttribute('aria-valuemin', '0');
    bar.setAttribute('aria-valuemax', String(limit));
    bar.setAttribute('aria-valuenow', String(total));
    var pct = function (n) { return Math.max(0, Math.min(100, (n / limit) * 100)) + '%'; };
    var to = over ? ['0%', '100%'] : [pct(others > 0 ? others : 0), pct(total - (others > 0 ? others : 0))];
    var from = barWidths[key] || to;
    barWidths[key] = to;
    var o = el('span', 'bv-bar-others'), mine = el('span', 'bv-bar-fill');
    o.style.width = from[0];
    mine.style.width = from[1];
    bar.appendChild(o);
    bar.appendChild(mine);
    if (from[0] !== to[0] || from[1] !== to[1]) {
      requestAnimationFrame(function () {
        void bar.offsetWidth; // the starting widths are laid out first, so the change is a transition
        o.style.width = to[0];
        mine.style.width = to[1];
      });
    }
    return bar;
  }

  // A meter line whose words never move: parts are strings and figures ({ n, bv }), and each figure sits in a slot as wide as its widest value (a BV at
  // 99,999, a count at 99: no mission goes past five figures), its digits right-aligned and tabular. A figure counts from the value it last showed (by key and
  // place) to its new one, as the bar moves; with reduced motion it just changes.
  var shownNums = {};
  var calm = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  function figures(key, parts) {
    var line = el('span', 'bv-line');
    parts.forEach(function (p, i) {
      if (typeof p === 'string') { line.appendChild(document.createTextNode(p)); return; }
      var value = el('span', null);
      if (p.free) { // a figure the line may grow and shrink around: no slot, it still counts
        line.appendChild(value);
      } else {
        var slot = el('span', 'bv-fig');
        slot.dataset.widest = p.bv ? '99,999' : '99'; // drawn by the stylesheet, invisibly, to give the slot its width
        slot.appendChild(value);
        line.appendChild(slot);
      }
      countTo(value, key + '#' + i, p.n);
    });
    return line;
  }
  function countTo(node, id, to) {
    var from = id in shownNums ? shownNums[id] : to;
    node.textContent = fmt(from);
    shownNums[id] = from;
    if (from === to || calm) { node.textContent = fmt(to); shownNums[id] = to; return; }
    var start = null, ms = 300;
    function frame(t) {
      if (start === null) start = t;
      var k = Math.min(1, (t - start) / ms);
      var v = Math.round(from + (to - from) * (1 - Math.pow(1 - k, 3))); // eases out, like the bar
      if (!node.isConnected) return; // redrawn since: the new figure counts on from what this one showed
      node.textContent = fmt(v);
      shownNums[id] = k < 1 ? v : to;
      if (k < 1) requestAnimationFrame(frame);
    }
    requestAnimationFrame(frame);
  }

  // A force total, with its BV bar under it (no bar without a BV limit). Its words don't move (see figures), so the box, and the bar that fills it, keep one
  // width: the bar's scale and edges stay put as mechs are taken. key names the total, so the bar and the figures animate from where they were.
  function withBar(key, parts, total, others) {
    var box = el('span', 'bv-total');
    box.appendChild(figures(key, parts));
    if (limit > 0) box.appendChild(bvBar(key, total, others));
    return box;
  }

  function setMeter() {
    var total = totalBV();
    // The BV part says "(no limit)" only when nothing else limits the force; a scenario with a unit limit counts mechs against it instead.
    if (aces) limit = sortieLimit();
    var limitText = (limit ? ' / ' + fmt(limit) : '') + ' ' + POINTS + (limit || unitLimit ? '' : aces ? ' (enter the sortie\u2019s PV)' : ' (no limit)');
    // A count of mechs: against the unit limit when there is one (always "mechs" then, so the words keep their length).
    var mechs = function (n) { return unitLimit ? [{ n: n }, ' / ' + unitLimit + ' ' + UNIT[1]] : [{ n: n }, ' selected']; };
    meter.textContent = '';
    if (playerCount > 1) {
      // This player's share: its figures count like the total's, but in no slots (it has no bar to keep still, so it may change length).
      meter.appendChild(figures('player', [{ n: countOf(ps()), free: true }, ' selected · ', { n: bvOf(ps()), bv: true, free: true }, ' ' + POINTS]));
      meter.appendChild(withBar('meter', ['Force total: '].concat(unitLimit ? mechs(totalCount()).concat([' · ']) : [], [{ n: total, bv: true }, limitText]), total, total - bvOf(ps())));
    } else {
      meter.appendChild(withBar('meter', mechs(countOf(0)).concat([' · ', { n: total, bv: true }, limitText]), total, 0));
    }
    meter.classList.toggle('over', over());
    // The scenario's own rules, in words, and what is still missing.
    var rules = document.getElementById('deploy-rules');
    var parts = [];
    if (unitLimit) parts.push('Take up to ' + unitLimit + ' mechs in all' + (playerCount > 1 ? ', at least one for each player' : ''));
    if (needPilots) parts.push('every mech needs a named pilot');
    if (maxPilots) parts.push('at most ' + maxPilots + ' named pilots');
    // Over the BV limit, the force can still go on to the review, where omnimechs can be reconfigured to bring it under.
    var overText = overBV() ? (aces ? 'The force is over the sortie\u2019s PV limit: take fewer units, or reconfigure OMNI units. Start ' + term + ' waits until it fits.' : 'The force is over the BV limit: take fewer mechs, or reconfigure omnimechs on the review. Start ' + term + ' waits until it fits.') : '';
    // Every later player needs a mech to take (this holds Next back).
    var leaveText = countOf(ps()) > roomFor(ps()) || leavesTooFew(ps()) ? 'Leave a ' + UNIT[0] + ' for each other player.' : '';
    rules.hidden = !parts.length && !overText && !leaveText;
    rules.textContent = '';
    var lines = [];
    if (parts.length) {
      var text = parts.join(', ') + '.';
      if (anyUnmanned()) text += ' Assign a named pilot to each mech you take.';
      lines.push(text.charAt(0).toUpperCase() + text.slice(1));
    }
    if (leaveText) lines.push(leaveText);
    if (overText) lines.push(overText);
    rules.textContent = lines.join(' ');
  }

  var showPlayers = Dom.players(playersPick, minPlayers, maxPlayers, function (n) {
    if (n === playerCount) return;
    playerCount = n;
    plans.length = Math.min(plans.length, n); // players who are no longer playing give their choices back
    touched = true;
    held = '';
    render();
  });
  function renderPlayers() {
    playersBox.hidden = aces || !(step === 0 && !finished && minPlayers < maxPlayers); // an Aces sortie asks on its own first page
    showPlayers(playerCount);
    renderSortie();
  }
  // The Aces sortie's fields (#deploy-sortie), on the first page: its number and name, and the PV the book lists, with the limit it makes.
  var sortieBox = document.getElementById('deploy-sortie');
  var sortieBuilt = false;
  function renderSortie() {
    if (!sortieBox) return;
    sortieBox.hidden = !(aces && step === 0 && !finished);
    if (sortieBox.hidden || sortieBuilt) { if (sortieBuilt) showSortieLimit(); return; }
    sortieBuilt = true;
    function field(id, label, type, key, attrs) {
      var l = el('label', 'deploy-sortie-field');
      l.setAttribute('for', id);
      l.appendChild(el('span', null, label));
      var i = document.createElement('input');
      i.type = type; i.id = id; i.autocomplete = 'off'; i.value = sortie[key];
      if (sortieFixed && key !== 'recon') i.disabled = true; // the book's sortie: shown, not to be changed (what was spent on reconnaissance is the players')
      Object.keys(attrs).forEach(function (k) { i.setAttribute(k, attrs[k]); });
      i.addEventListener('input', function () { sortie[key] = i.value; touched = true; error.textContent = ''; setMeter(); showSortieLimit(); renderFooter(); saveState(); });
      l.appendChild(i);
      sortieBox.appendChild(l);
      return i;
    }
    // The page is laid out like a wizard's: the players first (the picker from the head, moved into the page), the sortie's name on its own line, its number
    // and the book's PV side by side, and what the force may field.
    var who = el('div', 'deploy-sortie-row deploy-sortie-players');
    who.appendChild(el('span', 'deploy-sortie-label', 'Players'));
    who.appendChild(playersPick);
    sortieBox.appendChild(who);
    sortieBox.appendChild(el('p', 'muted deploy-sortie-intro', 'How many of you are playing, and which sortie of the campaign book. Each player then takes their units and pilots from the force.'));
    field('deploy-sortie-name', 'Sortie name', 'text', 'name', { maxlength: '60', placeholder: 'e.g. Tunnel Raid' }).parentNode.classList.add('wide');
    // The books number their sorties with two digits (01, 02...): a number box (its arrows step it), shown padded after each change (leaving it, or a step).
    var numberBox = field('deploy-sortie-number', 'Sortie number', 'number', 'number', { min: '0', max: '999', step: '1', placeholder: 'e.g. 04' });
    Dom.capDigits(numberBox, 3);
    numberBox.addEventListener('change', function () {
      var n = parseInt(numberBox.value, 10);
      n = isNaN(n) ? -1 : Math.max(0, Math.min(999, n));
      numberBox.value = n < 0 ? '' : n < 10 ? '0' + n : String(n);
      sortie.number = numberBox.value;
      saveState();
    });
    field('deploy-sortie-pv', 'Force PV', 'number', 'bookPV', { min: '1', max: '9999', placeholder: 'e.g. 300' });
    sortieBox.appendChild(el('div', 'sortie-calc deploy-sortie-limit', ''));
    // What the players spent on Reconnaissance before the sortie (Sortie Setup step 3): the Sortie Log's Reconnaissance line when it is completed. A book
    // sortie with options lists them to tick (a count for one taken several times), priced by the book.
    if (reconOptions) renderRecon();
    else field('deploy-sortie-recon', 'Reconnaissance SP', 'number', 'recon', { min: '0', step: '1', placeholder: '0' }).parentNode.classList.add('wide');
    showSortieLimit();
  }
  function renderRecon() {
    var box = el('div', 'deploy-sortie-row wide deploy-recon');
    box.appendChild(el('span', 'deploy-sortie-label', 'Reconnaissance'));
    if (reconOne) box.appendChild(el('p', 'muted', 'The book has you take exactly one of these.'));
    if (!reconOptions.length) box.appendChild(el('p', 'muted', 'None of this sortie\u2019s options is open to your force.'));
    var total = el('p', 'deploy-recon-total', '');
    var boxes = {};
    // An option that adds to another (19's two more cards) waits for it, and goes when it does.
    function follow() {
      reconOptions.forEach(function (o) {
        if (o.after === undefined || !boxes[o.i]) return;
        var open = reconPicks[o.after] > 0;
        if (!open) { reconPicks[o.i] = 0; boxes[o.i].checked = false; }
        boxes[o.i].disabled = !open;
      });
    }
    function showTotal() { total.textContent = 'Reconnaissance: ' + fmt(reconTotal()) + ' SP'; }
    reconOptions.forEach(function (o) {
      var row = el('label', 'outcome-field check themed-check deploy-recon-option');
      var input = document.createElement('input');
      if (o.max > 1) {
        input.type = 'number'; input.min = '0'; input.max = String(o.max); input.step = '1'; input.className = 'deploy-recon-count';
        input.value = String(reconPicks[o.i] || 0);
        input.addEventListener('input', function () {
          var n = parseInt(input.value, 10);
          reconPicks[o.i] = isNaN(n) ? 0 : Math.max(0, Math.min(o.max, n));
          showTotal(); saveState();
        });
      } else if (reconOne) {
        input.type = 'radio'; input.name = 'deploy-recon-one'; input.className = 'themed-box';
        input.checked = !!reconPicks[o.i];
        input.addEventListener('change', function () {
          if (!input.checked) return;
          reconPicks = {}; reconPicks[o.i] = 1;
          showTotal(); saveState(); error.textContent = ''; renderFooter();
        });
      } else {
        input.type = 'checkbox'; input.className = 'themed-box';
        input.checked = !!reconPicks[o.i];
        input.addEventListener('change', function () { reconPicks[o.i] = input.checked ? 1 : 0; follow(); showTotal(); saveState(); });
        boxes[o.i] = input;
      }
      row.appendChild(input);
      row.appendChild(el('span', null, o.label + (o.read ? ' (read ' + o.read + ')' : '')));
      row.appendChild(el('b', 'deploy-recon-cost', o.cost ? fmt(o.cost) + ' SP' + (o.max > 1 ? ' each, up to ' + o.max : '') : 'Free'));
      box.appendChild(row);
    });
    box.appendChild(total);
    follow();
    showTotal();
    sortieBox.appendChild(box);
  }
  function showSortieLimit() {
    var note = sortieBox && sortieBox.querySelector('.deploy-sortie-limit');
    if (!note) return;
    // As a calculation strip: [Force PV 300] × [Veteran 90%] = [You may field 270 PV], the result lit like a chosen button.
    note.textContent = '';
    var book = parseInt(sortie.bookPV, 10);
    function term(label, value, cls) {
      var t = el('span', 'sortie-calc-term' + (cls ? ' ' + cls : ''));
      t.appendChild(el('span', 'sortie-calc-label', label));
      t.appendChild(el('span', 'sortie-calc-value', value));
      return t;
    }
    note.appendChild(term('Force PV', book > 0 ? fmt(book) + ' PV' : '\u2014'));
    note.appendChild(el('span', 'sortie-calc-op', '\u00d7'));
    note.appendChild(term(dialog.dataset.pvLevel || 'Player Force', pvPercent + '%'));
    note.appendChild(el('span', 'sortie-calc-op', '='));
    note.appendChild(term('You may field', book > 0 ? fmt(sortieLimit()) + ' PV' : '\u2014', 'result'));
  }

  // A pilot in a review row: the same compact card as a filled slot, not draggable.
  function staticPilot(name) {
    var box = el('div', 'deploy-slot static');
    var p = pilotNamed(name);
    if (!p) { box.appendChild(el('span', 'deploy-slot-empty', 'No named pilot')); return box; }
    box.classList.add('filled');
    box.appendChild(pilotTop(p, p.rank || 'Pilot'));
    box.appendChild(statStrip(p));
    if (typeof PilotCard !== 'undefined') PilotCard.attach(box, p);
    return box;
  }

  // The unit rows of the review and the Operation view scroll in an area of their own, under what stays in place above them (the totals, the link, how the
  // battle stands): the shared scroll cue (dom.js: edge shadows and "▾ N more" unit rows, as the Deploy list and Purchase New Units have), kept up to date
  // as its rows change and their icons load. Appended to parent; returns the area to put the rows in.
  function scrollArea(parent) {
    var area = el('div', 'deploy-scroll');
    var cue = Dom.scrollCue(area, '.deploy-unit');
    cue.wrap.classList.add('review-cue');
    parent.appendChild(cue.wrap);
    parent.appendChild(cue.more);
    var queued = false;
    function later() { if (queued) return; queued = true; requestAnimationFrame(function () { queued = false; cue.update(); }); }
    new MutationObserver(later).observe(area, { childList: true, subtree: true });
    area.addEventListener('load', later, true);
    later();
    return area;
  }

  // A random OpFor's crews are lowered by the players' handicap (Hot Spots p. 35), worked out by the server from the pilots fielded: the review shows the OpFor as
  // it will be fought, when anything changes. The server answers {} for everything else.
  var previewToken = 0;
  function loadOpForPreview() {
    if (aces) return;
    var token = ++previewToken;
    fetch('/api/battle/opfor', { method: 'POST', headers: { 'Content-Type': 'application/x-www-form-urlencoded' }, body: planBody(), credentials: 'same-origin' })
      .then(function (res) { return res.ok ? res.json() : {}; }, function () { return {}; })
      .then(function (d) {
        if (token !== previewToken || !isReview() || !d || !d.units || !d.units.length || typeof ForceList === 'undefined') return;
        var old = review.querySelector('.deploy-opfor');
        if (old) old.remove();
        var sec = el('section', 'deploy-review-player deploy-opfor');
        var h = el('h3', null, 'OpFor');
        h.appendChild(el('span', null, 'your pilots\u2019 handicap ' + d.handicap + ' lowers its crews\u2019 skills'));
        sec.appendChild(h);
        sec.appendChild(ForceList.build(d.units));
        var area = review.querySelector('.deploy-scroll') || review;
        area.appendChild(sec);
      });
  }

  // The plan as the form Start battle posts (and the review's OpFor preview).
  function planBody() {
    var body = query + '&players=' + playerCount;
    for (var i = 0; i < playerCount; i++) {
      var pre = '&p' + (i + 1) + '_';
      units.forEach(function (u) {
        if (!plan(i).selected[u.id]) return;
        body += pre + 'units=' + encodeURIComponent(u.id);
      });
      units.forEach(function (u) {
        if (!plan(i).selected[u.id]) return;
        var want = plan(i).crew[u.id] || '', was = original[u.id] || '';
        if (want || want !== was) body += pre + 'assign_unit=' + encodeURIComponent(u.id) + pre + 'assign_pilot=' + encodeURIComponent(want);
        if (variants[u.id]) body += '&variant_unit=' + encodeURIComponent(u.id) + '&variant_to=' + encodeURIComponent(variants[u.id]);
      });
    }
    var cmd = effectiveCommander();
    if (cmd) body += '&commander=' + encodeURIComponent(cmd);
    if (aces) body += '&sortie_number=' + encodeURIComponent(sortie.number) + '&sortie_name=' + encodeURIComponent(sortie.name) + '&book_pv=' + encodeURIComponent(sortie.bookPV) + '&recon=' + encodeURIComponent(sortie.recon || '0');
    if (aces && reconOptions) (reconOptions).forEach(function (o) { if (reconPicks[o.i] > 0) body += '&recon_pick=' + encodeURIComponent(o.i + ':' + reconPicks[o.i]); });
    return body;
  }

  // The plan as the review and the result show it. data = [{ player, units: [{ id, ... }], crew: { unitId: pilot name }, bv, hasAccount }].
  function renderSummary(data, notes) {
    review.textContent = '';
    notes.forEach(function (n) { review.appendChild(n); });
    reviewTotals(data);
    var area = scrollArea(review);
    data.forEach(function (pl) {
      var sec = el('section', 'deploy-review-player');
      var h = el('h3', null, playerCount > 1 ? 'Player ' + pl.player : 'Your force');
      h.appendChild(el('span', null, pl.units.length + ' ' + units_(pl.units.length) + ' · ' + fmt(pl.bv) + ' ' + POINTS));
      sec.appendChild(h);
      var ul = el('ul', 'deploy-review-list');
      pl.units.forEach(function (pu) {
        var base = unitById(pu.id), u = effective(base);
        var li = el('li', 'deploy-unit review' + (pilots.length ? ' has-slot' : ''));
        var view = viewOf(labelled(u) || { name: pu.name, model: pu.model, bv: pu.bv, icon: '', role: '', tons: 0 });
        if (base && configurable(base)) view.actions = [reconfigureAction(base)];
        li.appendChild(infoRow(view, u));
        if (pilots.length) li.appendChild(staticPilot(pl.crew[pu.id] || ''));
        ul.appendChild(li);
      });
      sec.appendChild(ul);
      area.appendChild(sec);
    });
  }

  // The review's totals, at its top so what holds Start battle back is in sight: the force against the limits (red when over), and the drop cost (reconfiguring the hangar's omnimechs, paid by Start battle).
  function reviewTotals(data) {
    var tot = 0;
    data.forEach(function (pl) { tot += pl.bv; });
    var count = 0;
    data.forEach(function (pl) { count += pl.units.length; });
    var total = el('p', 'deploy-review-total' + ((limit > 0 && tot > limit) || (unitLimit > 0 && count > unitLimit) ? ' over' : ''));
    total.appendChild(withBar('review', ['Force total: '].concat(unitLimit ? [{ n: count }, ' / ' + unitLimit + ' ' + UNIT[1] + ' · '] : [], [{ n: tot, bv: true }, (limit ? ' / ' + fmt(limit) : '') + ' ' + POINTS]), tot, 0));
    review.appendChild(total);
    // The drop cost: what reconfiguring the hangar's omnimechs costs, paid by Start battle.
    var cost = dropCost();
    if (cost > 0) {
      var line = Dom.costLine(cost, warchest);
      var drop = el('p', 'deploy-review-total deploy-drop-cost' + (line.short ? ' over' : ''));
      drop.appendChild(el('span', null, (aces ? 'Reconfiguration: ' : 'Drop cost: ') + line.text));
      review.appendChild(drop);
    }
  }

  // An omnimech's Reconfigure button, on the mech steps and the review: the shared Reconfigure dialog, which here only proposes the variant (Start battle pays
  // for it). A hangar's mech has to be fully repaired and rearmed, as on the Manage page; what the other proposals already cost is set aside from the warchest.
  // On a mech step, choosing a variant for a mech not taken yet takes it, so the button is offered where its tickbox is.
  function reconfigureState(u) {
    if (paidSwaps && !aces && !u.sellFull) return { disabled: true, title: 'An omnimech has to be fully repaired and rearmed before it can be reconfigured.' };
    if (isPlayerStep() && !cur().selected[u.id] && (u.destroyed || u.unknown || countOf(ps()) >= roomFor(ps()))) return { disabled: true, title: 'This ' + UNIT[0] + ' can\u2019t be taken.' };
    if (aces) return { disabled: false, title: 'Choose another configuration for this sortie, paid when it launches' };
    return { disabled: false, title: 'Choose another variant for this mission' + (paidSwaps ? ', paid when the battle starts' : '') };
  }
  function reconfigureAction(u) {
    var state = reconfigureState(u);
    return {
      label: variants[u.id] ? 'Reconfigured' : 'Reconfigure',
      disabled: state.disabled,
      title: state.title,
      onClick: function () {
        if (typeof SwapDialog === 'undefined') return;
        var o = {
          title: 'Reconfigure ' + u.name,
          value: variants[u.id] || '',
          apply: 'Choose',
          submit: function (opt) {
            if (opt && isPlayerStep() && !cur().selected[u.id]) cur().selected[u.id] = true; // a variant chosen for a mech takes it
            if (opt) variants[u.id] = opt.unit; else delete variants[u.id];
            touched = true;
            error.textContent = '';
            render();
            return Promise.resolve();
          }
        };
        if (paidSwaps) {
          o.availability = dialog.dataset.swapAvailability || '';
          if (aces) o.breakdown = SwapDialog.acesBreakdown(u);
          o.price = function (opt) { return opt.cost + ' SP'; };
          o.cost = function (opt) { return opt.cost; };
          o.warchest = warchest - (dropCost() - swapCost(u));
        } else {
          o.onlyAvailable = true;
          o.current = 'standard';
          o.price = function () { return 'Free'; };
        }
        SwapDialog.open(u, o);
      }
    };
  }

  // The Commander step: one button per deployed named pilot, which is their pilot card itself with a strip joined underneath naming their mech (and player); a
  // click makes that pilot the commander, and the whole button is highlighted.
  function renderCommander() {
    review.textContent = '';
    review.appendChild(el('p', 'muted deploy-commander-intro', 'Choose the named pilot who commands the force' + (aces ? ' on this sortie' : '') + '. Their ' + UNIT[0] + ' is marked as the commander on the record sheet in MekBay.'));
    var ul = el('ul', 'commander-picks');
    var chosen = effectiveCommander();
    deployedPilots().forEach(function (d) {
      var li = el('li');
      var b = el('button', 'commander-pick' + (same(d.name, chosen) ? ' selected' : ''));
      b.type = 'button';
      b.setAttribute('aria-pressed', same(d.name, chosen) ? 'true' : 'false');
      var p = pilotNamed(d.name);
      var card = el('span', 'commander-pilot');
      card.appendChild(pilotTop(p, p.rank || 'Pilot'));
      card.appendChild(statStrip(p));
      b.appendChild(card);
      var mech = el('span', 'commander-mech');
      mech.appendChild(el('span', 'commander-mech-name', [d.unit.name, d.unit.model].filter(Boolean).join(' ')));
      if (playerCount > 1) mech.appendChild(el('span', 'commander-mech-player', 'Player ' + d.player));
      b.appendChild(mech);
      if (typeof PilotCard !== 'undefined') PilotCard.attach(b, p);
      b.addEventListener('click', function () { commander = d.name; error.textContent = ''; render(); });
      li.appendChild(b);
      ul.appendChild(li);
    });
    review.appendChild(ul);
  }

  function planFromState() {
    var out = [];
    for (var i = 0; i < playerCount; i++) {
      var us = units.filter(function (u) { return plan(i).selected[u.id]; });
      out.push({ player: i + 1, units: us.map(function (u) { var e = effective(u); return { id: u.id, name: e.name, model: e.model, bv: pts(e) }; }), crew: plan(i).crew, bv: bvOf(i) });
    }
    return out;
  }

  // Puts text on the clipboard, falling back to selecting it for Ctrl+C where the clipboard is not available.
  function copyLink(text, button, urlEl) {
    // The icon button says what happened in its label (and its icon: a check once copied), and goes back to Copy the link after a moment.
    function show(label, icon, cls) {
      button.innerHTML = icon; // constants, never data
      button.title = label; button.setAttribute('aria-label', label);
      button.classList.toggle(cls || 'copied', true);
      setTimeout(function () {
        button.innerHTML = COPY_ICON; button.title = 'Copy the link'; button.setAttribute('aria-label', 'Copy the link');
        button.classList.remove('copied', 'copy-failed');
      }, 1600);
    }
    function done() { show('Copied', COPIED_ICON); }
    function select() {
      var range = document.createRange();
      range.selectNodeContents(urlEl);
      var sel = window.getSelection();
      sel.removeAllRanges();
      sel.addRange(range);
      var ok = false;
      try { ok = document.execCommand('copy'); } catch (e) { ok = false; }
      if (ok) done(); else show('Press Ctrl+C to copy the selected link', COPY_ICON, 'copy-failed');
    }
    if (navigator.clipboard && navigator.clipboard.writeText) navigator.clipboard.writeText(text).then(done, select);
    else select();
  }

  // The QR code of a link as an SVG: dark modules on a white square with the four-module quiet zone scanners need, whatever the page's theme. Only numbers go
  // into the markup.
  function qrSvg(text) {
    var qr = qrcode(0, 'M'); // the smallest version that fits, with the medium error correction
    qr.addData(text);
    qr.make();
    var n = qr.getModuleCount(), border = 4, size = n + border * 2, d = '';
    for (var r = 0; r < n; r++) {
      for (var c = 0; c < n; c++) if (qr.isDark(r, c)) d += 'M' + (c + border) + ',' + (r + border) + 'h1v1h-1z';
    }
    return '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ' + size + ' ' + size + '" shape-rendering="crispEdges" role="img" aria-label="QR code of the table link">' +
      '<rect width="' + size + '" height="' + size + '" fill="#fff"/><path d="' + d + '" fill="#000"/></svg>';
  }

  // The QR code in a dialog of its own, on top of this one, for a phone to scan. It closes with its button, with Escape, or by a click outside the code.
  var qrDialog = null;
  function showQr(url) {
    if (typeof qrcode === 'undefined') { error.textContent = 'The QR code could not be made: its script did not load.'; return; }
    if (!qrDialog) {
      qrDialog = el('dialog', 'qr-dialog');
      qrDialog.setAttribute('aria-labelledby', 'qr-title');
      var inner = el('div', 'qr-inner');
      var h = el('h2', null, 'Scan to open');
      h.id = 'qr-title';
      h.tabIndex = -1;
      h.autofocus = true; // the dialog opens on its title, not its first button
      inner.appendChild(h);
      inner.appendChild(el('div', 'qr-box'));
      var actions = el('div', 'form-actions');
      var close = el('button', null, 'Close');
      close.type = 'button';
      close.addEventListener('click', function () { qrDialog.close(); });
      actions.appendChild(close);
      inner.appendChild(actions);
      qrDialog.appendChild(inner);
      qrDialog.addEventListener('click', function (e) { if (e.target === qrDialog) qrDialog.close(); }); // the backdrop
      document.body.appendChild(qrDialog);
    }
    qrDialog.querySelector('.qr-box').innerHTML = qrSvg(url);
    qrDialog.showModal();
  }

  // The link the whole table opens. It opens in a new tab, and its text can be selected for copying (the anchor is not draggable, so a drag selects the
  // text instead of carrying the link away, and a click that leaves text selected does not open it).
  function linkPanel(url) {
    var box = el('div', 'battle-links');
    var ul = el('ul', 'battle-link-list');
    var li = el('li', 'battle-link');
    var a = el('a', 'battle-link-url', url);
    if (/^https?:\/\//.test(url)) a.href = url;
    a.target = '_blank';
    a.rel = 'noopener noreferrer';
    a.draggable = false;
    a.addEventListener('click', function (e) {
      var sel = window.getSelection();
      if (sel && !sel.isCollapsed && sel.toString().length > 0 && a.contains(sel.anchorNode)) e.preventDefault();
    });
    li.appendChild(a);
    var q = el('button', 'op-icon op-qr');
    q.type = 'button';
    q.title = 'Show a QR code';
    q.setAttribute('aria-label', 'Show a QR code');
    q.innerHTML = QR_ICON;
    q.addEventListener('click', function () { showQr(url); });
    li.appendChild(q);
    var b = el('button', 'op-icon battle-copy');
    b.type = 'button';
    b.title = 'Copy the link';
    b.setAttribute('aria-label', 'Copy the link');
    b.innerHTML = COPY_ICON;
    b.addEventListener('click', function () { copyLink(url, b, a); });
    li.appendChild(b);
    ul.appendChild(li);
    box.appendChild(ul);
    box.appendChild(el('p', 'muted battle-links-note', (aces ? 'Everyone at the table opens MekBay from this one link. It shows every player\u2019s force (the opposing force is played from the Aces cards),' : 'Everyone at the table opens MekBay from this one link. It shows every player\u2019s force against the OpFor,') + ' and each of you can edit any of them; a change made on one device appears on the others as it is saved. Anyone with the link can edit everything in it, so send it only to your table. It stays valid for two weeks and is extended whenever it is used.'));
    return box;
  }

  // The warning for units deleted from the battle in MekBay.
  // An Aces sortie reads a removal as a Unit Destroyed or Crew Killed critical hit (MekBay tells the players to remove the card for those): the crew dies too.
  function missingText(names) {
    if (aces) return 'Removed from the battle in MekBay: ' + names.join(', ') + '. Each is destroyed; completing the sortie asks why. Units added in MekBay are ignored.';
    return 'Removed from the battle in MekBay: ' + names.join(', ') + '. ' + (names.length === 1 ? 'It counts' : 'They count') + ' as destroyed when the ' + term +
      ' is completed. Units added in MekBay are ignored.';
  }

  // The critical hits reported from MekBay's dialog, each with a button to withdraw one reported by mistake.
  var statusNote = ''; // a note from a withdrawal, shown once the status it refreshes is in
  function critList(crits) {
    var wrap = el('div', 'op-crits');
    wrap.appendChild(el('h3', 'alloc-head', 'Reported from MekBay'));
    var ul = el('ul', 'op-crit-list');
    crits.forEach(function (c) {
      var li = el('li', 'op-crit');
      li.appendChild(el('span', 'op-crit-what', c.label + ': ' + c.name));
      var x = el('button', 'op-icon op-crit-withdraw', '\u00d7');
      x.type = 'button';
      x.title = 'Withdraw this critical hit';
      x.setAttribute('aria-label', 'Withdraw the ' + c.label + ' of ' + c.name);
      x.addEventListener('click', function () {
        x.disabled = true;
        var body = new URLSearchParams({ force: dialog.dataset.force, unit: c.unit, kind: c.kind });
        fetch('/api/aces/sortie/crit/withdraw', { method: 'POST', credentials: 'same-origin', body: body }).then(function (res) {
          if (!res.ok) return res.text().then(function (t) { throw new Error(t.trim() || 'Could not withdraw it.'); });
          if (res.status !== 200) { refreshStatus(); return; }
          return res.text().then(function (t) { statusNote = t.trim(); refreshStatus(); }); // withdrawn, but the unit couldn't be put back in MekBay
        }).catch(function (err) { x.disabled = false; error.textContent = err.message; });
      });
      li.appendChild(x);
      ul.appendChild(li);
    });
    wrap.appendChild(ul);
    return wrap;
  }

  // The Operation in progress view: the link, and how the battle stands, with each mech's live condition as MekBay has it (armor and structure lost, critical hits,
  // ammunition used), refreshed every few seconds and on demand.
  function renderOperation() {
    if (typeof MechRow.hideTip === 'function') MechRow.hideTip(); // the rows are about to be replaced, so a card open on one would point at nothing
    review.textContent = '';
    var box = el('div', 'op-view');
    if (aces && dialog.dataset.sortieTitle) box.appendChild(el('p', 'deploy-step', dialog.dataset.sortieTitle));
    if (statusData && statusData.url) box.appendChild(linkPanel(statusData.url));
    var bar = el('div', 'op-status-bar');
    var stamp = statusBusy ? 'Updating' : statusData && statusData.updatedAt ? 'Updated ' + new Date(statusData.updatedAt * 1000).toLocaleTimeString() : 'As deployed \u00b7 checking MekBay';
    bar.appendChild(el('span', 'op-updated', stamp));
    var refresh = el('button', 'op-icon op-refresh' + (statusBusy ? ' spinning' : ''));
    refresh.type = 'button';
    refresh.title = 'Refresh the status';
    refresh.setAttribute('aria-label', 'Refresh the status');
    refresh.innerHTML = Dom.REFRESH_ICON; // the circle arrow, the same icon as the hangar link check
    refresh.disabled = statusBusy;
    refresh.addEventListener('click', function () { refreshStatus(); });
    bar.appendChild(refresh);
    box.appendChild(bar);
    // Until the first read has come back there are no forces to show yet: say so rather than leave the pane bare.
    // The forces as deployed (the baseline the page embeds) paint at once; MekBay's reads are applied over them as they come. With nothing to show yet, say so.
    var forces = (statusData && statusData.forces) || [];
    if (!forces.length) box.appendChild(el('p', 'muted op-reading', 'Reading the battle from MekBay'));
    // Units deleted from the battle in MekBay count as destroyed when it is completed (units added there are ignored): say so before it comes to that.
    var missing = (statusData && statusData.missing) || [];
    if (missing.length) box.appendChild(el('p', 'deploy-note op-missing', missingText(missing)));
    // An Aces sortie: the critical hits MekBay's card records nothing for (Unit Destroyed, Crew Killed or Stunned, an Ammo hit without CASE, a Fuel Hit) are
    // reported from its crit-roll dialog's APPLY (the link's page adds it), listed here, and filled in when the sortie is completed.
    if (aces) {
      box.appendChild(el('p', 'deploy-note', 'When MekBay rolls a critical hit its card can\u2019t record (a \u2019Mech\u2019s Unit Destroyed, a vehicle\u2019s Crew Killed or Crew Stunned, an Ammo hit without CASE, a VTOL\u2019s Fuel Hit), press APPLY in its dialog: it is reported here and filled in when the sortie is completed, and a unit it ends is taken out of its force (withdrawing the report puts it back). A unit removed from its force in MekBay by hand is asked about then.'));
      var crits = (statusData && statusData.crits) || [];
      if (crits.length) box.appendChild(critList(crits));
    }
    review.appendChild(box);
    var area = forces.length ? scrollArea(review) : null;
    forces.forEach(function (f) {
      // The scenario's allies (its automata) are on the players' side but nobody's force: they are labelled as such, and may include vehicles.
      var sec = el('section', 'deploy-review-player op-force' + (f.allies ? ' op-allies' : ''));
      var h = el('h3', null, f.allies ? 'Allies' : (f.name || 'Force'));
      h.appendChild(el('span', null, f.allies ? f.units.length + (f.units.length === 1 ? ' unit' : ' units') : f.units.length + ' ' + units_(f.units.length)));
      sec.appendChild(h);
      var ul = el('ul', 'deploy-review-list');
      f.units.forEach(function (u) {
        // A mech crewed by a named pilot shows them to the right, as the pilot slots do (the card of the pilot, with their levels, on hover); any other crew keeps
        // the plain Gunnery/Piloting chip on the row.
        var named = u.pilot && pilotNamed(u.pilot);
        // An uncrewed (or unnamed) mech is the same height and scale as one with a pilot, with its row spanning the width where the pilot's card would be.
        var li = el('li', 'deploy-unit review has-slot' + (named ? '' : ' wide'));
        li.appendChild(infoRow(named ? viewOf(u) : u, u));
        if (named) {
          var slot = staticPilot(u.pilot);
          // A pilot the record sheet shows dead is stamped K.I.A. over their card, as the Memorial does.
          if (u.pilotDead) { slot.classList.add('kia'); slot.appendChild(el('span', 'kia-stamp', 'K.I.A.')); }
          li.appendChild(slot);
        }
        ul.appendChild(li);
      });
      sec.appendChild(ul);
      area.appendChild(sec);
    });
  }

  function refreshStatus() {
    if (statusBusy || !finished || !statusUrl) return;
    statusBusy = true;
    renderOperation();
    fetch(statusUrl, { credentials: 'same-origin' }).then(function (res) {
      if (res.status === 404) { location.reload(); return null; } // the battle ended elsewhere (completed or aborted)
      if (!res.ok) return res.text().then(function (t) { throw new Error(t.trim() || 'Could not read the battle.'); });
      return res.json();
    }).then(function (data) {
      statusBusy = false;
      if (!data) return;
      statusData = data;
      error.textContent = statusNote;
      statusNote = '';
      if (finished) renderOperation();
    }, function (err) {
      statusBusy = false;
      error.textContent = (err && err.message ? err.message + ' ' : '') + (statusData ? 'Showing the last known status.' : '');
      if (finished) renderOperation();
    });
  }

  function stopPolling() {
    if (statusTimer) clearInterval(statusTimer);
    statusTimer = null;
  }

  function startPolling() {
    stopPolling();
    statusTimer = setInterval(function () { if (!document.hidden && dialog.open) refreshStatus(); }, POLL_MS);
  }

  // Opens the Operation in progress view, for a battle just started or one that was already going.
  function enterOperation(initial) {
    finished = {};
    inProgress = true;
    // The Complete mission dialog was rendered with the page, maybe before this battle existed: tell it there is one now, so it reads who took part and who
    // died from the battle instead of starting everyone as active and alive.
    var outcomeDialog = document.getElementById('outcome-dialog');
    if (outcomeDialog) outcomeDialog.dataset.inBattle = '1';
    if (initial) statusData = { url: initial.url, operation: initial.operation, forces: initial.forces || [], updatedAt: 0 };
    else if (!statusData) statusData = { url: operationUrl, forces: cachedStatus && cachedStatus.forces || [], updatedAt: cachedStatus && cachedStatus.updatedAt || 0 };
    render();
    refreshStatus();
    startPolling();
    if (window.history && history.replaceState && location.hash !== '#operation') history.replaceState(history.state, '', location.pathname + location.search + '#operation');
  }

  function renderFooter() {
    var multi = stepCount() > 1;
    var last = isLast();
    back.hidden = !multi || step === 0 || !!finished;
    next.hidden = last || !!finished;
    go.hidden = !last || !!finished;
    cancel.textContent = finished ? 'Close' : 'Cancel';
    go.textContent = busy ? 'Starting' : 'Start ' + term;
    go.setAttribute('aria-busy', busy ? 'true' : 'false'); // the wait cursor while it starts; a plain disabled Start battle is just not ready
    progress.hidden = !multi || !!finished;
    if (!multi) count.textContent = '';
    if (multi) {
      var total = stepCount();
      bar.style.width = Math.round(((step + 1) / total) * 100) + '%';
      progressTrack.setAttribute('aria-valuemax', total);
      progressTrack.setAttribute('aria-valuenow', step + 1);
      count.textContent = 'Step ' + (step + 1) + ' of ' + total;
    }
    // Over the BV limit the force can still go on (the review can reconfigure omnimechs to fit); only Start battle waits for it, and for the drop cost.
    var ok = !busy && !overUnits();
    var sortieBad = sortieProblem() !== ''; // an Aces sortie needs its name and the book's PV before anything else
    if (!last) next.disabled = sortieBad || (isPlayerStep() ? !ok || countOf(ps()) === 0 || unmanned(ps()) > 0 || countOf(ps()) > roomFor(ps()) || leavesTooFew(ps()) : !ok || (isCommanderStep() && !effectiveCommander()));
    else { var allHave = true; for (var i = 0; i < playerCount; i++) if (countOf(i) === 0) allHave = false; go.disabled = sortieBad || !ok || overBV() || (dropCost() > 0 && dropCost() > warchest) || !allHave || anyUnmanned() || (needCommander() && !effectiveCommander()); }
    if (aces) { var why = sortieProblem(); if (why) next.title = go.title = why; else { next.removeAttribute('title'); go.removeAttribute('title'); } }
  }

  // ---- More mechs past the edge
  // The mech list scrolls without a frame, and macOS hides scrollbars, so it says when there is more to see: an edge with mechs hidden past it shows a soft
  // shadow, as if the list slid under it (the wrapper's shadow-above and shadow-below), and while mechs are hidden below it a "▾ N more" button under it says
  // how many (a mech cut off at the edge counts) and, clicked, scrolls down by most of the list's height. Each goes once the list reaches that end.
  var listWrap = document.getElementById('deploy-list-wrap');
  var moreBtn = document.getElementById('deploy-more');
  function updateMore() {
    var shown = !list.hidden;
    if (listWrap) {
      listWrap.classList.toggle('shadow-below', shown && list.scrollTop + list.clientHeight < list.scrollHeight - 1);
      listWrap.classList.toggle('shadow-above', shown && list.scrollTop > 1);
    }
    if (!moreBtn) return;
    var bottom = list.scrollTop + list.clientHeight;
    var hidden = 0;
    if (shown) for (var i = 0; i < list.children.length; i++) if (list.children[i].offsetTop + list.children[i].offsetHeight > bottom + 1) hidden++;
    moreBtn.hidden = hidden === 0;
    moreBtn.textContent = '\u25BE ' + hidden + ' more';
  }
  if (moreBtn) moreBtn.addEventListener('click', function () { list.scrollBy({ top: list.clientHeight * 0.8, behavior: 'smooth' }); });
  // A pilot dragged over "▾ N more" scrolls the list down while it is held there, so a unit further down can be reached without letting go.
  var dragScroll = 0;
  function stopDragScroll() { if (dragScroll) cancelAnimationFrame(dragScroll); dragScroll = 0; if (moreBtn) moreBtn.classList.remove('over'); }
  function dragScrollStep() {
    list.scrollTop += 9;
    updateMore();
    dragScroll = moreBtn && !moreBtn.hidden ? requestAnimationFrame(dragScrollStep) : 0; // the chevron goes at the bottom, and the scrolling with it
    if (!dragScroll) stopDragScroll();
  }
  if (moreBtn) {
    moreBtn.addEventListener('dragover', function (e) {
      if (!dragging) return;
      e.preventDefault(); // keeps the drag over the chevron alive (nothing is dropped on it)
      e.dataTransfer.dropEffect = 'none';
      moreBtn.classList.add('over');
      if (!dragScroll) dragScroll = requestAnimationFrame(dragScrollStep);
    });
    moreBtn.addEventListener('dragleave', stopDragScroll);
    moreBtn.addEventListener('drop', function (e) { e.preventDefault(); stopDragScroll(); });
  }
  list.addEventListener('scroll', updateMore, { passive: true });
  window.addEventListener('resize', updateMore);

  // ---- The plan in the URL
  // The wizard's plan lives in the page's fragment (#deploy=...), so a reload brings the player back to where they were: the step, the number of players,
  // each player's mechs and pilots, the proposed variants and the commander. A fragment never reaches the server and is replaced, not added to the history.
  // Restoring keeps only what still holds (see restorePlan); a pilot held, an open Reconfigure dialog and the scroll are not kept.
  var restoring = null; // a plan read from the URL, waiting for the hangar to restore it on
  function encodePlan() {
    var p = [];
    for (var i = 0; i < playerCount; i++) {
      var ids = units.filter(function (u) { return plan(i).selected[u.id]; }).map(function (u) { return u.id; });
      var crew = {};
      ids.forEach(function (id) { if (plan(i).crew[id]) crew[id] = plan(i).crew[id]; });
      p.push({ u: ids, c: crew });
    }
    var o = { v: 1, n: playerCount, s: step, p: p, r: variants, k: commander };
    if (aces) o.o = [sortie.number, sortie.name, sortie.bookPV, sortie.recon, reconPicks]; // the Aces sortie's number, name, book PV, reconnaissance SP and options
    var json = JSON.stringify(o);
    return btoa(unescape(encodeURIComponent(json))).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
  }
  function decodePlan(text) {
    try {
      var b64 = text.replace(/-/g, '+').replace(/_/g, '/');
      var d = JSON.parse(decodeURIComponent(escape(atob(b64 + '==='.slice((b64.length + 3) % 4)))));
      return d && d.v === 1 && Array.isArray(d.p) ? d : null;
    } catch (e) {
      return null; // not a plan: the wizard isn't opened from it
    }
  }
  // The URL follows the wizard: the plan while it is open and being planned, nothing once it is closed or the battle has started.
  function saveState() {
    if (restoring || !window.history || !history.replaceState) return;
    var hash = dialog.open && !finished && units.length ? '#deploy=' + encodePlan() : '';
    if (location.hash === hash || (!hash && location.hash.indexOf('#deploy=') !== 0)) return;
    history.replaceState(history.state, '', location.pathname + location.search + hash);
  }
  // Puts a plan from the URL back, keeping only what still holds: the player count within the campaign's range, mechs still in the hangar and not destroyed
  // (each taken once), living named pilots (each in one mech), and the commander; apply then drops variants no longer offered and caps the step.
  function restorePlan(d, present) {
    playerCount = Math.max(minPlayers, Math.min(maxPlayers, parseInt(d.n, 10) || defaultPlayers));
    plans = [];
    var taken = {}, crewed = {};
    for (var i = 0; i < playerCount; i++) {
      var saved = d.p[i] || {};
      (Array.isArray(saved.u) ? saved.u : []).forEach(function (id) {
        if (!present[id] || taken[id]) return;
        taken[id] = true;
        plan(i).selected[id] = true;
        var p = saved.c && pilotNamed(saved.c[id]);
        if (p && !crewed[p.name.toLowerCase()]) { plan(i).crew[id] = p.name; crewed[p.name.toLowerCase()] = true; }
      });
    }
    variants = {};
    if (d.r && typeof d.r === 'object') Object.keys(d.r).forEach(function (id) { if (taken[id] && typeof d.r[id] === 'string') variants[id] = d.r[id]; });
    commander = typeof d.k === 'string' ? d.k : '';
    if (aces && Array.isArray(d.o)) {
      var recon = String(d.o[3] || '').slice(0, 6);
      reconPicks = {};
      if (reconOptions && d.o[4] && typeof d.o[4] === 'object') reconOptions.forEach(function (o) {
        var n = parseInt(d.o[4][o.i], 10);
        if (n > 0) reconPicks[o.i] = Math.min(o.max, n);
      });
      sortie = sortieFixed ? { number: sortie.number, name: sortie.name, bookPV: sortie.bookPV, recon: recon }
        : { number: String(d.o[0] || '').slice(0, 3), name: String(d.o[1] || '').slice(0, 60), bookPV: String(d.o[2] || '').slice(0, 4), recon: recon };
      sortieBuilt = false;
      if (sortieBox) sortieBox.textContent = '';
    }
    step = parseInt(d.s, 10) || 0;
    if (sortieProblem()) step = 0; // an Aces sortie without its fields starts on the page that asks for them
  }

  function render() {
    if (aces) limit = sortieLimit(); // an Aces sortie's limit comes from its first page: every step (the review's force total and bar too) counts against it
    if (typeof MechRow.hideTip === 'function') MechRow.hideTip(); // the pilot elements are about to be replaced, so a card open on one would point at nothing
    dialog.classList.remove('pilot-dragging'); // a drop redraws the card that was dragged, which may then never hear its dragend
    renderPlayers();
    list.textContent = '';
    rows = {};
    document.getElementById('deploy-rules').hidden = true; // the mech steps' notice (setMeter shows it again there)
    review.hidden = true;
    stepTitle.hidden = true;
    opActions.hidden = !finished;
    if (finished) {
      meter.hidden = true;
      list.hidden = true;
      status.hidden = true;
      review.hidden = false;
      title.textContent = Term + ' in progress';
      renderOperation();
      renderTray();
      renderFooter();
      saveState(); // a battle started: the plan leaves the URL
      return;
    }
    meter.hidden = false;
    if (isSortieStep()) {
      // An Aces sortie's first page: the players, the sortie's number and name, and the PV it allows (renderPlayers and renderSortie); its units come next.
      list.hidden = true;
      meter.hidden = true;
      stepTitle.hidden = true;
    } else if (isCommanderStep()) {
      list.hidden = true;
      review.hidden = false;
      stepTitle.hidden = false;
      stepTitle.textContent = 'Choose your commander';
      meter.hidden = true;
      renderCommander();
    } else if (isReview()) {
      list.hidden = true;
      review.hidden = false;
      stepTitle.hidden = false;
      stepTitle.textContent = 'Review your plan';
      meter.hidden = true; // the review ends with the force total
      var cmd = effectiveCommander();
      renderSummary(planFromState(), cmd ? [el('p', 'deploy-commander-note', 'Commander: ' + cmd)] : []);
      loadOpForPreview();
    } else {
      list.hidden = false;
      if (playerCount > 1) {
        stepTitle.hidden = false;
        stepTitle.textContent = '';
        stepTitle.appendChild(document.createTextNode('Player ' + (ps() + 1) + ' of ' + playerCount));
      }
      units.forEach(function (u) { if (!takenElsewhere(u.id)) list.appendChild(row(u)); });
      setMeter();
    }
    renderTray();
    renderFooter();
    saveState();
    updateMore();
    markCompatible(dragging || held);
  }

  // Shows a hangar (cached or live). A choice the player has already made is kept for the units that are still there; before that, the units already in the
  // Deployed group are Player 1's, with the named pilots already in them.
  function apply(data) {
    units = data.units || [];
    if (data.limit) limit = data.limit;
    original = {};
    var seen = {};
    units.forEach(function (u) {
      var p = u.pilot && pilotNamed(u.pilot);
      if (p && !seen[p.name.toLowerCase()]) { original[u.id] = p.name; seen[p.name.toLowerCase()] = true; }
    });
    var present = {};
    units.forEach(function (u) { if (!u.destroyed && !u.unknown) present[u.id] = true; });
    if (restoring) { restorePlan(restoring, present); restoring = null; touched = true; } // a plan from the URL (see saveState): the player's own, kept like one
    if (touched) {
      plans.forEach(function (pl) {
        Object.keys(pl.selected).forEach(function (id) { if (!present[id]) { delete pl.selected[id]; delete pl.crew[id]; } });
        Object.keys(pl.crew).forEach(function (id) { if (!pl.selected[id]) delete pl.crew[id]; });
      });
    } else {
      plans = [];
      units.forEach(function (u) {
        if (!present[u.id] || !u.inDeployed) return;
        plan(0).selected[u.id] = true;
        if (original[u.id]) plan(0).crew[u.id] = original[u.id];
      });
    }
    provided = !!data.provided;
    swaps = !!data.swaps;
    paidSwaps = !!data.paidSwaps;
    warchest = typeof data.warchest === 'number' ? data.warchest : 0;
    // A variant is kept only for a mech still taken that still offers it.
    Object.keys(variants).forEach(function (id) {
      var u = unitById(id), taken = false;
      for (var i = 0; i < plans.length; i++) if (plans[i] && plans[i].selected[id]) taken = true;
      if (!swaps || !u || !taken || !VariantPicker.option(u, variants[id])) delete variants[id];
    });
    step = Math.max(0, Math.min(step, stepCount() - 1)); // a restored step past what the plan now has
    document.getElementById('deploy-provided').hidden = !provided;
    status.hidden = units.length > 0;
    if (!units.length) status.textContent = aces ? 'Your force has no units on its roster. Buy some first.' : 'Your hangar has no mechs in it yet. Purchase some under Manage force first.';
    render();
  }

  // A failed live read keeps a hangar that is already showing, and says so.
  function failed(message) {
    status.hidden = false;
    status.textContent = units.length ? 'Showing your last known hangar. ' + message : message;
    if (units.length) return;
    var retry = el('button', null, 'Try again'); // with nothing on screen it is an error with a retry, as on the campaign and Manage pages
    retry.type = 'button';
    retry.addEventListener('click', load);
    status.appendChild(document.createTextNode(' '));
    status.appendChild(retry);
  }

  function load() {
    error.textContent = '';
    touched = false;
    finished = null;
    stopPolling();
    title.textContent = 'Start ' + term;
    busy = false;
    held = '';
    step = 0;
    playerCount = defaultPlayers;
    plans = [];
    variants = {};
    commander = '';
    barWidths = {}; // a fresh deploy's bars and figures start where they are, not where the last one left them
    shownNums = {};
    if (cachedData && cachedData.units) {
      apply(cachedData); // instant
    } else {
      status.hidden = false;
      status.textContent = aces ? 'Loading your force…' : 'Loading your hangar…';
      units = [];
      original = {};
      render();
    }
    fetch(loadUrl, { credentials: 'same-origin', cache: 'no-store' }).then(function (res) {
      if (!res.ok) return res.text().then(function (t) { failed(t.trim() || 'Could not read your hangar.'); });
      return res.json().then(function (data) {
        cachedData = data; // the next time the popup opens starts from this
        apply(data);
      });
    }, function () { failed('Could not reach the server.'); });
  }

  openBtn.addEventListener('click', function () {
    dialog.showModal();
    if (inProgress) enterOperation(null);
    else load();
  });
  // A battle started from this dialog changes the whole page (View operation, the mission log, no Manage force, the campaign lock), so closing it reloads.
  var startedHere = false;
  dialog.addEventListener('close', function () {
    stopPolling(); restoring = null;
    if (location.hash === '#operation' && window.history && history.replaceState) history.replaceState(history.state, '', location.pathname + location.search);
    saveState();
    if (startedHere) location.reload();
  });
  // A reload (or a bookmark) with the Operation view in the URL (#operation, while it was open) opens it again, while the battle or sortie is still in progress.
  if (location.hash === '#operation') {
    if (inProgress && !openBtn.disabled) openBtn.click();
    else if (window.history && history.replaceState) history.replaceState(history.state, '', location.pathname + location.search);
  }
  // A reload (or a bookmark) with the plan in the URL opens the wizard where the player was. Not over a battle in progress (that opens on its Operation view) or
  // a mission that can't be deployed yet.
  (function () {
    var saved = location.hash.indexOf('#deploy=') === 0 ? decodePlan(location.hash.slice(8)) : null;
    if (!saved || inProgress || openBtn.disabled) { if (location.hash.indexOf('#deploy=') === 0) history.replaceState(history.state, '', location.pathname + location.search); return; }
    restoring = saved;
    dialog.showModal();
    load();
  })();
  // One Escape can be taken for both dialogs when the QR code was opened without a click in between; the one under it stays.
  dialog.addEventListener('cancel', function (e) { if ((qrDialog && qrDialog.open) || (abortDialog && abortDialog.open)) e.preventDefault(); });
  cancel.addEventListener('click', function () { dialog.close(); });
  next.addEventListener('click', function () { if (!next.disabled && step < stepCount() - 1) { step++; held = ''; error.textContent = ''; render(); } });
  back.addEventListener('click', function () { if (step > 0) { step--; held = ''; error.textContent = ''; render(); } });

  // Abort mission: give the battle up after a confirmation. The scenario goes back to not started, with no rewards.
  // The two ways to give a battle up, in a dialog of their own: roll the campaign back to the end of the previous mission, or just close the battle and keep every
  // change made since (repairs, sales, purchases, pilots). Resolves to 'rollback', 'keep' or null (keep playing).
  var abortDialog = null;
  function chooseAbort() {
    return new Promise(function (resolve) {
      if (!abortDialog) {
        abortDialog = el('dialog', 'abort-dialog');
        abortDialog.setAttribute('aria-labelledby', 'abort-title');
        var inner = el('div', 'abort-inner');
        var h = el('h2', null, 'Abort the ' + term + '?');
        h.id = 'abort-title';
        h.tabIndex = -1;
        h.autofocus = true; // the dialog opens on its title: not on Roll back, which Enter would press
        inner.appendChild(h);
        inner.appendChild(el('p', 'muted', 'The ' + term + ' is given up and goes back to not started, with no rewards. Choose what happens to the campaign.'));
        [['rollback', 'Roll back', 'Return the campaign to the end of the previous ' + term + '. Repairs, sales, purchases and SP spent since then are undone.', 'button button-outline danger'],
         ['keep', 'Just close', 'Close the ' + term + ' and clean up its operation in MekBay. Every change since the previous ' + term + ' stays.', 'button button-outline']].forEach(function (o) {
          var row = el('div', 'abort-choice');
          var btn = el('button', o[3], o[1]);
          btn.type = 'button';
          btn.dataset.choice = o[0];
          row.appendChild(btn);
          row.appendChild(el('p', 'muted', o[2]));
          inner.appendChild(row);
        });
        var actions = el('div', 'form-actions');
        var keep = el('button', null, 'Keep playing');
        keep.type = 'button';
        keep.dataset.choice = '';
        actions.appendChild(keep);
        inner.appendChild(actions);
        abortDialog.appendChild(inner);
        document.body.appendChild(abortDialog);
      }
      var picked = null;
      abortDialog.querySelectorAll('button[data-choice]').forEach(function (b) {
        b.onclick = function () { picked = b.dataset.choice || null; abortDialog.close(); };
      });
      abortDialog.onclose = function () { resolve(picked); };
      abortDialog.onclick = function (e) { if (e.target === abortDialog) abortDialog.close(); };
      abortDialog.showModal();
    });
  }

  if (abortOpen) abortOpen.addEventListener('click', function () {
    chooseAbort().then(function (mode) { // the same two ways for a Classic scenario and an Aces sortie
      if (!mode || abortOpen.disabled) return;
      abortOpen.disabled = true; // a rollback can be slow: a second click must not send a second abort
      error.textContent = '';
      fetch(abortUrl, {
        method: 'POST', headers: { 'Content-Type': 'application/x-www-form-urlencoded' }, body: query + '&mode=' + mode, credentials: 'same-origin'
      }).then(function (res) {
        if (res.ok || res.status === 404) { location.reload(); return; }
        abortOpen.disabled = false;
        return res.text().then(function (t) { error.textContent = t.trim() || 'Could not abort the battle.'; });
      }, function () { abortOpen.disabled = false; error.textContent = 'Could not reach the server.'; });
    });
  });

  // Start battle: the whole plan goes to the server, which checks it and then builds the battle in MekBay. Every mech that has a named pilot is sent with them (so skills are current), and any mech that had
  // one and no longer does is sent with an empty pilot.
  go.addEventListener('click', function () {
    if (go.disabled) return;
    busy = true;
    renderFooter();
    error.textContent = '';
    var body = planBody();
    fetch(startUrl, {
      method: 'POST',
      headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
      body: body,
      credentials: 'same-origin'
    }).then(function (res) {
      busy = false;
      if (res.ok) return res.json().then(function (data) { startedHere = true; enterOperation(data); });
      renderFooter();
      return res.text().then(function (t) { error.textContent = t.trim() || 'Could not start the battle.'; });
    }, function () { busy = false; renderFooter(); error.textContent = 'Could not reach the server.'; });
  });
})();
