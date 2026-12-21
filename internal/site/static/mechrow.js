// A mech row in the style of MekBay's: a role band down the left edge, the unit's icon, the model above a bold name,
// and chips for BV, tonnage and the pilot's Gunnery/Piloting. Everywhere the site lists mechs builds its rows here, so
// they look the same. The name is the Clan name when the design has one (the server decides; this only displays).
//
//   MechRow.build({ name, model, role, icon, tons, bv, pv, pvOnly, gunnery, piloting, pilot,
//                   unknown, destroyed, damaged, notMech, externalUrl }) -> HTMLElement
//   MechRow.attachCard(row, build)  the row's unit card (build() makes it) on hover or focus, right-aligned under it
//   MechRow.withoutPilot(unit)      a copy of a unit view without gunnery, piloting and pilot, for a row that leaves the pilot out
//
// externalUrl (a https://mekbay.com/ link) adds an "opens in a new tab" button at the right of the row. It is opt-in: the deploy popup's rows are
// checkbox labels and have none.
(function () {
  // The icon URLs this page has loaded, so a redrawn row shows its icon at once (see build).
  var shownIcons = {};
  // Small icons for the tonnage and pilot chips, drawn for this site.
  var WEIGHT = '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M7.2 9h9.6l2.4 11H4.8z"/><circle cx="12" cy="5.8" r="2.6"/></svg>';
  // The crew's skills: a person (head and shoulders).
  var CREW = '<svg viewBox="3 3 18 18" aria-hidden="true"><circle cx="12" cy="7.5" r="4.5"/><path d="M3 21a9 7 0 0 1 18 0z"/></svg>'; // cropped to the figure

  // The standard "opens in a new tab" icon: a box with an arrow leaving its top right corner.
  var EXTERNAL = '<svg viewBox="0 0 24 24" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"/><path d="M15 3h6v6"/><path d="M10 14 21 3"/></svg>';

  // The pill for each condition: its label and colour class (see .mr-chip.cond-* in style.css). "ok" has none; "pristine" is "ok" said out loud, where a
  // list sets it (Complete sortie's Damage step: no damage taken).
  var CONDITIONS = {
    pristine: { label: 'Pristine', cls: 'cond-pristine' },
    armor: { label: 'Armor damage', cls: 'cond-armor' },
    structure: { label: 'Structure damage', cls: 'cond-structure' },
    crippled: { label: 'Crippled', cls: 'cond-crippled' },
    destroyed: { label: 'Destroyed', cls: 'cond-destroyed' },
    truly: { label: 'Truly destroyed', cls: 'cond-truly' }
  };

  // ---- The status pills' hover card: the same floating card as the unit icons and Edge ability chips, instead of a plain browser tooltip. One element
  // for the page, filled for the pill under the pointer (or focused with the keyboard). Inside an open dialog it lives in that dialog, so it isn't
  // hidden beneath it.
  var LOCS = {
    HD: 'Head', CT: 'Center Torso', LT: 'Left Torso', RT: 'Right Torso', LA: 'Left Arm', RA: 'Right Arm', LL: 'Left Leg', RL: 'Right Leg',
    FLL: 'Front Left Leg', FRL: 'Front Right Leg', RLL: 'Rear Left Leg', RRL: 'Rear Right Leg'
  };
  function locNames(list) { return list.split(', ').map(function (c) { return LOCS[c] || c; }).join(', '); }
  function sentence(s) { return s ? s.charAt(0).toUpperCase() + s.slice(1) + (/[.!?]$/.test(s) ? '' : '.') : ''; }
  // The server's short note ("Armor damaged: HD, CT") as a sentence a player can read.
  function conditionText(note) {
    var m = /^Armor damaged: (.+)$/.exec(note || '');
    if (m) return 'Armor lost in: ' + locNames(m[1]) + '. Its internal structure is untouched.';
    m = /^Internal structure damaged: (.+)$/.exec(note || '');
    if (m) return 'Internal structure lost in: ' + locNames(m[1]) + '.';
    m = /^Critical hits: (.+)$/.exec(note || '');
    if (m) return 'Critical hits in: ' + locNames(m[1]) + '.';
    m = /^(?:Crippled|Truly destroyed): (.+)$/.exec(note || '');
    if (m) return sentence(m[1]);
    if (note === 'Destroyed') return 'Destroyed in play. It can still be repaired between scenarios.';
    return note || '';
  }

  var tip = null;
  // Dialogs clip everything inside them to their cut corner, so a card inside one would be cut off, and everything outside a modal dialog is inert, so a card on
  // the page could never be hovered. A popover solves both: it lives inside the open dialog (so the pointer can reach it) but renders in the top layer, above
  // the dialog and not clipped by it. Without popovers it simply lives inside the open dialog.
  var canPopover = typeof HTMLElement !== 'undefined' && typeof HTMLElement.prototype.showPopover === 'function';
  var hideTimer = null;   // a pending delayed hide, for a card the pointer may move onto
  var tipOwner = null;    // the element whose card is showing
  var tipInteractive = false;
  var GRACE = 250;        // ms the pointer has to travel from the element onto an interactive card before it goes away
  function cancelHide() { clearTimeout(hideTimer); hideTimer = null; }
  function hideNow() {
    cancelHide();
    if (tipOwner) tipOwner.classList.remove('tip-open');
    tipOwner = null;
    tipInteractive = false;
    place = placeFor = null;
    if (!tip) return;
    tip.hidden = true;
    if (canPopover && tip.matches(':popover-open')) tip.hidePopover();
  }
  function ensureTip() {
    if (tip) return tip;
    tip = el('div', 'unit-tip pill-tip');
    tip.id = 'pill-tip';
    tip.setAttribute('role', 'tooltip');
    if (canPopover) tip.setAttribute('popover', 'manual');
    document.body.appendChild(tip);
    tip.hidden = true;
    // An interactive card stays while the pointer is on it, and goes a moment after the pointer leaves it.
    tip.addEventListener('mouseenter', cancelHide);
    tip.addEventListener('mouseleave', function () { if (tipInteractive) { cancelHide(); hideTimer = setTimeout(hideNow, GRACE); } });
    window.addEventListener('scroll', hideNow, true); // a fixed card would drift away from its element
    Dom.onViewportChange(hideNow); // so would it when a pinch-zoomed view is panned or zoomed
    return tip;
  }
  // content: { title, cls, text, lines: [{ label, value }] }, or { build: function () -> element } for custom content; optional delay (ms), focusable: false,
  // and interactive: true to let the pointer move onto the card (and into things inside it, like the ability chips of a pilot card) without it going away;
  // align: 'right' lines the card's right edge up with the element's (a Hangar row's card, so the mechs on the left stay in view).
  // The open card's placement, for its element (placeFor): run again when the card changes size.
  var place = null, placeFor = null;
  function attachTip(pill, content) {
    if (content.focusable !== false) pill.tabIndex = 0; // false for a part of something that is already focusable
    pill.setAttribute('aria-describedby', 'pill-tip');
    function show() {
      if (!pill.isConnected) return; // the element was replaced while the card was waiting to appear: there is nowhere to put it
      cancelHide();
      var t = ensureTip();
      var host = pill.closest('dialog[open]') || document.body;
      if (t.parentNode !== host) host.appendChild(t);
      t.textContent = '';
      t.classList.toggle('wide', !!content.build);
      t.classList.toggle('interactive', !!content.interactive); // takes the pointer, with a bridge back to its element (style.css)
      if (content.build) {
        t.appendChild(content.build()); // custom content, e.g. a pilot card
      } else {
        t.appendChild(el('b', 'pill-tip-title ' + (content.cls || ''), content.title));
        if (content.text) t.appendChild(el('p', 'pill-tip-text', content.text));
      }
      if (!content.build && content.lines && content.lines.length) {
        var dl = el('dl', 'tip-facts');
        content.lines.forEach(function (l) { dl.appendChild(el('dt', null, l.label)); dl.appendChild(el('dd', null, l.value)); });
        t.appendChild(dl);
      }
      if (tipOwner && tipOwner !== pill) tipOwner.classList.remove('tip-open');
      tipOwner = pill;
      pill.classList.add('tip-open'); // the element whose card is open stays highlighted, even while the pointer is on the card
      tipInteractive = !!content.interactive;
      t.hidden = false;
      if (canPopover && !t.matches(':popover-open')) t.showPopover();
      placeFor = pill;
      place = function () {
        var above = Dom.place(t, pill.getBoundingClientRect(), content.align);
        t.classList.toggle('above', above); // which side the pointer's bridge to the pill is on
      };
      place();
      // Once more on the next frame: the first measure can come before the browser has laid the new content out (a card left over from another row).
      requestAnimationFrame(function () { if (placeFor === pill && place && !t.hidden) place(); });
      // The card can change size after it opens (its unit icon, a font, loading): placed above its element by the height it had, it would float off it.
      // While open, it is placed again whenever its size changes.
      if (typeof ResizeObserver !== 'undefined' && !t.resizeWatch) {
        t.resizeWatch = new ResizeObserver(function () { if (!t.hidden && placeFor && placeFor.isConnected && place) place(); });
        t.resizeWatch.observe(t);
      }
    }
    // content.delay (ms) makes a mouse hover wait before the card appears, and leaving (or starting a drag) first cancels it; keyboard focus
    // shows it at once.
    var timer = null;
    function hide() {
      clearTimeout(timer);
      timer = null;
      if (tipOwner === pill || !tipOwner) hideNow();
    }
    function hover() {
      clearTimeout(timer);
      if (tipOwner === pill && tip && !tip.hidden) { cancelHide(); return; } // coming back from the card to the element it belongs to
      if (content.delay > 0) timer = setTimeout(function () { timer = null; show(); }, content.delay); else show();
    }
    function leave() {
      clearTimeout(timer);
      timer = null;
      if (content.interactive && tipOwner === pill && tip && !tip.hidden) { cancelHide(); hideTimer = setTimeout(hideNow, GRACE); } else hide();
    }
    pill.addEventListener('mouseenter', hover);
    pill.addEventListener('mouseleave', leave);
    pill.addEventListener('focus', function () { clearTimeout(timer); show(); });
    pill.addEventListener('blur', hide);
    pill.addEventListener('dragstart', hide);
  }

  var el = Dom.el;

  function chip(cls, text, svg) {
    var c = el('span', 'mr-chip' + (cls ? ' ' + cls : ''));
    c.appendChild(document.createTextNode(text));
    if (svg) {
      var s = el('span', 'mr-ico');
      s.innerHTML = svg; // a constant defined above, never data
      c.appendChild(s);
    }
    return c;
  }

  function build(u) {
    var row = el('div', 'mech-row' + (u.destroyed ? ' destroyed' : ''));

    var role = el('span', 'mr-role');
    var label = u.unknown ? 'Unknown' : (u.role || 'Mech');
    var roleText = el('span', null, label);
    // The label runs down the band on one line and never wraps. The longest real role ("Missile Boat", 12
    // characters) fits at the stylesheet's size; anything longer is scaled down in proportion (the --role-scale variable the stylesheet multiplies its
    // size by, so rows that use a bigger base size, like the Deploy popup's, scale the same way).
    if (label.length > 12) roleText.style.setProperty('--role-scale', (12 / label.length).toFixed(3));
    role.appendChild(roleText);
    row.appendChild(role);

    var img = document.createElement('img');
    img.className = 'mr-icon';
    img.alt = '';
    // A long list loads its icons lazily, but an icon this page has already shown is drawn at once: a lazy, async-decoded image is blank for a frame
    // or two even from the cache, so every list that redraws its rows (the Deploy wizard, the unit search) made its icons flash.
    if (!u.icon || !shownIcons[u.icon]) {
      img.loading = 'lazy';
      img.decoding = 'async';
      if (u.icon) img.addEventListener('load', function () { shownIcons[u.icon] = true; }, { once: true });
    }
    if (u.icon) img.src = u.icon;
    row.appendChild(img);

    var main = el('div', 'mr-main');
    main.appendChild(el('span', 'mr-model', u.model || ' ')); // the nbsp keeps rows without a model the same height
    var nameLine = el('span', 'mr-nameline');
    nameLine.appendChild(el('span', 'mr-name', u.name));
    main.appendChild(nameLine);

    var chips = el('span', 'mr-chips');
    // An Aces unit (Alpha Strike) shows its PV at Skill 4 instead of its BV.
    if (u.pvOnly) chips.appendChild(chip('', u.unknown ? 'PV: ?' : 'PV: ' + Dom.commas(u.pv)));
    else chips.appendChild(chip('', u.unknown ? 'BV: ?' : 'BV: ' + Dom.commas(u.bv)));
    // An Aces unit (Alpha Strike) has a size, not a tonnage.
    // An Aces unit (Alpha Strike): its size and its target movement modifier, from its AS card.
    if (u.pvOnly && u.asSize != null && u.asType) chips.appendChild(chip('mr-size', 'SZ: ' + u.asSize));
    if (u.pvOnly && u.asCard) chips.appendChild(chip('mr-tmm', 'TMM: ' + u.asCard.tmm));
    else if (u.tons) chips.appendChild(chip('', String(u.tons), WEIGHT));
    if (u.gunnery !== undefined && u.piloting !== undefined) {
      // An Alpha Strike crew has one Skill; a Classic one Gunnery/Piloting.
      var pilot = chip('crew', u.pvOnly ? String(u.gunnery) : u.gunnery + '/' + u.piloting, CREW);
      pilot.title = (u.pilot ? u.pilot + ': ' : 'Crew: ') + (u.pvOnly ? 'Skill ' + u.gunnery : 'Gunnery ' + u.gunnery + ', Piloting ' + u.piloting);
      chips.appendChild(pilot);
    }
    // A unit with a worked-out condition (the hangar's) shows its worst state, one of armor / structure / crippled / destroyed (none when it is ok),
    // and a separate pill when its ammo is spent, damaged or not; the note says why. Rows without one (the deploy popup) keep the plain Destroyed /
    // Damaged tags.
    // An Aces unit (pvOnly) of any type has the same four: Alpha Strike's damage is the sortie log's repair lines, whatever the unit.
    if (u.condition && !u.unknown && (!u.notMech || u.pvOnly)) {
      var cond = CONDITIONS[u.condition];
      if (cond) {
        var cp = chip(cond.cls + ' has-tip', cond.label); // has-tip: the help cursor, for the note its card gives
        attachTip(cp, { title: cond.label, cls: cond.cls, text: conditionText(u.conditionNote) });
        chips.appendChild(cp);
      }
      if (u.ammoExpended) {
        var ap = chip('ammo has-tip', 'Ammo expended');
        var lines = (u.ammoBreakdown || []).map(function (a) {
          return { label: a.name, value: a.tons + (a.tons === 1 ? ' ton' : ' tons') + ' \u00b7 ' + a.used + (a.capacity ? ' of ' + a.capacity : '') + ' shots used' };
        });
        if (u.rearmCost) lines.push({ label: 'Rearm', value: u.rearmCost + ' SP' });
        attachTip(ap, { title: 'Ammo expended', cls: 'cond-ammo', text: 'Some ammunition has been used. Rearm it between scenarios.', lines: lines });
        chips.appendChild(ap);
      }
    } else if (u.destroyed) chips.appendChild(chip('bad', 'Destroyed'));
    else if (u.unknown) chips.appendChild(chip('bad', 'Unknown unit'));
    else if (u.notMech) chips.appendChild(chip('warn', 'Not a mech'));
    else if (u.damaged) chips.appendChild(chip('warn', 'Damaged'));
    main.appendChild(chips);

    row.appendChild(main);

    // A small gray external-link icon after the name opens the unit's generic page (its General tab on MekBay) in a new tab.
    if (u.externalUrl && /^https:\/\/mekbay\.com\//.test(u.externalUrl)) {
      var link = document.createElement('a');
      link.className = 'mr-ext';
      link.href = u.externalUrl;
      link.target = '_blank';
      link.rel = 'noopener noreferrer';
      link.title = 'About this unit on MekBay';
      link.setAttribute('aria-label', 'About ' + (u.name + ' ' + (u.model || '')).trim() + ' on MekBay (opens in a new tab)');
      link.innerHTML = EXTERNAL; // a constant defined above, never data
      nameLine.appendChild(link);
    }
    // actions: [{ label, title, disabled, onClick }] adds buttons at the right end of the row (the Hangar's Rearm and Repair); side, an element, goes there
    // too (a removed unit's reason, in Complete sortie).
    if ((u.actions && u.actions.length) || u.badge || u.side) {
      var box = el('span', 'mr-actions');
      if (u.side) box.appendChild(u.side);
      if (u.badge) box.appendChild(el('span', 'mr-badge', u.badge));
      (u.actions || []).forEach(function (a) {
        var b = el('button', 'mr-action' + (a.icon ? ' mr-action-icon' : ''), a.icon || a.label);
        b.type = 'button';
        if (a.title) b.title = a.title;
        b.disabled = !!a.disabled;
        b.setAttribute('aria-label', a.label + ' ' + (u.name + ' ' + (u.model || '')).trim());
        b.addEventListener('click', function (e) { e.stopPropagation(); if (!b.disabled && a.onClick) a.onClick(); });
        box.appendChild(b);
      });
      row.classList.add('has-actions');
      row.appendChild(box);
    }
    // onPick makes the row something to choose from a list: a click anywhere on it, or Enter or Space, calls it, and picked tints it like a chosen unit in the
    // deploy popup. badge is a small label at its right end ("Selected", "x2"). The row itself stays a plain box: a real button (.mr-pick), stretched over
    // the whole row, takes the click and the keyboard focus, and the external link and the action buttons sit above it beside it rather than inside it, so
    // nothing interactive is nested in a button.
    if (u.picked) row.classList.add('picked');
    // tooDear greys a row that can't be picked because it would go over a budget (its text says why, as the row's title); the pick button is disabled, and a
    // right-click on the row (a list's take-one-off) still works.
    if (u.tooDear) { row.classList.add('too-dear'); row.title = u.tooDear; }
    if (u.onPick) {
      row.classList.add('has-pick');
      var pick = el('button', 'mr-pick');
      pick.type = 'button';
      pick.setAttribute('aria-label', (u.name + ' ' + (u.model || '')).trim());
      pick.setAttribute('aria-pressed', u.picked ? 'true' : 'false');
      if (u.tooDear) pick.disabled = true;
      pick.addEventListener('click', function () { if (!pick.disabled) u.onPick(); });
      row.insertBefore(pick, row.firstChild); // first, so it is the row's first tab stop, before its link and actions
    }
    return row;
  }

  // Gives a mech row its unit card (build() makes it): shown on hover or focus under the row, right-aligned with it, so the mechs listed on the left stay in view,
  // and the row lit while it is open. The row's status pills have cards of their own, so coming back off a pill onto the row brings the unit's card back.
  function attachCard(row, buildCard) {
    attachTip(row, { align: 'right', build: buildCard });
    row.addEventListener('mouseover', function (e) {
      var own = e.target.closest && e.target.closest('[aria-describedby]');
      if ((!own || own === row) && !row.classList.contains('tip-open')) row.dispatchEvent(new Event('mouseenter'));
    });
    return row;
  }

  // A unit view without the pilot fields, for a row whose pilot is shown elsewhere or not at all: skills belong to assigning pilots, not to the mech.
  function withoutPilot(u) {
    var v = {};
    Object.keys(u).forEach(function (k) { if (k !== 'gunnery' && k !== 'piloting' && k !== 'pilot') v[k] = u[k]; });
    return v;
  }

  window.MechRow = { build: build, attachTip: attachTip, attachCard: attachCard, withoutPilot: withoutPilot, hideTip: function () { hideNow(); }, CONDITIONS: CONDITIONS };
})();
