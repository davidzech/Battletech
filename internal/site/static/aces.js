// BattleTech: Aces force management (internal/site/aces.go): a campaign's page's New force wizard (/aces/<campaign>/), and a force's page (/aces/<campaign>/<force>/), drawn here from the force
// the server embeds as JSON and redrawn from the force every change answers with. Built from the site's shared parts: mech rows (mechrow.js), unit cards
// (unitcard.js), the unit search (unitsearch.js), the Reconfigure dialog (swapdialog.js), the SP allocator (allocator.js), the portrait picker and Confirm.
// Every change is a JSON POST to /api/aces/...; names and user text go in as text, never HTML.
(function () {
  var el = Dom.el, commas = Dom.commas;

  function readJSON(node, key) {
    try { return JSON.parse(node.getAttribute('data-' + key) || 'null'); } catch (e) { return null; }
  }

  // POSTs body as JSON; resolves with the reply's JSON (or null for 204), rejects with the server's message.
  function post(url, body) {
    return fetch(url, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) }).then(function (res) {
      if (res.status === 204) return null;
      if (!res.ok) return res.text().then(function (t) { throw new Error((t || 'Something went wrong.').trim()); });
      return res.json();
    }, function () { throw new Error('Could not reach the server. Check your connection and try again.'); });
  }

  function button(label, cls, onClick) {
    var b = el('button', cls || null, label);
    b.type = 'button';
    if (onClick) b.addEventListener('click', onClick);
    return b;
  }

  function input(type, value, attrs) {
    var i = document.createElement('input');
    i.type = type;
    if (type === 'checkbox') i.className = 'themed-box'; // the site's own checkbox (style.css)
    if (value !== undefined && value !== null) i.value = value;
    Object.keys(attrs || {}).forEach(function (k) { i.setAttribute(k, attrs[k]); });
    return i;
  }

  function select(options, value) {
    var s = document.createElement('select');
    options.forEach(function (o) {
      var opt = el('option', null, o.label);
      opt.value = o.value;
      if (o.value === value) opt.selected = true;
      s.appendChild(opt);
    });
    return s;
  }

  // A labelled form field: the label's text above the control.
  function field(text, control, note) {
    var l = el('label', 'aces-field');
    l.appendChild(el('span', 'aces-field-label', text));
    l.appendChild(control);
    if (note) l.appendChild(el('span', 'muted aces-field-note', note));
    return l;
  }

  // A sortie number as the books print it: two digits, 01, 02...
  function pad2(n) { n = String(n == null ? '' : n); while (n.length < 2) n = '0' + n; return n; }
  function num(v) { var n = parseInt(v, 10); return isNaN(n) || n < 0 ? 0 : n; }

  function today() {
    var d = new Date();
    var p = function (n) { return (n < 10 ? '0' : '') + n; };
    return d.getFullYear() + '-' + p(d.getMonth() + 1) + '-' + p(d.getDate());
  }

  // A modal dialog in the site's wizard style: a title, a body, an error line and the action buttons. close() removes it.
  function modal(title, cls) {
    var dlg = el('dialog', 'wizard aces-dialog' + (cls ? ' ' + cls : ''));
    var form = el('form');
    form.setAttribute('autocomplete', 'off');
    form.addEventListener('submit', function (e) { e.preventDefault(); });
    var h = el('h2', null, title);
    h.id = 'aces-dlg-' + Math.random().toString(36).slice(2);
    dlg.setAttribute('aria-labelledby', h.id);
    var body = el('div', 'aces-dialog-body');
    var error = el('p', 'form-error');
    error.setAttribute('role', 'alert');
    var actions = el('div', 'form-actions');
    form.appendChild(h);
    form.appendChild(body);
    form.appendChild(error);
    form.appendChild(actions);
    dlg.appendChild(form);
    document.body.appendChild(dlg);
    dlg.addEventListener('close', function () { dlg.remove(); });
    return {
      dlg: dlg, body: body, actions: actions, title: h,
      error: function (msg) { error.textContent = msg || ''; },
      open: function () { dlg.showModal(); },
      close: function () { dlg.close(); }
    };
  }

  // Runs a change: disables the button while it saves, shows the server's message on failure, and hands the reply on.
  function saving(btn, busyLabel, promise, m, done) {
    var label = btn.textContent;
    btn.disabled = true;
    btn.textContent = busyLabel;
    m.error('');
    promise.then(function (reply) {
      btn.disabled = false; btn.textContent = label;
      done(reply);
    }, function (err) {
      btn.disabled = false; btn.textContent = label;
      m.error(err.message);
    });
  }

  var setupNode = document.getElementById('aces-home') || document.getElementById('aces-force');
  if (!setupNode) return;
  var setup = readJSON(setupNode, 'setup') || {};
  var rules = setup.rules || {};

  function campaignOf(id) { return (setup.campaigns || []).filter(function (c) { return c.id === id; })[0]; }
  function difficultyOf(id) { return (setup.difficulties || []).filter(function (d) { return d.id === id; })[0]; }
  function typeName(code) { var t = (setup.types || []).filter(function (x) { return x.code === code; })[0]; return t ? t.name : code; }
  function portraitURL(file) { return '/portraits/' + encodeURIComponent(file); }
  if (typeof AbilityCard !== 'undefined') AbilityCard.setCatalog(setup.abilities || []);
  // The Edge abilities this campaign's pilots may learn (Scouring Sands' box's; Snowblind adds its own): every Aces ability has its card, but a picker offers
  // only these.
  // With a pilot type, only the cards that type may learn (a card's "BM ONLY").
  function pickable(type) {
    var ids = setup.pickable;
    return (setup.abilities || []).filter(function (a) {
      return (!ids || ids.indexOf(a.id) >= 0) && (!type || !a.only || a.only.indexOf(type) >= 0);
    });
  }

  // The Edge ability slots, as the Classic start wizard has them (campaign.js): one combo box per ability the pilot's level pays for, each with the
  // ability's card under it, and an ability chosen in one slot disabled in the others. chosen is the pilot's list, kept n long ('' for a slot not yet
  // chosen; the last slots go first when the level drops); onChange runs after each choice. Draws into box, and does nothing while n is what it last drew.
  // type is the pilot's (BM, CV, BA): the slots offer only the cards it may learn, and a type changed drops a choice it no longer may.
  function abilitySlots(box, n, chosen, intro, onChange, type) {
    if (chosen.length > n) chosen.length = n;
    while (chosen.length < n) chosen.push('');
    var offered = pickable(type);
    chosen.forEach(function (c, i) { if (c && !offered.some(function (a) { return a.id === c; })) chosen[i] = ''; });
    if (box.shownSlots === n + '|' + type) return;
    box.shownSlots = n + '|' + type;
    box.textContent = '';
    if (!n) return;
    box.appendChild(el('h3', 'alloc-head', n === 1 ? 'Choose an Edge ability' : 'Choose ' + n + ' Edge abilities'));
    if (intro) box.appendChild(el('p', 'muted', intro(n)));
    var selects = [];
    function sync() {
      selects.forEach(function (sel, i) {
        [].forEach.call(sel.options, function (o) { o.disabled = o.value !== '' && chosen.some(function (c, j) { return j !== i && c === o.value; }); });
        AbilityCard.fill(sel.parentNode.querySelector('.skill-card'), AbilityCard.byId(sel.value));
      });
    }
    for (var k = 0; k < n; k++) (function (k) {
      var slot = el('div', 'skill-slot');
      var label = el('label', null, 'Edge ability' + (n > 1 ? ' ' + (k + 1) : ''));
      var sel = AbilityCard.select('aces-ability-' + k, offered);
      label.setAttribute('for', sel.id);
      sel.value = chosen[k] || '';
      sel.addEventListener('change', function () { chosen[k] = sel.value; sync(); onChange(); });
      slot.appendChild(label);
      slot.appendChild(sel);
      slot.appendChild(el('div', 'skill-card empty'));
      box.appendChild(slot);
      selects.push(sel);
    })(k);
    sync();
  }
  function openSlots(chosen) { return chosen.filter(function (a) { return !a; }).length; }

  // A unit's row: the shared mech row with PV, its card on hover, and the given actions.
  function unitRow(u, actions) {
    var v = MechRow.withoutPilot(u);
    v.externalUrl = u.mekbayUrl;
    v.actions = actions;
    var row = MechRow.build(v);
    if (u.id) row.dataset.unitId = u.id; // an overview's unit icon links here (manage/#unit-<id>, managefocus.js)
    if (typeof UnitCard !== 'undefined') MechRow.attachCard(row, function () { return UnitCard.forUnit(u); });
    return row;
  }

  // ---------- /aces/: the New force wizard ----------
  // Built like the Classic campaigns' start wizard (campaign.js), on the same dialog (#start-wizard) and parts: a step naming the force, one choosing the
  // campaign and difficulty, one step per starting named pilot (portrait, callsign, type, and the pilot card's three stat boxes), then Build your force with
  // the shared unit search. Next stays disabled, with a hint saying why, until the step is complete; the step count and progress bar run along the bottom.

  function newForceWizard() {
    var wiz = document.getElementById('start-wizard');
    if (!wiz) return;
    var title = document.getElementById('wiz-title'), body = document.getElementById('wiz-body'), error = document.getElementById('wiz-error');
    var hint = document.getElementById('wiz-hint'), back = document.getElementById('wiz-back'), next = document.getElementById('wiz-next');
    var count = document.getElementById('wiz-count'), progress = document.getElementById('wiz-progress'), bar = document.getElementById('wiz-bar');
    var portraits = setup.portraits || [], ladders = setup.ladders || [];
    var campaigns = setup.campaigns || [], difficulties = setup.difficulties || [];
    // Both modifiers start at Standard (the sorties as written), with Rookie above it in the list.
    var start = setup.defaultDifficulty || (difficulties[0] && difficulties[0].id);
    // A campaign's page (/aces/<campaign>/) starts forces of that campaign only: the wizard doesn't ask.
    var fixed = setupNode.dataset.campaign || '';
    // imported: a force played before, from (source) External paper log sheets (its pilots bring any SP, all allocated; any units, any number of them; and
    // its warchest, null until entered: the campaign's starting one if lower or left empty) or Digital, another of the account's forces (from: its ID; its
    // pilots, units and warchest carry over).
    var state = { name: '', campaign: fixed || (campaigns[0] && campaigns[0].id), pvLevel: start, spLevel: start,
      pilotCount: 0, pilots: [], units: [], imported: false, source: 'external', warchest: null, from: '' };
    var importable = readJSON(setupNode, 'imports') || []; // the forces a Digital import can start from (the server's choice: acesImportable)
    function digital() { return state.imported && state.source === 'digital'; }
    var step = 0, busy = false;
    var unitSearch = null, picksBox = null, pickSummary = null;
    var search = { query: '' };   // the unit search's query, kept across its redraws (Back and forward, a reload)
    var restoring = false;        // while the units from the URL are being looked up, the URL is left as it is
    var created = false;          // the force was made and the page is moving on: nothing goes back into the URL

    // How many named pilots the force starts with: the player's pick, within the campaign's range (Scouring Sands: 2 to 6).
    function pilotRange() { var c = campaignOf(state.campaign) || {}; return [c.minPilots || 1, Math.max(c.minPilots || 1, c.maxStartingPilots || 1)]; }
    function pilotCount() { var r = pilotRange(); return Math.min(r[1], Math.max(r[0], state.pilotCount || r[0])); }
    function total() { return digital() ? 2 : 1 + pilotCount() + 1; }
    function budget() { var c = campaignOf(state.campaign); return (c && c.startingPilotSP) || 0; }
    function limit() {
      var c = campaignOf(state.campaign), d = difficultyOf(state.pvLevel);
      return c && d ? Math.round(c.startingPV * d.percent / 100) : 0;
    }
    function minUnits() { var c = campaignOf(state.campaign); return state.imported ? 0 : (c && c.minStartingUnits) || 0; } // an import has any number
    function minWarchest() { var c = campaignOf(state.campaign); return (c && c.startingWarchest) || 0; }
    function warchest() { return state.imported ? Math.max(minWarchest(), state.warchest || 0) : minWarchest() + unspentPV() * rules.spPerPV; } // an import's: never less than a new force's
    function unspentPV() { return Math.max(0, limit() - picksPV()); } // each becomes SP in a new force's warchest (aces.StartingWarchest)
    function overLimit() { return !state.imported && picksPV() > limit(); }
    function picksPV() { return state.units.reduce(function (n, u) { return n + (u.pv || 0); }, 0); }
    function pickCount(id) { return state.units.filter(function (u) { return u.unit === id; }).length; }
    // The campaign's starting pilots, each with a random portrait nobody else has.
    function ensurePilots() {
      state.pilotCount = pilotCount();
      while (state.pilots.length < pilotCount()) {
        var free = portraits.filter(function (q) { return !state.pilots.some(function (o) { return o.portrait === q.file; }); });
        state.pilots.push({ name: '', type: 'BM', portrait: free.length ? free[Math.floor(Math.random() * free.length)].file : '', sp: { skill: 0, edge_tokens: 0, edge_abilities: 0 }, abilities: [] });
      }
      state.pilots.length = pilotCount();
    }

    // The first step: the force's name, its campaign and difficulty, and how many named pilots it starts with.
    function renderForceStep() {
      title.textContent = 'Name your force';
      body.appendChild(el('p', 'muted', 'Every Aces force has its own name: a mercenary company, a Clan Star, a house lance. You can rename it later in its settings.'));
      var label = el('label', null, 'Force name');
      label.setAttribute('for', 'wiz-force');
      var inp = input('text', state.name, { maxlength: '40', spellcheck: 'false' });
      inp.id = 'wiz-force'; inp.className = 'wide';
      inp.setAttribute('data-tab-fill', ''); // Tab in the empty box takes the suggested name (dom.js)
      inp.placeholder = typeof PilotNames !== 'undefined' ? PilotNames.randomForce() : 'Force name';
      inp.addEventListener('input', function () { state.name = inp.value; error.textContent = ''; updateNext(); });
      body.appendChild(label);
      var nameField = Dom.nameField(inp, function () { return PilotNames.randomForce(); });
      body.appendChild(nameField.field);

      var cl = el('label', null, 'Campaign');
      cl.setAttribute('for', 'wiz-campaign');
      var cs = select(campaigns.map(function (c) { return { value: c.id, label: c.name }; }), state.campaign);
      cs.id = 'wiz-campaign';
      // The roster sheet's two difficulty modifiers, chosen apart.
      function levelSelect(id, value) {
        var sel = select(difficulties.map(function (d) { return { value: d.id, label: d.name + ' (' + d.percent + '%)' }; }), value);
        sel.id = id;
        return sel;
      }
      var pl = el('label', null, 'Player Force PV %');
      pl.setAttribute('for', 'wiz-pv-level');
      var ps = levelSelect('wiz-pv-level', state.pvLevel);
      var sl = el('label', null, 'SP Earned %');
      sl.setAttribute('for', 'wiz-sp-level');
      var ss = levelSelect('wiz-sp-level', state.spLevel);
      var mods = el('div', 'aces-mods');
      var pb = el('div'); pb.appendChild(pl); pb.appendChild(ps);
      var sb = el('div'); sb.appendChild(sl); sb.appendChild(ss);
      mods.appendChild(pb); mods.appendChild(sb);
      if (!fixed) { body.appendChild(cl); body.appendChild(cs); }
      body.appendChild(mods);

      var pcl = el('label', null, 'Named pilots');
      body.appendChild(pcl);
      var pick = el('div', 'deploy-players-pick');
      pick.id = 'wiz-pilot-count';
      var showPick;
      function drawPick() {
        var r = pilotRange();
        showPick = Dom.players(pick, r[0], r[1], function (n) { state.pilotCount = n; showPick(n); show(); saveState(); }, ['named pilot', 'named pilots']);
        showPick(pilotCount());
      }
      body.appendChild(pick);
      var note = el('p', 'hc-summary aces-start-summary');
      function show() {
        var c = campaignOf(state.campaign);
        note.textContent = '';
        if (digital()) { // a sentence, not numbers: they come from the force chosen next
          note.appendChild(el('span', 'aces-start-import', 'The imported force\u2019s name, named pilots, units and warchest (at least ' + commas(minWarchest()) + ' SP).'));
          count.textContent = 'Step 1 of ' + total();
          bar.style.width = (1 / total() * 100) + '%';
          progress.setAttribute('aria-valuemax', total());
          return;
        }
        var lines = [state.imported ? ['Any', ' units'] : [limit(), ' PV of units'], [state.imported ? warchest() : minWarchest(), ' SP warchest'], [pilotCount(), pilotCount() === 1 ? ' named pilot' : ' named pilots']];
        lines.forEach(function (x) {
          var sp = el('span');
          sp.appendChild(el('b', null, typeof x[0] === 'number' ? commas(x[0]) : x[0]));
          sp.appendChild(document.createTextNode(x[1]));
          note.appendChild(sp);
        });
        count.textContent = 'Step 1 of ' + total();
        bar.style.width = (1 / total() * 100) + '%';
        progress.setAttribute('aria-valuemax', total());
      }
      cs.addEventListener('change', function () { state.campaign = cs.value; drawPick(); show(); });
      ps.addEventListener('change', function () { state.pvLevel = ps.value; show(); });
      ss.addEventListener('change', function () { state.spLevel = ss.value; show(); });
      // Import an existing force: one played before, from its paper log sheets.
      var imp = el('label', 'outcome-field check themed-check aces-import');
      var impBox = document.createElement('input');
      impBox.type = 'checkbox'; impBox.className = 'themed-box'; impBox.id = 'wiz-import'; impBox.checked = state.imported;
      imp.appendChild(impBox);
      imp.appendChild(el('span', null, 'Import an existing force'));
      body.appendChild(imp);
      // Where it comes from: External (paper log sheets, entered in the next steps) or Digital (another of your forces, chosen on the next page).
      var srcPick = el('div', 'deploy-players-pick aces-import-source');
      srcPick.id = 'wiz-import-source';
      srcPick.setAttribute('role', 'group');
      srcPick.setAttribute('aria-label', 'Import from');
      var srcButtons = [['external', 'External'], ['digital', 'Digital']].map(function (o) {
        var b = el('button', 'deploy-count', o[1]);
        b.type = 'button';
        b.title = o[0] === 'external' ? 'From paper log sheets: enter its pilots, units and warchest' : 'From another of your forces';
        b.addEventListener('click', function () { state.source = o[0]; showImport(); show(); updateNext(); });
        srcPick.appendChild(b);
        return [o[0], b];
      });
      body.appendChild(srcPick);
      var wl = el('label', null, 'Warchest (SP)');
      wl.setAttribute('for', 'wiz-warchest');
      var wi = input('text', state.warchest == null ? '' : String(state.warchest), { inputmode: 'numeric', maxlength: '7' });
      wi.id = 'wiz-warchest';
      var wbox = el('div', 'aces-import-warchest');
      wbox.appendChild(wl); wbox.appendChild(wi);
      body.appendChild(wbox);
      function showImport() {
        srcPick.hidden = !state.imported;
        srcButtons.forEach(function (x) { x[1].setAttribute('aria-pressed', state.source === x[0] ? 'true' : 'false'); });
        wbox.hidden = !state.imported || digital();
        wi.placeholder = String(minWarchest()); // left empty (or lower), the campaign's starting warchest
        pick.hidden = digital(); pcl.hidden = digital(); // a Digital import brings its own pilots
        inp.disabled = nameField.button.disabled = digital(); // and its name
        inp.title = digital() ? 'The imported force keeps its name' : '';
        if (!inp.dataset.suggested) inp.dataset.suggested = inp.placeholder;
        inp.placeholder = digital() ? 'The imported force\u2019s name' : inp.dataset.suggested;
      }
      impBox.addEventListener('change', function () {
        state.imported = impBox.checked;
        // Back to a new force: each pilot keeps no more than the starting SP (their columns filled in order, as the allocator would).
        if (!state.imported) state.pilots.forEach(function (p) {
          var left = budget();
          ladders.forEach(function (l) { p.sp[l.key] = Math.min(p.sp[l.key], left); left -= p.sp[l.key]; });
        });
        showImport(); show(); updateNext();
      });
      wi.addEventListener('input', function () {
        var d = wi.value.replace(/\D/g, '');
        state.warchest = d === '' ? null : parseInt(d, 10);
        showImport(); show(); updateNext();
      });
      wi.addEventListener('change', function () { wi.value = state.warchest == null ? '' : String(state.warchest); });
      showImport();
      body.appendChild(el('p', 'purchase-staged-head', 'You start with'));
      body.appendChild(note);
      drawPick();
      show();
      inp.focus();
    }

    function renderPilot(idx) {
      var p = state.pilots[idx];
      title.textContent = 'Named pilot ' + (idx + 1) + ' of ' + pilotCount();
      body.appendChild(el('p', 'muted', state.imported ?
        'Only named pilots improve their skills, use Edge and earn abilities. Name this pilot, choose their type (they pilot only units of that type, and it never changes), then enter the SP their card holds in each column: all of it allocated.' :
        'Only named pilots improve their skills, use Edge and earn abilities. Name this pilot, choose their type (they pilot only units of that type, and it never changes), then allocate their ' + budget() + ' starting SP across the three columns. Every point has to go somewhere.'));
      var top = el('div', 'pilot-top');
      var idBlock = el('div', 'pilot-id');
      var nameBlock = el('div', 'pilot-name');
      var portraitBtn = el('button', 'portrait-btn');
      portraitBtn.type = 'button';
      portraitBtn.title = 'Choose a portrait';
      portraitBtn.setAttribute('aria-label', 'Choose a portrait');
      var img = document.createElement('img');
      img.alt = ''; img.width = 96; img.height = 96;
      if (p.portrait) img.src = portraitURL(p.portrait);
      portraitBtn.appendChild(img);
      portraitBtn.appendChild(el('span', 'portrait-edit', 'Change'));
      var nameLabel = el('label', null, 'Callsign');
      nameLabel.setAttribute('for', 'wiz-name');
      var nameInput = input('text', p.name, { maxlength: '30', spellcheck: 'false' });
      nameInput.id = 'wiz-name';
      nameInput.setAttribute('data-tab-fill', '');
      nameInput.placeholder = typeof PilotNames !== 'undefined' ? PilotNames.random(PilotNames.groupOf(portraits, p.portrait)) : 'Steve';
      nameInput.addEventListener('input', function () { p.name = nameInput.value; error.textContent = ''; updateNext(); });
      portraitBtn.addEventListener('click', function () {
        PortraitPicker.open({
          portraits: portraits, selected: p.portrait,
          taken: state.pilots.filter(function (o) { return o !== p; }).map(function (o) { return o.portrait; }),
          onPick: function (file) {
            p.portrait = file; img.src = portraitURL(file); saveState();
            if (typeof PilotNames !== 'undefined' && !nameInput.value) nameInput.placeholder = PilotNames.random(PilotNames.groupOf(portraits, file));
          }
        });
      });
      var typeLabel = el('label', null, 'Type');
      typeLabel.setAttribute('for', 'wiz-type');
      var typeSel = select((setup.types || []).map(function (t) { return { value: t.code, label: t.name }; }), p.type);
      typeSel.id = 'wiz-type';
      typeSel.addEventListener('change', function () { p.type = typeSel.value; renderAbilities(); updateNext(); }); // its Edge abilities follow the type
      nameBlock.appendChild(nameLabel);
      nameBlock.appendChild(nameInput);
      nameBlock.appendChild(typeLabel);
      nameBlock.appendChild(typeSel);
      // An imported pilot's record: how many times they were the MVP (their card's count).
      if (state.imported) {
        var mvpLabel = el('label', null, 'MVP count');
        mvpLabel.setAttribute('for', 'wiz-mvps');
        var mvpInput = input('text', p.mvps ? String(p.mvps) : '', { inputmode: 'numeric', maxlength: '3', placeholder: '0' });
        mvpInput.id = 'wiz-mvps';
        mvpInput.addEventListener('input', function () { var d = mvpInput.value.replace(/\D/g, ''); p.mvps = d ? parseInt(d, 10) : 0; saveState(); });
        mvpInput.addEventListener('change', function () { mvpInput.value = p.mvps ? String(p.mvps) : ''; });
        nameBlock.appendChild(mvpLabel);
        nameBlock.appendChild(mvpInput);
      }
      var boxes = el('div', 'stat-boxes');
      var stats = ladders.map(function (l) { var b = SPAllocator.statBox(l); boxes.appendChild(b); return b; });
      idBlock.appendChild(portraitBtn);
      idBlock.appendChild(nameBlock);
      top.appendChild(idBlock);
      top.appendChild(boxes);
      body.appendChild(top);

      // The starting SP, allocated with the shared sliders (allocator.js), every point of it; then the Edge abilities that buys (the campaign's cards
      // that the pilot's type may learn).
      var remaining = el('p', 'alloc-remaining');
      var rows = ladders.map(function (l) {
        return SPAllocator.row(p, l, { ladders: ladders, budget: budget(), free: state.imported, step: 10, refresh: refresh, onEdit: function () { error.textContent = ''; } });
      });
      var abilityBox = el('div', 'wiz-abilities');
      function slots() { var l = ladders.filter(function (x) { return x.key === 'edge_abilities'; })[0]; return l ? SPAllocator.reach(l, p.sp.edge_abilities).level : 0; }
      function renderAbilities() {
        abilitySlots(abilityBox, slots(), p.abilities, function (n) {
          return 'Your Edge abilities level lets this pilot start with ' + (n === 1 ? 'an Edge ability' : n + ' Edge abilities') + '. Lowering the Edge abilities SP above removes the choices that no longer fit.';
        }, function () { error.textContent = ''; updateNext(); }, p.type);
      }
      function refresh() {
        rows.forEach(function (r) { r.show(); });
        ladders.forEach(function (l, i) { stats[i].show(p.sp[l.key]); });
        if (state.imported) {
          remaining.textContent = commas(SPAllocator.spentOf(p, ladders)) + ' SP in all';
          remaining.classList.add('done');
        } else {
          var left = budget() - SPAllocator.spentOf(p, ladders);
          remaining.textContent = left + ' SP left to allocate';
          remaining.classList.toggle('done', left === 0);
        }
        renderAbilities();
        updateNext();
      }
      rows.forEach(function (r) { body.appendChild(r); });
      body.appendChild(remaining);
      body.appendChild(abilityBox);
      refresh();
      nameInput.focus();
    }

    function renderPicks() {
      if (!picksBox) return;
      picksBox.textContent = '';
      pickSummary.textContent = '';
      var units = el('span', state.units.length < minUnits() ? 'bad' : null);
      units.appendChild(el('b', null, String(state.units.length)));
      units.appendChild(document.createTextNode((state.units.length === 1 ? ' unit' : ' units') + (minUnits() ? ' (at least ' + minUnits() + ')' : '')));
      pickSummary.appendChild(units);
      var pv = el('span', overLimit() ? 'bad' : null);
      pv.appendChild(el('b', null, commas(picksPV())));
      pv.appendChild(document.createTextNode(state.imported ? ' PV' : ' of ' + commas(limit()) + ' PV'));
      pickSummary.appendChild(pv);
      if (!state.imported) {
        var chest = el('span');
        chest.appendChild(el('b', null, commas(warchest())));
        chest.appendChild(document.createTextNode(' SP warchest'));
        pickSummary.appendChild(chest);
      }
      if (!state.units.length) picksBox.appendChild(el('p', 'muted purchase-empty', 'No units yet. Search above and click a unit to add it to your force.'));
      state.units.forEach(function (u, i) {
        var row = MechRow.withoutPilot(u);
        row.picked = true;
        row.actions = [{ icon: '×', label: 'Remove', title: 'Remove from your force', onClick: function () { state.units.splice(i, 1); renderPicks(); unitSearch.repaint(); updateNext(); } }];
        var built = MechRow.build(row);
        if (typeof UnitCard !== 'undefined') MechRow.attachCard(built, function () { return UnitCard.forUnit(u); });
        picksBox.appendChild(built);
      });
    }

    function renderBuild() {
      title.textContent = 'Build your force';
      body.appendChild(el('p', 'muted', (state.imported ? 'Pick the units your force has: ' + (minUnits() ? 'at least ' + minUnits() + ', ' : '') + 'any PV.' : 'Pick the units of your starting force: ' + (minUnits() ? 'at least ' + minUnits() + ' units, ' : '') + 'up to ' + commas(limit()) + ' PV in all at Skill 4. Each PV you leave unspent adds ' + rules.spPerPV + ' SP to your warchest.') + ' Any era: ’Mechs, vehicles (VTOLs too), battle armor, infantry and ProtoMeks. Click a unit to add it, and again to add another of it; right-click it to take one off.'));
      unitSearch = UnitSearch.create({
        ground: true, idPrefix: 'wiz-units', placeholder: 'Search units, e.g. Timber Wolf, Savior, Elemental',
        onChange: function () { search = unitSearch.state(); saveState(); },
        decorate: function (row, u) {
          var n = pickCount(u.unit); if (n) { row.picked = true; row.badge = n === 1 ? 'In force' : n + ' in force'; }
          // Greyed when adding it would take the force over the starting PV (an imported force has no limit).
          if (!state.imported && picksPV() + (u.pv || 0) > limit()) row.tooDear = 'Adding it would take your force to ' + commas(picksPV() + (u.pv || 0)) + ' PV, over the ' + commas(limit()) + ' PV starting limit.';
        },
        onPick: function (u) { state.units.push(u); renderPicks(); unitSearch.repaint(); updateNext(); },
        onUnpick: function (u) {
          for (var i = state.units.length - 1; i >= 0; i--) if (state.units[i].unit === u.unit) { state.units.splice(i, 1); break; }
          renderPicks(); unitSearch.repaint(); updateNext();
        }
      });
      body.appendChild(unitSearch.element);
      if (search.query) unitSearch.set(search.query, false); // the search as it was left (Back and forward, or a reload)
      body.appendChild(el('p', 'purchase-staged-head', 'Your force'));
      pickSummary = el('p', 'hc-summary');
      body.appendChild(pickSummary);
      picksBox = el('div', 'mech-list purchase-staged');
      body.appendChild(picksBox);
      renderPicks();
      unitSearch.focus();
    }

    // A Digital import's second page: the forces it can start from, one to choose (a card each: its name, campaign and numbers).
    function renderSource() {
      title.textContent = 'Import a force';
      var c = campaignOf(state.campaign) || {};
      body.appendChild(el('p', 'muted', state.campaign === 'custom' ?
        'Choose one of your forces: its living named pilots (with all their SP and abilities), the units it still has and its warchest carry over.' :
        'Choose one of your forces from another campaign it has played to the end: its living named pilots (with all their SP and abilities), the units it still has and its warchest carry over.'));
      if (!importable.length) {
        body.appendChild(el('p', 'muted', state.campaign === 'custom' ? 'You have no forces to import yet.' : 'None of your forces can be imported into ' + c.name + ' yet: only one whose campaign is complete, from another campaign.'));
        return;
      }
      var list = el('div', 'aces-import-list');
      list.setAttribute('role', 'radiogroup');
      list.setAttribute('aria-label', 'Force to import');
      importable.forEach(function (f) {
        var b = el('button', 'aces-import-pick' + (state.from === f.id ? ' on' : ''));
        b.type = 'button';
        b.setAttribute('role', 'radio');
        b.setAttribute('aria-checked', state.from === f.id ? 'true' : 'false');
        var who = el('span', 'aces-import-who');
        who.appendChild(el('b', null, f.name));
        who.appendChild(el('span', null, f.campaign));
        b.appendChild(who);
        var stats = el('span', 'aces-card-stats');
        [['Warchest', commas(Math.max(minWarchest(), f.warchest)) + ' SP', 'warchest'], ['Units', String(f.units)], ['Pilots', String(f.pilots)]].forEach(function (x) {
          var st = el('span', 'aces-card-stat' + (x[2] ? ' ' + x[2] : ''));
          st.appendChild(el('span', 'aces-stat-label', x[0]));
          st.appendChild(el('b', null, x[1]));
          stats.appendChild(st);
        });
        b.appendChild(stats);
        b.addEventListener('click', function () { state.from = f.id; render(); });
        list.appendChild(b);
      });
      body.appendChild(list);
    }

    function problemAt(i) {
      if (i === 0) {
        if (!digital() && !state.name.trim()) return 'Name your force.'; // a Digital import keeps its own
        return '';
      }
      if (digital()) return state.from ? '' : 'Choose the force to import.';
      if (i < 1 + pilotCount()) {
        var p = state.pilots[i - 1], name = p.name.trim();
        if (!name) return 'Give your pilot a callsign.';
        var left = budget() - SPAllocator.spentOf(p, ladders);
        if (!state.imported && left !== 0) return 'Allocate all ' + budget() + ' SP before moving on (' + left + ' left).';
        var open = openSlots(p.abilities);
        if (open > 0) return 'Choose ' + (open === 1 ? 'your pilot\u2019s Edge ability' : 'all of your pilot\u2019s Edge abilities') + ' before moving on.';
        if (state.pilots.some(function (o, j) { return j !== i - 1 && o.name.trim().toLowerCase() === name.toLowerCase(); })) return 'Two of your pilots can’t share a callsign.';
        return '';
      }
      if (!state.units.length) return 'Pick the units of your starting force.';
      if (state.units.length < minUnits()) return 'You need at least ' + minUnits() + ' units (you have ' + state.units.length + ').';
      if (overLimit()) return 'Your force totals ' + commas(picksPV()) + ' PV, over the ' + commas(limit()) + ' PV starting limit.';
      return '';
    }

    function updateNext() {
      var missing = problemAt(step);
      next.disabled = busy || missing !== '';
      hint.textContent = busy || (step === total() - 1 && state.units.length) ? '' : missing;
      if (missing) next.title = missing; else next.removeAttribute('title');
      saveState(); // every change to the wizard's state ends here (or in the listeners below), so the URL follows it
    }

    function render() {
      error.textContent = '';
      body.textContent = '';
      ensurePilots();
      if (step === 0) renderForceStep(); else if (digital()) renderSource(); else if (step < 1 + pilotCount()) renderPilot(step - 1); else renderBuild();
      count.textContent = 'Step ' + (step + 1) + ' of ' + total();
      bar.style.width = ((step + 1) / total() * 100) + '%';
      progress.setAttribute('aria-valuemax', total());
      progress.setAttribute('aria-valuenow', step + 1);
      back.hidden = step === 0;
      next.textContent = step === total() - 1 ? 'Create force' : 'Next';
      updateNext();
    }

    function submit() {
      busy = true;
      updateNext();
      post('/api/aces/force', {
        name: state.name, campaign: state.campaign, pvLevel: state.pvLevel, spLevel: state.spLevel,
        pilots: state.pilots.map(function (p) { return { callsign: p.name, type: p.type, portrait: p.portrait, sp: p.sp, abilities: p.abilities.filter(Boolean), mvps: state.imported ? p.mvps || 0 : 0 }; }),
        units: state.units.map(function (u) { return u.unit; }),
        import: state.imported ? state.source : '', warchest: state.imported ? warchest() : 0, from: digital() ? state.from : ''
      }).then(function (reply) { created = true; clearState(); window.location.href = reply.url; }, function (e) { busy = false; updateNext(); error.textContent = e.message; });
    }

    document.getElementById('wiz-form').addEventListener('submit', function (e) {
      e.preventDefault();
      var bad = problemAt(step);
      if (bad) { error.textContent = bad; return; }
      if (step < total() - 1) { step++; render(); } else { submit(); }
    });
    back.addEventListener('click', function () { if (step > 0) { step--; render(); } });
    document.getElementById('wiz-cancel').addEventListener('click', function () { wiz.close(); });
    var open = document.getElementById('aces-new');
    if (open) open.addEventListener('click', function () { step = 0; wiz.showModal(); render(); });
    wiz.addEventListener('close', function () { restoring = false; clearState(); });
    // A pilot's type or a modifier changed (a select fires no updateNext), or anything typed: the URL follows.
    wiz.addEventListener('change', saveState);
    wiz.addEventListener('input', saveState);

    // ---- The wizard in the URL (#new=...), as the Classic start wizard keeps itself (campaign.js): a reload brings the player back to where they were.
    // { v: 1, s: step, f: force name, c: campaign, pv, sp: the two difficulty levels, n: named pilots, p: [{ n: callsign, t: type, i: portrait,
    // a: [SP per ladder, in the ladders' order], e: [Edge abilities] }], u: [[unit ID, how many], ...] (the picks in order, runs counted), q: the search }.
    // The fragment is replaced, not added to the history, and goes when the wizard closes or the force is made.
    function encode(o) { return btoa(unescape(encodeURIComponent(JSON.stringify(o)))).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, ''); }
    function decode(t) {
      try {
        var b = t.replace(/-/g, '+').replace(/_/g, '/');
        var d = JSON.parse(decodeURIComponent(escape(atob(b + '==='.slice((b.length + 3) % 4)))));
        return d && typeof d === 'object' && d.v === 1 ? d : null;
      } catch (e) {
        return null;
      }
    }
    function snapshot() {
      var o = { v: 1, s: step, f: state.name, c: state.campaign, pv: state.pvLevel, sp: state.spLevel, n: pilotCount() };
      if (state.imported) { o.im = state.source === 'digital' ? 'd' : 'e'; if (state.warchest != null) o.w = state.warchest; if (state.from) o.fr = state.from; }
      o.p = state.pilots.map(function (p) {
        return { n: p.name, t: p.type, i: p.portrait, a: ladders.map(function (l) { return p.sp[l.key]; }), e: p.abilities, m: p.mvps || 0 };
      });
      if (state.units.length) {
        o.u = [];
        state.units.forEach(function (u) {
          var last = o.u[o.u.length - 1];
          if (last && last[0] === u.unit) last[1]++; else o.u.push([u.unit, 1]);
        });
      }
      if (search.query) o.q = search.query;
      return o;
    }
    function saveState() {
      if (restoring || created || !wiz.open || !window.history || !history.replaceState) return;
      var hash = FRAGMENT + encode(snapshot());
      if (location.hash !== hash) history.replaceState(history.state, '', location.pathname + location.search + hash);
    }
    function str(v, max) { return typeof v === 'string' ? v.slice(0, max) : ''; }
    function posInt(v) { var n = Number(v); return isFinite(n) && n > 0 ? Math.floor(n) : 0; }
    // Puts the wizard's state from the URL back, keeping only what still holds: a campaign and levels that exist, the pilot count within the campaign's
    // range, callsigns cut to their boxes' lengths, types that exist, portraits that exist and no other pilot has, allocations within the starting SP (each
    // column taken as the allocator would), and Edge abilities that exist, once each, as many as the allocation earns. The step is capped at the first one
    // still missing something, as its Next button would have been.
    function restore(d) {
      state.name = str(d.f, 40);
      if (campaignOf(d.c) && !fixed) state.campaign = d.c;
      if (difficultyOf(d.pv)) state.pvLevel = d.pv;
      if (difficultyOf(d.sp)) state.spLevel = d.sp;
      state.pilotCount = posInt(d.n);
      state.imported = d.im === 'e' || d.im === 'd';
      state.source = d.im === 'd' ? 'digital' : 'external';
      state.from = importable.some(function (f) { return f.id === d.fr; }) ? d.fr : '';
      state.warchest = state.imported && typeof d.w === 'number' && d.w >= 0 ? Math.floor(d.w) : null;
      state.pilots = [];
      var saved = Array.isArray(d.p) ? d.p : [];
      var exists = {}, claimed = {}, types = {}, abilities = {};
      portraits.forEach(function (q) { exists[q.file] = true; });
      (setup.types || []).forEach(function (t) { types[t.code] = true; });
      pickable().forEach(function (a) { abilities[a.id] = true; }); // a restored choice must be one this campaign offers
      for (var i = 0; i < pilotCount(); i++) {
        var sv = saved[i] && typeof saved[i] === 'object' ? saved[i] : {};
        var p = { name: str(sv.n, 30), type: types[sv.t] ? sv.t : 'BM', portrait: '', sp: { skill: 0, edge_tokens: 0, edge_abilities: 0 }, abilities: [], mvps: Math.min(posInt(sv.m), 999) };
        var file = str(sv.i, 200);
        if (exists[file] && !claimed[file]) { p.portrait = file; claimed[file] = true; }
        var a = Array.isArray(sv.a) ? sv.a : [];
        ladders.forEach(function (l, j) {
          var top = l.rows.length ? l.rows[l.rows.length - 1].sp : 0;
          p.sp[l.key] = Math.min(posInt(a[j]), state.imported ? top : budget() - SPAllocator.spentOf(p, ladders)); // imported: up to the ladder's top
        });
        var el2 = ladders.filter(function (x) { return x.key === 'edge_abilities'; })[0];
        var slots = el2 ? SPAllocator.reach(el2, p.sp.edge_abilities).level : 0, seen = {};
        p.abilities = (Array.isArray(sv.e) ? sv.e : []).filter(function (id) {
          if (typeof id !== 'string' || !abilities[id] || seen[id]) return false;
          seen[id] = true;
          return true;
        }).slice(0, slots);
        while (p.abilities.length < slots) p.abilities.push('');
        state.pilots.push(p);
      }
      // A pilot left without a portrait (none saved, or one gone or taken) gets a random one nobody has.
      state.pilots.forEach(function (p) {
        if (p.portrait) return;
        var free = portraits.filter(function (q) { return !claimed[q.file]; });
        if (free.length) { p.portrait = free[Math.floor(Math.random() * free.length)].file; claimed[p.portrait] = true; }
      });
      search = { query: str(d.q, 100) };
      var want = Math.min(parseInt(d.s, 10) || 0, total() - 1);
      step = 0;
      while (step < want && !problemAt(step)) step++;
    }
    // The units from the URL: each ID looked up once (twenty at a time, GET /api/units' limit), then put back in their order with their counts. A unit no
    // longer known (or not one an Aces force can field) is left out.
    var LOOKUP = 20;
    function restoreUnits(runs) {
      var wanted = [], ids = [], seen = {}, n = 0, max = rules.maxUnits || 60;
      (Array.isArray(runs) ? runs : []).forEach(function (r) {
        if (!Array.isArray(r) || typeof r[0] !== 'string' || !r[0] || n >= max) return;
        var c = Math.min(posInt(r[1]) || 1, max - n);
        n += c;
        wanted.push([r[0], c]);
        if (!seen[r[0]]) { seen[r[0]] = true; ids.push(r[0]); }
      });
      if (!ids.length) return Promise.resolve();
      var batches = [];
      for (var i = 0; i < ids.length; i += LOOKUP) batches.push(ids.slice(i, i + LOOKUP));
      return Promise.all(batches.map(function (b) {
        return fetch('/api/units?ground=1&ids=' + encodeURIComponent(b.join(',')), { credentials: 'same-origin' }).then(function (res) { return res.ok ? res.json() : { units: [] }; });
      })).then(function (replies) {
        var known = {};
        replies.forEach(function (data) { (data.units || []).forEach(function (u) { known[u.unit] = u; }); });
        state.units = [];
        wanted.forEach(function (w) { if (known[w[0]]) for (var k = 0; k < w[1]; k++) state.units.push(known[w[0]]); });
      });
    }
    // A reload (or a bookmark) with the wizard in the URL opens it where the player was. A picker open then, and the scroll, are not kept.
    if (location.hash.indexOf(FRAGMENT) === 0) {
      var saved = decode(location.hash.slice(FRAGMENT.length));
      if (!saved || !open) { clearState(); return; }
      restore(saved);
      restoring = true;
      wiz.showModal();
      render();
      var done = function () {
        if (!restoring) return; // closed while the units were looked up
        restoring = false;
        // The units, now known, make the later steps reachable: go on to the step that was saved, as far as nothing is missing.
        var want = Math.min(parseInt(saved.s, 10) || 0, total() - 1);
        if (step < want) { while (step < want && !problemAt(step)) step++; render(); }
        else if (step === total() - 1) { renderPicks(); if (unitSearch) unitSearch.repaint(); }
        updateNext();
      };
      restoreUnits(saved.u).then(done, done);
    }
  }

  // The New force wizard's fragment (#new=...), dropped from the URL when the wizard closes or the force is made.
  var FRAGMENT = '#new=';
  function clearState() {
    if (location.hash.indexOf(FRAGMENT) === 0 && window.history && history.replaceState) history.replaceState(history.state, '', location.pathname + location.search);
  }

  var home = document.getElementById('aces-home');
  if (home) {
    newForceWizard();
    return;
  }

  // ---------- /aces/<campaign>/<force>/: the force page ----------

  var root = document.getElementById('aces-force');
  var force = readJSON(root, 'force');
  if (!force) return;

  function living() { return force.pilots.filter(function (p) { return !p.fallen; }); }
  function pilotByID(id) { return force.pilots.filter(function (p) { return p.id === id; })[0]; }
  function activeUnits() { return force.units.filter(function (u) { return !u.lost; }); }

  function change(url, body) {
    body.force = force.id;
    return post(url, body).then(function (reply) { if (reply) { force = reply; draw(); } return reply; });
  }

  function statLine(label, value) {
    var s = el('div', 'aces-stat');
    s.appendChild(el('span', 'aces-stat-label', label));
    s.appendChild(el('b', 'aces-stat-value', value));
    return s;
  }

  function section(title, id) {
    var s = el('section', 'aces-section');
    if (id) s.id = id;
    s.appendChild(el('h2', 'section-title', title));
    return s;
  }

  // A sortie in progress locks the force (the server refuses every change but a rename until it is completed or aborted): the page shows the banner the
  // template rendered (Classic's battle lock), under the force's head, and its controls are disabled. The banner's View sortie opens the Launch dialog's
  // Operation view, where the sortie is completed or aborted.
  var lockBanner = document.getElementById('battle-lock');
  document.addEventListener('click', function (e) { if (e.target.closest && e.target.closest('[data-open-deploy]')) openSortie(); });
  function lockMessage() { return 'Sortie ' + pad2(force.operation.number) + ': ' + force.operation.name + ' is in progress. Complete or abort it first.'; }

  function draw() {
    if (lockBanner) lockBanner.remove(); // kept aside while the page is redrawn
    root.textContent = '';
    var head = el('div', 'aces-head');
    // The force's name, renamed in place as on the Classic Manage page (overview.js): the pencil turns it into a field with a confirm check embedded in it.
    var h1 = el('h1', 'bt-title force-name');
    var nameText = el('span', 'force-name-value', force.name);
    nameText.id = 'aces-force-name';
    h1.appendChild(nameText);
    var namePencil = el('button', 'force-name-edit');
    namePencil.type = 'button';
    namePencil.id = 'aces-force-rename';
    namePencil.title = 'Rename force';
    namePencil.setAttribute('aria-label', 'Rename force');
    namePencil.innerHTML = PENCIL; // a constant, never data
    h1.appendChild(namePencil);
    inlineRename(h1, nameText, namePencil, force.name, 'Force name', 40, 'name-form force-name-form', function (name) {
      return change('/api/aces/force/settings', { name: name, pvLevel: force.pvLevel.id, spLevel: force.spLevel.id });
    });
    head.appendChild(h1);
    // The campaign and its two modifiers, as a tag and two readouts (the percentage large, its level under it) rather than one dense line.
    var terms = el('div', 'aces-terms');
    var tag = el('span', 'aces-campaign-tag', force.campaign.name);
    if (force.campaign.color) tag.style.setProperty('--tag', force.campaign.color); // the campaign's theme color (aces.Campaign.Color)
    terms.appendChild(tag);
    [['Player Force PV', force.pvLevel], ['SP Earned', force.spLevel]].forEach(function (t) {
      var term = el('span', 'aces-term');
      term.appendChild(el('span', 'aces-term-label', t[0]));
      var val = el('span', 'aces-term-value');
      val.appendChild(el('b', null, t[1].percent + '%'));
      val.appendChild(el('span', 'aces-term-level', t[1].name));
      term.appendChild(val);
      terms.appendChild(term);
    });
    head.appendChild(terms);
    var stats = el('div', 'aces-stats');
    var warchest = statLine('Warchest', commas(force.warchest) + ' SP');
    warchest.id = 'aces-warchest';
    stats.appendChild(warchest);
    var pv = statLine('Total PV', commas(force.totalPV));
    pv.id = 'aces-total-pv';
    stats.appendChild(pv);
    stats.appendChild(statLine('Sorties', String(force.sorties.length)));
    head.appendChild(stats);
    var tools = el('div', 'aces-tools');
    // Launch a sortie: the Deploy wizard (mekbay.js, its Aces mode), opened by the template's hidden button. A force on a coded campaign path launches each
    // sortie from that sortie's page instead.
    // While a sortie is in progress it stays, disabled (the banner's View sortie opens the sortie), as Classic's Deploy force does.
    if (!force.book) {
      var launch = button('Start sortie', 'button', openSortie);
      launch.id = 'aces-launch';
      if (force.operation) { launch.disabled = true; launch.title = lockMessage(); }
      tools.appendChild(launch);
    }
    tools.appendChild(button('Settings', 'button button-outline', settings));
    var historyBtn = button('History', 'button button-outline', function () { openHistory(false); });
    historyBtn.id = 'history-open';
    tools.appendChild(historyBtn);
    head.appendChild(tools);
    root.appendChild(head);

    // The roster.
    var roster = section('Unit roster', 'aces-roster');
    var list = el('div', 'aces-unit-list');
    activeUnits().forEach(function (u) {
      var actions = [];
      if (u.swapOptions && u.swapOptions.length) actions.push({ label: 'Reconfigure', onClick: function () { reconfigure(u); } });
      actions.push({ label: 'Sell', title: 'Sell for ' + commas(u.pv * rules.sellPerPV) + ' SP', onClick: function () { sell(u); } });
      list.appendChild(unitRow(u, actions));
    });
    if (!activeUnits().length) list.appendChild(el('p', 'muted', 'No units. Purchase some.'));
    roster.appendChild(list);
    // Purchase New Units, under the list, as the Classic Manage page has it under the Hangar.
    var buyRow = el('p', 'recruit');
    var buyBtn = button('Purchase New Units', 'button', buyUnits);
    buyBtn.id = 'aces-buy';
    buyRow.appendChild(buyBtn);
    roster.appendChild(buyRow);
    root.appendChild(roster);

    // The named pilots.
    // The named pilots: the Classic Manage page's pilot cards (manage.html), with the Aces card's three columns.
    var pilots = section('Named pilots', 'aces-pilots');
    var plist = el('ul', 'pilot-list');
    living().forEach(function (p) { plist.appendChild(pilotCard(p)); });
    pilots.appendChild(plist);
    var recruitRow = el('p', 'recruit');
    var addBtn = button('Recruit New Pilot', 'button', addPilot);
    addBtn.id = 'aces-add-pilot';
    if (living().length >= (rules.maxPilots || 6)) { addBtn.disabled = true; addBtn.title = 'A force has at most ' + (rules.maxPilots || 6) + ' living named pilots.'; }
    recruitRow.appendChild(addBtn);
    pilots.appendChild(recruitRow);
    pilots.appendChild(el('p', 'muted recruit-note', 'A new or replacement named pilot starts with ' + force.campaign.startingPilotSP + ' SP to allocate, and costs ' + rules.newPilot + ' SP on the sortie log.'));
    root.insertBefore(pilots, roster); // the named pilots come first, above the unit roster

    // The memorial.
    var lostUnits = force.units.filter(function (u) { return u.lost; });
    var fallen = force.pilots.filter(function (p) { return p.fallen; });
    if (lostUnits.length || fallen.length) {
      var mem = section('Memorial', 'aces-memorial');
      mem.appendChild(el('p', 'muted', 'Units lost and named pilots killed in action.'));
      lostUnits.forEach(function (u) {
        mem.appendChild(unitRow(u, [])); // truly destroyed: remembered, not restored
      });
      var flist = el('ul', 'pilot-list memorial');
      fallen.forEach(function (p) { flist.appendChild(pilotCard(p)); });
      mem.appendChild(flist);
      root.appendChild(mem);
    }
    if (lockBanner && force.operation) root.insertBefore(lockBanner, head.nextSibling);
    if (force.operation) {
      root.querySelectorAll('#aces-pilots button, #aces-roster button, #aces-memorial button').forEach(function (b) { b.disabled = true; b.title = lockMessage(); });
    }
  }

  // A pilot card, built as the Classic Manage page's (manage.html): the portrait (Change) over the pilot's type and their MVP count; the callsign (with its
  // pencil), SP earned and unallocated; the stat boxes; the Edge abilities learned (and a button to choose the ones earned); Manage SP and More. A pilot killed
  // in action is the Memorial's card, stamped K.I.A.
  var PENCIL = '<svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 20h9"/><path d="M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4Z"/></svg>';
  function pilotCard(p) {
    var li = el('li', 'pilot' + (p.fallen ? ' kia' : ''));
    li.dataset.pilot = p.id;
    var card = el('div', 'pilot-card aligned');
    var side = el('div', 'pilot-side');
    var face = el(p.fallen ? 'span' : 'button', 'portrait-btn');
    var img = document.createElement('img');
    img.src = p.portraitUrl; img.alt = ''; img.width = 96; img.height = 96;
    face.appendChild(img);
    if (p.fallen) face.appendChild(el('span', 'kia-stamp', 'K.I.A.'));
    else {
      if (p.wounded) Dom.portraitFate(face, 'wounded');
      face.type = 'button';
      face.title = 'Change portrait';
      face.setAttribute('aria-label', 'Change ' + p.name + '’s portrait');
      face.appendChild(el('span', 'portrait-edit', 'Change'));
      face.addEventListener('click', function () {
        var taken = living().filter(function (o) { return o.id !== p.id; }).map(function (o) { return o.portrait; });
        PortraitPicker.open({ portraits: setup.portraits || [], selected: p.portrait, taken: taken, onPick: function (f) { saveCard(p, { portrait: f }).catch(fail); } });
      });
    }
    side.appendChild(face);
    side.appendChild(el('span', 'rank-label', p.typeName));
    card.appendChild(side);

    var main = el('div', 'pilot-main');
    var head = el('div', 'pilot-head');
    var h3 = el('h3');
    h3.appendChild(el('span', 'name-text', p.name));
    if (!p.fallen) {
      var pencil = el('button', 'name-edit');
      pencil.type = 'button';
      pencil.title = 'Edit callsign';
      pencil.setAttribute('aria-label', 'Edit ' + p.name + '’s callsign');
      pencil.innerHTML = PENCIL; // a constant above, never data
      inlineRename(h3, h3.querySelector('.name-text'), pencil, p.name, 'Callsign', 30, 'name-form', function (name) { return saveCard(p, { callsign: name }); });
      h3.appendChild(pencil);
    }
    head.appendChild(h3);
    if (p.fallen) head.appendChild(el('span', 'tag bad', 'Killed in Action'));
    var earned = el('span', 'pilot-stat', 'SP earned ');
    earned.appendChild(el('b', null, commas(p.earned)));
    head.appendChild(earned);
    main.appendChild(head);

    var boxes = el('div', 'stat-boxes');
    p.columns.forEach(function (c) {
      var box = Dom.statBox(c.label);
      box.show(c.level, c.hasNext ? { level: c.nextLvl, text: c.sp + '/' + c.nextAt + ' SP', percent: c.percent } : null, c.percent);
      boxes.appendChild(box);
    });
    main.appendChild(boxes);

    // The Edge abilities row is always there (None when there are none), one line high, so every card keeps its layout whether or not it has abilities or
    // one to choose.
    {
      var skills = el('div', 'edge-skills edge-row');
      skills.appendChild(el('span', 'edge-skills-label', 'Abilities'));
      if (!p.learned.length && !(p.pending && !p.fallen)) skills.appendChild(el('span', 'edge-none', 'None'));
      p.learned.forEach(function (a) {
        var chip = el('span', 'skill-chip', a.name);
        chip.tabIndex = 0;
        if (typeof AbilityCard !== 'undefined' && AbilityCard.attach) AbilityCard.attach(chip, a.id);
        skills.appendChild(chip);
      });
      if (p.pending && !p.fallen) {
        var pick = button(p.pending === 1 ? 'Choose one' : 'Choose ' + p.pending, 'button skill-pick', function () { chooseAbilities(p); });
        pick.title = p.pending === 1 ? 'Choose a new Edge ability' : 'Choose ' + p.pending + ' new Edge abilities';
        pick.setAttribute('aria-label', pick.title);
        skills.appendChild(pick);
      }
      main.appendChild(skills);
    }

    if (!p.fallen) {
      var mvp = el('div', 'pilot-mvp pilot-badge');
      mvp.title = 'Sorties ' + p.name + ' was the MVP of';
      mvp.appendChild(el('span', 'pilot-mvp-label', 'MVP'));
      mvp.appendChild(el('span', 'pilot-mvp-value', String(p.mvps)));
      // Under it, whether the pilot is wounded: the rules decide (a wounded pilot sits out sorties), so it is shown, never set here.
      var badges = el('div', 'pilot-badges');
      badges.appendChild(mvp);
      var status = el('div', 'pilot-badge pilot-status' + (p.wounded ? ' wounded' : ''));
      status.title = p.wounded ? p.name + ' is wounded and may not take part in a sortie.' : p.name + ' is healthy.';
      status.appendChild(el('span', 'pilot-mvp-label', 'Status'));
      status.appendChild(el('span', 'pilot-status-value', p.wounded ? 'Wounded' : 'Healthy'));
      badges.appendChild(status);
      main.appendChild(badges);
      var acts = el('div', 'pilot-actions');
      // Unallocated SP shows on the button (Manage SP (150)), not as a line of its own, which pushed the stats down a row.
      var spBtn = button('Manage SP' + (p.unallocated ? ' (' + commas(p.unallocated) + ')' : ''), 'button pilot-sp', function () { manageSP(p); });
      if (p.unallocated) spBtn.title = commas(p.unallocated) + ' SP unallocated';
      acts.appendChild(spBtn);
      var more = el('details', 'more');
      more.appendChild(el('summary', null, 'More'));
      var menu = el('div', 'more-menu');
      // More: the pilot's Service record, and Remove pilot (as Classic's More has Dismiss): the pilot leaves the force for good (fired, not to the
      // Memorial). Wounds are the rules' to give and take (the Status box shows them).
      menu.appendChild(button('Service record', 'more-item pilot-service', function () { more.open = false; serviceRecord(p); }));
      menu.appendChild(button('Remove pilot', 'pilot-dismiss', function () {
        more.open = false;
        Confirm.ask({
          title: 'Remove ' + p.name + '?',
          message: p.name + ' leaves the force for good. They don\u2019t go to the Memorial: their card and all of their SP are deleted, and their slot is freed. This cannot be undone.',
          confirmLabel: 'Remove pilot', danger: true, busyLabel: 'Removing',
          action: function () { return change('/api/aces/pilots/delete', { pilot: p.id }).then(function () { return ''; }, function (e) { return e.message; }); }
        });
      }));
      more.appendChild(menu);
      acts.appendChild(more);
      main.appendChild(acts);
    } // killed in action: the Memorial's card, no actions
    card.appendChild(main);
    li.appendChild(card);
    return li;
  }

  // Saves a pilot card with some of its fields changed (the endpoint takes the whole card).
  function saveCard(p, o) {
    var body = { pilot: p.id, callsign: p.name, portrait: p.portrait, total: p.earned, sp: p.sp, mvps: p.mvps, sorties: p.sorties, wounded: p.wounded, fallen: p.fallen,
      abilities: p.learned.map(function (a) { return a.id; }) };
    Object.keys(o).forEach(function (k) { body[k] = o[k]; });
    return change('/api/aces/pilots/save', body);
  }

  // A name renamed in place, as everywhere on the site (pilots.js, overview.js): the pencil hides the name and shows a field with a confirm check embedded in
  // it. The check or Enter saves (save(name) returns a promise; the force redraws on success, which closes the field), Escape cancels.
  var CHECK = '<svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M20 6 9 17l-5-5"/></svg>';
  function inlineRename(box, text, pencil, current, label, max, cls, save) {
    var form = null;
    function close() { if (!form) return; form.remove(); form = null; text.hidden = false; pencil.hidden = false; }
    pencil.addEventListener('click', function () {
      if (form) return;
      form = el('form', cls);
      var inp = document.createElement('input');
      inp.type = 'text'; inp.maxLength = max; inp.autocomplete = 'off'; inp.spellcheck = false; inp.value = current;
      inp.setAttribute('aria-label', label);
      var ok = el('button', 'name-ok');
      ok.type = 'submit'; ok.title = 'Save the name'; ok.setAttribute('aria-label', 'Save the name');
      ok.innerHTML = CHECK; // a constant above, never data
      form.appendChild(inp);
      form.appendChild(ok);
      form.addEventListener('submit', function (e) {
        e.preventDefault();
        var name = inp.value.trim().replace(/\s+/g, ' ');
        if (!name || name === current) { close(); return; }
        ok.disabled = true;
        save(name).catch(function (err) { ok.disabled = false; fail(err); });
      });
      inp.addEventListener('keydown', function (e) { if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); close(); } });
      text.hidden = true; pencil.hidden = true;
      box.appendChild(form);
      inp.focus(); inp.select();
    });
  }

  // Manage SP: the Classic dialog (pilots.js): the unallocated SP spent over the columns with the shared sliders, each column starting from what it holds.
  function manageSP(p) {
    var m = modal('Manage SP: ' + p.name, 'aces-manage-sp');
    var ladders = setup.ladders || [];
    var add = { sp: { skill: 0, edge_tokens: 0, edge_abilities: 0 } };
    var budget = p.unallocated;
    var boxes = el('div', 'stat-boxes');
    var stats = ladders.map(function (l) { var b = SPAllocator.statBox(l); boxes.appendChild(b); return b; });
    m.body.appendChild(boxes);
    var left = el('p', 'alloc-remaining');
    var rows = ladders.map(function (l) { return SPAllocator.row(add, l, { ladders: ladders, budget: budget, step: 10, base: p.sp, refresh: refresh }); });
    rows.forEach(function (r) { m.body.appendChild(r); });
    m.body.appendChild(left);
    if (!budget) m.body.appendChild(el('p', 'muted', p.name + ' has no SP to allocate. SP comes from sorties.'));
    var save = button('Allocate', 'button');
    function refresh() {
      rows.forEach(function (r) { r.show(); });
      ladders.forEach(function (l, i) { stats[i].show(p.sp[l.key] + add.sp[l.key]); });
      var spent = SPAllocator.spentOf(add, ladders);
      left.textContent = (budget - spent) + ' of ' + budget + ' SP left to allocate';
      save.disabled = spent === 0;
    }
    m.actions.appendChild(save);
    m.actions.appendChild(button('Cancel', null, function () { m.close(); }));
    save.addEventListener('click', function () {
      var sp = {};
      ladders.forEach(function (l) { sp[l.key] = p.sp[l.key] + add.sp[l.key]; });
      saving(save, 'Saving', saveCard(p, { sp: sp }), m, function () { m.close(); });
    });
    refresh();
    m.open();
  }

  // A named pilot's service record (the back of the box's Named Pilot card): the sorties logged since they joined, newest first, each with whether they
  // took part or sat out, the SP they earned, MVP and what befell them; then their sorties in earlier forces (a digital import carries them, each marked with
  // its campaign and force); with their totals, and for a pilot imported from paper log sheets the sorties from before the log.
  function serviceRecord(p) {
    var m = modal(p.name + '\u2019s service record', 'aces-service');
    var lines = (force.service && force.service[p.id]) || [];
    var played = lines.filter(function (l) { return l.played; }).length;
    var earned = lines.reduce(function (t, l) { return t + l.sp; }, 0);
    var facts = el('dl', 'aces-sortie-stats aces-service-facts');
    [['Sorties', String(p.sorties || 0)], ['MVP', String(p.mvps || 0)], ['SP earned', commas(earned) + ' SP']].forEach(function (f) {
      var d = el('div');
      d.appendChild(el('dt', null, f[0]));
      d.appendChild(el('dd', null, f[1]));
      facts.appendChild(d);
    });
    m.body.appendChild(facts);
    if ((p.sorties || 0) > played) {
      var before = p.sorties - played;
      m.body.appendChild(el('p', 'muted', before + (before === 1 ? ' sortie' : ' sorties') + ' from before this force\u2019s log (an imported pilot\u2019s record): not listed.'));
    }
    if (!lines.length) m.body.appendChild(el('p', 'muted', 'No sorties logged yet.'));
    var list = el('ul', 'aces-service-list');
    lines.forEach(function (l) {
      var li = el('li', 'aces-service-line' + (l.played ? '' : ' sat-out'));
      var head = el('div', 'aces-service-head');
      head.appendChild(el('b', null, l.label));
      if (l.playedOn) head.appendChild(el('span', 'muted', l.playedOn));
      li.appendChild(head);
      if (l.campaign) li.appendChild(el('span', 'aces-service-from', l.campaign)); // a sortie in an earlier force (a digital import's)
      var tags = el('div', 'aces-service-tags');
      tags.appendChild(el('span', 'branch-tag ' + (l.played ? 'unlocked' : 'always'), l.played ? 'Took part' : 'Sat out'));
      if (!l.win) tags.appendChild(el('span', 'branch-tag locked', 'Failed'));
      if (l.mvp) tags.appendChild(el('span', 'branch-tag unlocked', 'MVP'));
      if (l.killed) tags.appendChild(el('span', 'branch-tag locked', 'Killed in action'));
      else if (l.wounded) tags.appendChild(el('span', 'branch-tag locked', 'Wounded'));
      tags.appendChild(el('b', 'aces-service-sp', (l.sp ? '+' + commas(l.sp) : '0') + ' SP'));
      li.appendChild(tags);
      list.appendChild(li);
    });
    m.body.appendChild(list);
    m.actions.appendChild(button('Close', null, function () { m.close(); }));
    m.open();
  }

  // The Edge abilities a pilot has earned and not chosen: the Classic picker's combo boxes, one per ability owed.
  function chooseAbilities(p) {
    var m = modal('Choose Edge abilities');
    var chosen = [];
    var box = el('div', 'wiz-abilities');
    abilitySlots(box, p.pending, chosen, null, function () { save.disabled = openSlots(chosen) > 0; m.error(''); }, p.type);
    m.body.appendChild(el('p', 'muted', p.name + '’s Edge abilities level has earned ' + (p.pending === 1 ? 'a new Edge ability' : p.pending + ' new Edge abilities') + '.'));
    m.body.appendChild(box);
    var save = button('Learn', 'button');
    save.disabled = true;
    m.actions.appendChild(save);
    m.actions.appendChild(button('Cancel', null, function () { m.close(); }));
    save.addEventListener('click', function () {
      var all = p.learned.map(function (a) { return a.id; }).concat(chosen.filter(Boolean));
      saving(save, 'Saving', saveCard(p, { abilities: all }), m, function () { m.close(); });
    });
    m.open();
  }

  function openSortie() { var b = document.getElementById('deploy-open'); if (b) b.click(); }

  function fail(e) { Confirm.ask({ title: 'Not changed', message: e.message, confirmLabel: 'OK', cancelLabel: 'Close' }); }

  // Sell: one confirmation, as on the Classic Manage page. A unit sells for half its purchase price, its PV × 20 SP, whatever its condition (the server
  // works the price out again).
  function sell(u) {
    var name = (u.name + ' ' + (u.model || '')).trim();
    var value = u.pv * rules.sellPerPV;
    Confirm.ask({
      title: 'Sell ' + u.name + '?',
      message: name + ' leaves your force for good.',
      items: [
        { label: 'Purchase price', value: commas(u.pv) + ' PV \u00d7 ' + rules.spPerPV + ' \u00b7 ' + commas(u.pv * rules.spPerPV) + ' SP' },
        { label: 'Half its purchase price', value: '50% \u00b7 ' + commas(value) + ' SP' },
        { label: 'Sells for', value: commas(value) + ' SP' }
      ],
      detail: 'Warchest ' + commas(force.warchest) + ' \u2192 ' + commas(force.warchest + value) + ' SP.',
      confirmLabel: 'Sell for ' + commas(value) + ' SP', danger: true, busyLabel: 'Selling',
      action: function () { return change('/api/aces/units/sell', { unit: u.id }).then(function () { return ''; }, function (e) { return e.message; }); }
    });
  }

  function reconfigure(u) {
    SwapDialog.open(u, {
      availability: '',
      price: function (o) { return commas(o.cost) + ' SP'; },
      cost: function (o) { return o.cost; },
      breakdown: SwapDialog.acesBreakdown(u),
      warchest: force.warchest,
      submit: function (o) {
        if (!o) return Promise.resolve();
        return change('/api/aces/units/reconfigure', { unit: u.id, to: o.unit }).then(function () {}, function (e) { throw e.message; });
      }
    });
  }

  // Purchase New Units: the Classic Manage page's dialog (purchase.js, manage.html), laid out the same: the warchest in its head, the shared unit search, Your
  // cart below with its remove buttons, the total cost (red when the warchest can't cover it) and Buy for N SP. Aces often wants several of a unit, so a result
  // clicked again adds another (its badge counts them), and right-click takes one off.
  function buyUnits() {
    var dlg = el('dialog', 'wizard purchase aces-purchase');
    dlg.setAttribute('aria-labelledby', 'aces-purchase-title');
    var form = el('form');
    form.setAttribute('autocomplete', 'off');
    var head = el('div', 'purchase-head');
    var h = el('h2', null, 'Purchase new units');
    h.id = 'aces-purchase-title';
    head.appendChild(h);
    head.appendChild(el('span', 'purchase-warchest', 'Warchest: ' + commas(force.warchest) + ' SP'));
    form.appendChild(head);
    form.appendChild(el('p', 'muted', 'Search the unit list and click a unit to add it to your cart, again to add another, and right-click it to take one off. Each costs its PV \u00d7 ' + rules.spPerPV + ' SP, paid from the warchest, and joins your roster.'));
    var cart = [];
    function countOf(id) { return cart.filter(function (u) { return u.unit === id; }).length; }
    // A force that buys only from its book's purchase list (Force settings) searches that list, shown whole to begin with.
    if (force.bookList) form.appendChild(el('p', 'deploy-note aces-book-list-note', 'This force buys only from the ' + force.campaign.name + ' purchase list (Force settings).'));
    var search = UnitSearch.create({
      ground: true, book: force.bookList ? force.book : '', idPrefix: 'aces-buy',
      placeholder: force.bookList ? 'Search the purchase list' : 'Search units, e.g. Timber Wolf, Savior, Elemental',
      decorate: function (row, u) { var n = countOf(u.unit); if (n) { row.picked = true; row.badge = n === 1 ? 'In cart' : n + ' in cart'; } },
      onPick: function (u) { if (cart.length >= (rules.maxUnits || 60)) return; cart.push(u); draw(); },
      onUnpick: function (u) { for (var i = cart.length - 1; i >= 0; i--) if (cart[i].unit === u.unit) { cart.splice(i, 1); break; } draw(); }
    });
    form.appendChild(search.element);
    var cartHead = el('p', 'purchase-staged-head', 'Your cart');
    form.appendChild(cartHead);
    var list = el('div', 'mech-list purchase-staged');
    form.appendChild(list);
    var cost = el('p', 'repair-cost');
    form.appendChild(cost);
    var err = el('p', 'form-error');
    err.setAttribute('role', 'alert');
    form.appendChild(err);
    var actions = el('div', 'form-actions');
    var buy = el('button', 'button', 'Buy');
    buy.type = 'submit';
    buy.id = 'aces-buy-confirm';
    var cancel = button('Cancel', null, function () { dlg.close(); });
    actions.appendChild(buy);
    actions.appendChild(cancel);
    form.appendChild(actions);
    dlg.appendChild(form);
    document.body.appendChild(dlg);
    dlg.addEventListener('close', function () { dlg.remove(); });

    function total() { return cart.reduce(function (n, u) { return n + u.pv * rules.spPerPV; }, 0); }
    function draw() {
      list.textContent = '';
      cartHead.textContent = cart.length ? 'Your cart (' + cart.length + ')' : 'Your cart';
      if (!cart.length) list.appendChild(el('p', 'muted purchase-empty', 'Your cart is empty. Click a unit above to add it.'));
      cart.forEach(function (u, i) {
        var row = MechRow.withoutPilot(u);
        row.picked = true;
        row.actions = [{ icon: '\u00d7', label: 'Remove', title: 'Remove from your cart', onClick: function () { cart.splice(i, 1); draw(); } }];
        var built = MechRow.build(row);
        if (typeof UnitCard !== 'undefined') MechRow.attachCard(built, function () { return UnitCard.forUnit(u); });
        list.appendChild(built);
      });
      var t = total(), short = t > force.warchest;
      cost.textContent = 'Total cost: ' + commas(t) + ' SP';
      cost.classList.toggle('short', short);
      buy.textContent = cart.length ? 'Buy for ' + commas(t) + ' SP' : 'Buy';
      var why = !cart.length ? 'Add at least one unit to your cart.' : short ? 'The warchest cannot cover that.' : '';
      buy.disabled = !!why;
      buy.title = why;
      search.repaint();
    }
    form.addEventListener('submit', function (e) {
      e.preventDefault();
      if (buy.disabled) return;
      var label = buy.textContent;
      buy.disabled = true;
      buy.textContent = 'Buying';
      err.textContent = '';
      change('/api/aces/units/buy', { units: cart.map(function (u) { return u.unit; }) }).then(function () { dlg.close(); }, function (x) {
        buy.disabled = false;
        buy.textContent = label;
        err.textContent = x.message;
      });
    });
    draw();
    dlg.showModal();
    search.focus();
  }

  function settings() {
    var m = modal('Force settings');
    var name = input('text', force.name, { maxlength: '40' });
    var levels = (setup.difficulties || []).map(function (d) { return { value: d.id, label: d.name + ' (' + d.percent + '%)' }; });
    var pvSel = select(levels, force.pvLevel.id), spSel = select(levels, force.spLevel.id);
    if (force.operation) { pvSel.disabled = spSel.disabled = true; pvSel.title = spSel.title = lockMessage(); } // only a rename while a sortie is in progress
    m.body.appendChild(field('Force name', name));
    m.body.appendChild(field('Player Force PV %', pvSel, 'The share of each sortie\u2019s PV limit your force may field.'));
    m.body.appendChild(field('SP Earned %', spSel, 'Applies to the sorties you log from now on.'));
    // The book's purchase list (its Unit Availability table): buying only from it is the players' choice.
    var listBox = null;
    if (force.purchaseList) {
      listBox = input('checkbox', '', { id: 'aces-book-list' });
      listBox.checked = !!force.bookList;
      var lbl = el('label', 'outcome-field check themed-check aces-book-list');
      lbl.appendChild(listBox);
      lbl.appendChild(el('span', null, 'Buy only from the ' + force.campaign.name + ' purchase list'));
      m.body.appendChild(lbl);
      m.body.appendChild(el('p', 'muted', 'The book\u2019s Unit Availability table. Off, the Purchase dialog offers every unit.'));
    }
    var save = button('Save', 'button');
    m.actions.appendChild(save);
    m.actions.appendChild(button('Cancel', null, function () { m.close(); }));
    save.addEventListener('click', function () {
      var body = { name: name.value, pvLevel: pvSel.value, spLevel: spSel.value };
      if (listBox) body.bookList = listBox.checked;
      saving(save, 'Saving', change('/api/aces/force/settings', body), m, function () { m.close(); });
    });
    m.open();
  }

  function addPilot() {
    var m = modal('Recruit a named pilot', 'aces-recruit');
    var taken = living().map(function (p) { return p.portrait; });
    var free = (setup.portraits || []).filter(function (p) { return taken.indexOf(p.file) < 0; });
    var pick = free.length ? free[Math.floor(Math.random() * free.length)] : null;
    var portrait = pick ? pick.file : '';
    var face = document.createElement('img');
    face.alt = ''; face.width = 64; face.height = 64;
    if (portrait) face.src = portraitURL(portrait);
    var faceBtn = button('', 'aces-face-btn', function () {
      PortraitPicker.open({ portraits: setup.portraits || [], selected: portrait, taken: taken, onPick: function (f) { portrait = f; face.src = portraitURL(f); } });
    });
    faceBtn.setAttribute('aria-label', 'Choose a portrait');
    faceBtn.appendChild(face);
    var cs = input('text', '', { maxlength: '30', placeholder: typeof PilotNames !== 'undefined' && pick ? PilotNames.random(pick.group) : 'Callsign' });
    cs.id = 'aces-add-callsign';
    cs.setAttribute('data-tab-fill', '');
    var ty = select((setup.types || []).map(function (t) { return { value: t.code, label: t.name }; }), 'BM');
    // Two pages, as the New force wizard's pilot steps: who they are, then their starting SP, every point allocated (and the Edge abilities that buys),
    // before they are hired.
    var who = el('div', 'aces-recruit-who');
    who.appendChild(faceBtn);
    who.appendChild(field('Callsign', cs));
    who.appendChild(field('Type', ty, 'Set once: a pilot’s type never changes.'));
    ty.addEventListener('change', function () { if (!sp.hidden) refresh(); }); // the Edge abilities offered follow the type
    who.appendChild(el('p', 'muted', 'A new or replacement pilot starts with ' + force.campaign.startingPilotSP + ' SP, all of it allocated, and costs ' + rules.newPilot + ' SP on the next sortie log.'));
    m.body.appendChild(who);

    var ladders = setup.ladders || [];
    var budget = force.campaign.startingPilotSP;
    var np = { sp: { skill: 0, edge_tokens: 0, edge_abilities: 0 }, abilities: [] };
    var sp = el('div', 'aces-recruit-sp');
    sp.hidden = true;
    var boxes = el('div', 'stat-boxes');
    var stats = ladders.map(function (l) { var b = SPAllocator.statBox(l); boxes.appendChild(b); return b; });
    sp.appendChild(boxes);
    var rows = ladders.map(function (l) { return SPAllocator.row(np, l, { ladders: ladders, budget: budget, step: 10, refresh: refresh, onEdit: function () { m.error(''); } }); });
    rows.forEach(function (r) { sp.appendChild(r); });
    var remaining = el('p', 'alloc-remaining');
    sp.appendChild(remaining);
    var abilityBox = el('div', 'wiz-abilities');
    sp.appendChild(abilityBox);
    m.body.appendChild(sp);
    function slots() { var l = ladders.filter(function (x) { return x.key === 'edge_abilities'; })[0]; return l ? SPAllocator.reach(l, np.sp.edge_abilities).level : 0; }
    function left() { return budget - SPAllocator.spentOf(np, ladders); }

    var back = button('Back', null, function () { page(1); });
    var next = button('Next', 'button', function () {
      if (!cs.value.trim()) { m.error('Give the pilot a callsign.'); cs.focus(); return; }
      m.error('');
      page(2);
    });
    var add = button('Recruit pilot', 'button');
    m.actions.appendChild(back);
    m.actions.appendChild(next);
    m.actions.appendChild(add);
    m.actions.appendChild(button('Cancel', null, function () { m.close(); }));
    function refresh() {
      rows.forEach(function (r) { r.show(); });
      ladders.forEach(function (l, i) { stats[i].show(np.sp[l.key]); });
      remaining.textContent = left() + ' SP left to allocate';
      remaining.classList.toggle('done', left() === 0);
      abilitySlots(abilityBox, slots(), np.abilities, function (n) {
        return 'The Edge abilities level lets this pilot start with ' + (n === 1 ? 'an Edge ability' : n + ' Edge abilities') + '.';
      }, function () { m.error(''); refreshAdd(); }, ty.value);
      refreshAdd();
    }
    function refreshAdd() {
      add.disabled = left() !== 0 || openSlots(np.abilities) > 0;
      add.title = left() !== 0 ? 'Allocate all ' + budget + ' SP first.' : openSlots(np.abilities) ? 'Choose the Edge abilities first.' : '';
    }
    function page(n) {
      who.hidden = n !== 1;
      sp.hidden = n !== 2;
      back.hidden = add.hidden = n !== 2;
      next.hidden = n !== 1;
      m.title.textContent = n === 1 ? 'Recruit a named pilot' : 'Allocate ' + (cs.value.trim() || 'their') + '’s starting SP';
      if (n === 1) cs.focus();
    }
    add.addEventListener('click', function () {
      saving(add, 'Recruiting', change('/api/aces/pilots/add', { callsign: cs.value, type: ty.value, portrait: portrait, sp: np.sp, abilities: np.abilities.filter(Boolean) }), m, function () { m.close(); });
    });
    refresh();
    page(1);
    m.open();
    cs.focus();
  }

  // History: the Classic campaign page's History dialog (campaign.html, campaignhistory.js), drawn here from the force's JSON so it is current after every
  // change: every change to the force, newest first, with filter buttons by kind. A line a checkpoint was taken right after (the force's creation, each logged
  // sortie) has Roll back, which after two confirmations puts the force back as it was then (POST /api/aces/rollback). The Danger zone's Rollback opens it
  // showing only those lines, without the filters. No rollback while a sortie is in progress.
  function openHistory(onlyRollbacks) {
    var dlg = el('dialog', 'history');
    dlg.id = 'history-dialog';
    dlg.setAttribute('aria-labelledby', 'history-title');
    var h = el('h2', null, onlyRollbacks ? 'Rollback points' : 'Force history');
    h.id = 'history-title';
    dlg.appendChild(h);
    var entries = [];
    var history = force.history || [];
    if (!history.length) dlg.appendChild(el('p', 'muted', 'Nothing recorded yet. From now on every change to this force is listed here.'));
    var bar = el('div', 'history-filters');
    bar.setAttribute('role', 'group');
    bar.setAttribute('aria-label', 'Show');
    var kind = '';
    function show() {
      entries.forEach(function (li) { li.hidden = onlyRollbacks ? !li.querySelector('.history-rollback') : (kind !== '' && li.dataset.kind !== kind); });
    }
    [{ kind: '', label: 'All' }].concat(force.historyFilters || []).forEach(function (f) {
      var b = el('button', 'history-filter' + (f.kind === '' ? ' selected' : ''), f.label);
      b.type = 'button';
      b.dataset.kind = f.kind;
      b.setAttribute('aria-pressed', f.kind === '' ? 'true' : 'false');
      if (f.disabled) { b.disabled = true; b.title = 'Nothing of this kind yet'; }
      b.addEventListener('click', function () {
        kind = f.kind;
        Array.prototype.forEach.call(bar.children, function (o) { o.classList.toggle('selected', o === b); o.setAttribute('aria-pressed', o === b ? 'true' : 'false'); });
        show();
      });
      bar.appendChild(b);
    });
    if (history.length && !onlyRollbacks) dlg.appendChild(bar);
    var list = el('ol', 'history-list');
    list.id = 'history-list';
    var error = el('p', 'form-error');
    error.id = 'history-error';
    error.setAttribute('role', 'alert');
    history.forEach(function (e) {
      var li = el('li', 'history-entry kind-' + e.kind);
      li.dataset.kind = e.kind;
      li.appendChild(el('span', 'history-when', e.when));
      li.appendChild(el('span', 'history-kind', e.label));
      li.appendChild(el('span', 'history-text', e.text));
      li.appendChild(el('span', 'history-sp' + (e.gain ? ' gain' : e.sp ? ' loss' : ''), e.sp));
      var act = el('span', 'history-action');
      if (e.checkpoint) {
        var rb = button('Roll back', 'button button-outline history-rollback', function () { rollback(e); });
        if (force.operation) { rb.disabled = true; rb.title = 'A sortie is in progress.'; } else rb.title = 'Roll the force back to just after this';
        act.appendChild(rb);
      }
      li.appendChild(act);
      list.appendChild(li);
      entries.push(li);
    });
    if (history.length) { dlg.appendChild(list); dlg.appendChild(error); }
    var actions = el('div', 'form-actions');
    actions.appendChild(button('Close', null, function () { dlg.close(); }));
    dlg.appendChild(actions);
    dlg.addEventListener('click', function (ev) { if (ev.target === dlg) dlg.close(); });
    dlg.addEventListener('close', function () { dlg.remove(); });
    document.body.appendChild(dlg);
    show();
    dlg.showModal();

    function rollback(e) {
      error.textContent = '';
      var message = force.name + ' goes back to just after "' + e.checkpointLabel + '": its pilots, SP, warchest, units and campaign log are put back as they were, and everything after it is forgotten, here in the history too. This cannot be undone.';
      Confirm.ask({ title: 'Roll back the force?', message: message, confirmLabel: 'Roll back', danger: true })
        .then(function (yes) {
          if (!yes) return false;
          return Confirm.ask({
            title: 'Are you sure?', message: 'Everything after "' + e.checkpointLabel + '" will be lost for good.',
            confirmLabel: 'Yes, roll back', busyLabel: 'Rolling back', danger: true,
            action: function () { return change('/api/aces/rollback', { checkpoint: e.checkpoint }).then(function () { return ''; }, function (err) { return err.message; }); }
          });
        })
        .then(function (done) { if (done) dlg.close(); });
    }
  }
  (function () {
    var open = document.getElementById('rollback-open');
    if (open) open.addEventListener('click', function () { openHistory(true); });
  })();

  // The Danger zone's Pilot SP: a named pilot's SP set by hand (Classic Advanced Management's total SP override, for Aces), to fix a mismatch with the paper
  // log: SP earned, each column's SP, MVPs and sorties, saved as the whole card (POST /api/aces/pilots/save, logged as a correction). Edge abilities the
  // new Edge abilities column no longer pays for are dropped, the last learned first. Not while a sortie is in progress.
  function openPilotSP() {
    var m = modal('Pilot SP', 'aces-pilot-sp');
    var ladders = setup.ladders || [];
    if (!force.pilots.length) {
      m.body.appendChild(el('p', 'muted', 'This force has no named pilots.'));
      m.actions.appendChild(button('Close', null, function () { m.close(); }));
      m.open();
      return;
    }
    var who = select(force.pilots.map(function (p) { return { value: p.id, label: p.name + (p.fallen ? ' (killed in action)' : '') }; }), force.pilots[0].id);
    who.id = 'pilot-sp-pilot';
    m.body.appendChild(field('Pilot', who));
    function number(id) {
      var i = document.createElement('input');
      i.type = 'number'; i.min = '0'; i.step = '1'; i.id = id; i.inputMode = 'numeric';
      i.addEventListener('input', refresh);
      return i;
    }
    var total = number('pilot-sp-total');
    m.body.appendChild(field('SP earned', total));
    var boxes = el('div', 'stat-boxes');
    var stats = ladders.map(function (l) { var b = SPAllocator.statBox(l); boxes.appendChild(b); return b; });
    var cols = ladders.map(function (l) { var i = number('pilot-sp-' + l.key); m.body.appendChild(field(l.name + ' SP', i)); return i; });
    m.body.appendChild(boxes);
    var mvps = number('pilot-sp-mvps'), sorties = number('pilot-sp-sorties');
    m.body.appendChild(field('MVPs', mvps));
    m.body.appendChild(field('Sorties', sorties));
    var summary = el('p', 'alloc-remaining');
    summary.id = 'pilot-sp-summary';
    var dropNote = el('p', 'muted');
    dropNote.id = 'pilot-sp-forgotten';
    m.body.appendChild(summary);
    m.body.appendChild(dropNote);
    var save = button('Save', 'button danger');
    m.actions.appendChild(save);
    m.actions.appendChild(button('Cancel', null, function () { m.close(); }));

    function current() { return pilotByID(who.value); }
    function load() {
      var p = current();
      total.value = p.earned;
      ladders.forEach(function (l, i) { cols[i].value = p.sp[l.key] || 0; });
      mvps.value = p.mvps;
      sorties.value = p.sorties;
      refresh();
    }
    // The abilities the Edge abilities column pays for, the first learned kept.
    function kept(p, sp) {
      var l = ladders.filter(function (x) { return x.key === 'edge_abilities'; })[0];
      var slots = l ? SPAllocator.reach(l, sp.edge_abilities || 0).level : p.learned.length;
      return p.learned.slice(0, Math.max(0, slots));
    }
    function values() {
      var sp = {};
      ladders.forEach(function (l, i) { sp[l.key] = num(cols[i].value); });
      return { total: num(total.value), sp: sp, mvps: num(mvps.value), sorties: num(sorties.value) };
    }
    function refresh() {
      var p = current(), v = values();
      ladders.forEach(function (l, i) { stats[i].show(v.sp[l.key]); });
      var allocated = SPAllocator.spentOf(v, ladders);
      var over = allocated > v.total;
      summary.textContent = over ? commas(allocated) + ' SP allocated is more than the ' + commas(v.total) + ' earned.'
        : commas(allocated) + ' of ' + commas(v.total) + ' SP allocated, ' + commas(v.total - allocated) + ' unallocated.';
      summary.classList.toggle('form-error', over);
      var gone = p.learned.slice(kept(p, v.sp).length).map(function (a) { return a.name; });
      dropNote.textContent = gone.length ? 'Forgotten: ' + gone.join(', ') + '.' : '';
      dropNote.hidden = !gone.length;
      var same = v.total === p.earned && v.mvps === p.mvps && v.sorties === p.sorties && ladders.every(function (l) { return v.sp[l.key] === (p.sp[l.key] || 0); });
      save.disabled = over || same;
      m.error('');
    }
    who.addEventListener('change', load);
    save.addEventListener('click', function () {
      var p = current(), v = values();
      saving(save, 'Saving', saveCard(p, { total: v.total, sp: v.sp, mvps: v.mvps, sorties: v.sorties,
        abilities: kept(p, v.sp).map(function (a) { return a.id; }) }), m, function () { m.close(); });
    });
    load();
    m.open();
  }
  (function () {
    var open = document.getElementById('pilot-sp-open');
    if (!open) return;
    open.addEventListener('click', function () {
      if (force.operation) { fail(new Error(lockMessage())); return; }
      openPilotSP();
    });
  })();

  // The Danger zone (the template's, like the Classic campaign page's): Delete force opens a confirmation popup; confirming asks once more ("Are you
  // sure?"), which deletes the force and goes back to the forces list.
  (function () {
    var dialog = document.getElementById('delete-dialog'), open = document.getElementById('delete-open');
    if (!dialog || !open || typeof dialog.showModal !== 'function') return;
    var error = document.getElementById('delete-error');
    function title() { document.getElementById('delete-title').textContent = 'Delete ' + force.name + '?'; }
    open.addEventListener('click', function () { title(); error.textContent = ''; dialog.showModal(); });
    document.getElementById('delete-cancel').addEventListener('click', function () { dialog.close(); });
    dialog.addEventListener('click', function (e) { if (e.target === dialog) dialog.close(); });
    document.getElementById('delete-form').addEventListener('submit', function (e) {
      e.preventDefault();
      dialog.close();
      Confirm.ask({
        title: 'Are you sure?', message: force.name + ', its pilots and its campaign log will be lost for good.',
        confirmLabel: 'Yes, delete it', busyLabel: 'Deleting', danger: true,
        action: function () { return post('/api/aces/force/delete', { force: force.id }).then(function () { return ''; }, function (err) { return err.message; }); }
      }).then(function (done) { if (done) window.location.href = '/aces/' + force.campaign.id + '/'; });
    });
  })();

  draw();
})();
