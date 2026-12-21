// A Hot Spots command's market this month (market.go): the 'Mechs for sale where it is, each bought once at its base BV. Opened by any button with
// data-market-open (the force page's View market, beside its star map; Manage's Purchase New Units), on a page whose #market-data holds the market's JSON and
// data-campaign, data-warchest and data-debt. Buying one asks first, then posts its offer to /api/hangar/purchase and reloads the page. Below it, the
// Scrapyard's wreck of the month (scrapyard.go), bought once a month at half its BV through /api/hotspots/scrapyard/buy. Names go in as text.
(function () {
  var host = document.getElementById('market-data');
  if (!host || typeof MechRow === 'undefined' || typeof Confirm === 'undefined') return;
  var data;
  try { data = JSON.parse(host.dataset.market); } catch (e) { return; }
  var el = Dom.el, commas = Dom.commas;
  var warchest = parseInt(host.dataset.warchest, 10) || 0;
  var inDebt = host.dataset.debt === '1';

  var bought = data.offers.filter(function (o) { return o.bought; }).length;
  var full = data.pick > 0 && bought >= data.pick; // a list to choose from, chosen

  function rollText() {
    if (data.pick) {
      var n = data.pick === 1 ? 'one' : String(data.pick);
      return 'Choose ' + n + ' of them' + (bought ? ' (' + bought + ' bought)' : '') + '.';
    }
    if (!data.rolls || !data.rolls.length) return data.offers.length === 1 ? 'One ’Mech for sale each month.' : data.offers.length + ' ’Mechs for sale each month.';
    var steps = data.rolls.map(function (t, i) { return t + '+ ' + ['one', 'two', 'three', 'four'][i]; }).join(', ');
    return 'Rolled ' + data.roll + ' on 2D6 (' + steps + ').';
  }

  function buy(o) {
    var name = o.unit.name + (o.unit.model ? ' ' + o.unit.model : '');
    Confirm.ask({
      title: 'Buy the ' + name + '?',
      message: 'It joins the hangar undamaged, with full ammunition.',
      items: [{ label: 'Price', value: '−' + commas(o.unit.bv) + ' SP' }, { label: 'Warchest', value: commas(warchest) + ' → ' + commas(warchest - o.unit.bv) + ' SP' }],
      confirmLabel: 'Buy', busyLabel: 'Buying',
      action: function () {
        return fetch('/api/hangar/purchase', {
          method: 'POST', credentials: 'same-origin',
          headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
          body: 'campaign=' + encodeURIComponent(host.dataset.campaign) + '&offer=' + o.offer
        }).then(function (res) {
          if (res.ok) { window.location.reload(); return ''; }
          return res.text().then(function (t) { return t.trim() || 'Could not buy it.'; });
        });
      }
    });
  }

  var scrapConditions = { nearly: 'Nearly Impossible', destroyed: 'Destroyed', crippled: 'Crippled' };
  var scrapArrival = {
    nearly: 'Nearly beyond repair: it arrives next month only if a 1D6 then rolls 4 or more, destroyed; on 1 to 3 the money is lost.',
    destroyed: 'It joins the hangar destroyed, to be repaired.',
    crippled: 'It joins the hangar crippled, to be repaired.'
  };

  function buyScrap(sc) {
    var name = sc.unit.name + (sc.unit.model ? ' ' + sc.unit.model : '');
    Confirm.ask({
      title: 'Buy the ' + name + ' wreck?',
      message: scrapArrival[sc.condition],
      items: [{ label: 'Price', value: '−' + commas(sc.price) + ' SP' }, { label: 'Warchest', value: commas(warchest) + ' → ' + commas(warchest - sc.price) + ' SP' }],
      confirmLabel: 'Buy', busyLabel: 'Buying',
      action: function () {
        return fetch('/api/hotspots/scrapyard/buy', {
          method: 'POST', credentials: 'same-origin',
          headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
          body: 'campaign=' + encodeURIComponent(host.dataset.campaign)
        }).then(function (res) {
          if (res.ok) { window.location.reload(); return ''; }
          return res.text().then(function (t) { return t.trim() || 'Could not buy it.'; });
        });
      }
    });
  }

  function scrapyard() {
    var sc = data.scrap;
    var sec = el('section', 'market-scrap');
    sec.id = 'market-scrap';
    var where = el('p', 'scrap-where');
    where.appendChild(el('b', null, 'Scrapyard'));
    where.appendChild(document.createTextNode(' · one wreck a month, anywhere, at half its BV'));
    sec.appendChild(where);
    sec.appendChild(el('p', 'muted scrap-roll', 'Rolled ' + sc.rolls[0] + ' (' + sc.class + '), ' + sc.rolls[1] + ' on its table and ' + sc.rolls[2] +
      ' for its condition on 2D6. ' + sc.source + '.'));
    if (sc.pending) sec.appendChild(el('p', 'form-note', 'The ' + sc.pending + ' bought last month waits for its roll as the next month begins.'));
    var list = el('div', 'mech-list market-list');
    var row = MechRow.withoutPilot(sc.unit);
    row.condition = sc.condition === 'crippled' ? 'crippled' : 'destroyed';
    row.conditionNote = scrapConditions[sc.condition] + ': ' + scrapArrival[sc.condition];
    row.badge = sc.bought ? 'Bought' : commas(sc.price) + ' SP';
    var short = sc.price > warchest;
    if (!sc.bought) row.actions = [{ label: 'Buy', title: inDebt ? 'Not while in Warchest Debt' : short ? 'The warchest can’t cover it' : 'Buy for ' + commas(sc.price) + ' SP',
      disabled: inDebt || short, onClick: function () { buyScrap(sc); } }];
    var built = MechRow.build(row);
    built.dataset.scrap = sc.condition;
    if (sc.bought) built.classList.add('market-bought');
    list.appendChild(built);
    sec.appendChild(list);
    if (!sc.bought) sec.appendChild(el('p', 'muted scrap-note', scrapArrival[sc.condition]));
    return sec;
  }

  function open() {
    var dlg = el('dialog', 'wizard market-dialog');
    dlg.setAttribute('aria-labelledby', 'market-title');
    var f = el('form');
    f.method = 'dialog';
    var head = el('header', 'market-head');
    var title = el('h2', null, 'Market');
    title.id = 'market-title';
    head.appendChild(title);
    head.appendChild(el('span', 'market-month', data.month));
    f.appendChild(head);
    var body = el('div', 'market-body');
    if (data.place) {
      var where = el('p', 'market-where');
      where.appendChild(el('b', null, data.place));
      where.appendChild(document.createTextNode(' · ' + data.table));
      body.appendChild(where);
      body.appendChild(el('p', 'muted market-roll', rollText() + ' ' + data.source + '.'));
    }
    if (data.none) body.appendChild(el('p', 'form-note market-none', data.none));
    if (inDebt && data.offers.length) body.appendChild(el('p', 'form-note', 'The command is in Warchest Debt: it can’t buy until the debt is paid.'));
    var list = el('div', 'mech-list market-list');
    list.id = 'market-list';
    data.offers.forEach(function (o) {
      var row = MechRow.withoutPilot(o.unit);
      var short = o.unit.bv > warchest;
      if (o.bought) row.badge = 'Bought';
      else row.actions = [{ label: 'Buy', title: inDebt ? 'Not while in Warchest Debt' : full ? 'The command has bought as many as it may here' : short ? 'The warchest can’t cover it' : 'Buy for ' + commas(o.unit.bv) + ' SP',
        disabled: inDebt || short || full, onClick: function () { buy(o); } }];
      var built = MechRow.build(row);
      built.dataset.offer = o.offer;
      if (o.bought) built.classList.add('market-bought');
      list.appendChild(built);
    });
    if (data.offers.length) body.appendChild(list);
    if (data.scrap) body.appendChild(scrapyard());
    f.appendChild(body);
    var acts = el('div', 'wizard-actions');
    var close = el('button', 'button', 'Close');
    close.type = 'button';
    close.addEventListener('click', function () { dlg.close(); });
    acts.appendChild(close);
    var purse = el('span', 'market-warchest'); // the warchest, at the right of the actions
    purse.appendChild(el('span', null, 'Warchest'));
    purse.appendChild(el('b', null, commas(warchest) + ' SP'));
    acts.appendChild(purse);
    f.appendChild(acts);
    dlg.appendChild(f);
    dlg.addEventListener('close', function () { dlg.remove(); });
    document.body.appendChild(dlg);
    dlg.showModal();
    dlg.focus();
  }

  document.querySelectorAll('[data-market-open]').forEach(function (b) {
    b.addEventListener('click', function (e) { e.preventDefault(); open(); });
  });
})();
