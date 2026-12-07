// critbridge.js is injected into an Aces link's MekBay page (mekbayproxy.critBridge): see critBridgeScript in proxy.go. It is a file of its own so it can be
// syntax-checked and run against MekBay's dialog markup in the browser suite (browsertests/tests/critbridge.spec.js).
(function () {
  var KINDS = { 'Unit Destroyed': 'unit-destroyed', 'Crew Killed': 'crew-killed', 'Crew Stunned': 'crew-stunned', 'Ammo Hit': 'ammo', 'Fuel Hit': 'fuel' };
  var ENDS = { 'unit-destroyed': true, 'crew-killed': true, 'ammo': true, 'fuel': true }; // the site takes the unit out of its force (aces.CritRemoval)
  var KEY = 'battletech.operation', operation = '';
  try {
    operation = new URLSearchParams(location.search).get('operation') || '';
    if (operation) sessionStorage.setItem(KEY, operation); else operation = sessionStorage.getItem(KEY) || '';
  } catch (e) {}
  var lastUnit = '';
  document.addEventListener('click', function (e) {
    var cell = e.target && e.target.closest ? e.target.closest('[data-unit-id]') : null;
    lastUnit = cell ? cell.getAttribute('data-unit-id') || '' : '';
  }, true);
  function text(el) { return el ? (el.textContent || '').trim() : ''; }
  function dismissOf(actions) {
    var bs = actions.querySelectorAll('button');
    for (var i = 0; i < bs.length; i++) if (text(bs[i]).toUpperCase() === 'DISMISS') return bs[i];
    return null;
  }
  function update(dialog) {
    if (!dialog.hasAttribute('data-bt-unit')) dialog.setAttribute('data-bt-unit', lastUnit); // the card it was opened from
    var unit = dialog.getAttribute('data-bt-unit');
    var actions = dialog.querySelector('[dialog-actions]');
    if (!actions) return;
    var kind = KINDS[text(dialog.querySelector('.result-type'))] || '';
    var mine = actions.querySelector('.bt-crit-report');
    var dismiss = dismissOf(actions);
    // Only where MekBay offers nothing but DISMISS: no CASE message (CASE adds 1 damage, CASE II and ENE negate it), no button of its own.
    var mitigated = !!dialog.querySelector('.mitigation-message');
    var ok = kind && unit && dismiss && !mitigated && actions.querySelectorAll('button:not(.bt-crit-report)').length === 1;
    if (!ok) { if (mine) mine.remove(); return; }
    if (mine && mine.getAttribute('data-kind') === kind) return;
    if (mine) mine.remove();
    var b = document.createElement('button');
    b.type = 'button';
    b.className = 'bt-button primary bt-crit-report';
    b.textContent = 'APPLY';
    b.title = ENDS[kind] ? 'Record it for this sortie on the campaign site and remove the unit from its force, then dismiss' : 'Record it for this sortie on the campaign site, then dismiss';
    b.setAttribute('data-kind', kind);
    function note(message, color) {
      var n = document.createElement('div');
      n.className = 'bt-crit-note';
      n.setAttribute('role', 'alert');
      n.style.cssText = 'margin:8px 0;font-size:0.9em;color:' + color + ';';
      n.textContent = (message || '').trim();
      actions.parentNode.insertBefore(n, actions);
    }
    b.addEventListener('click', function () {
      b.disabled = true;
      var old = dialog.querySelector('.bt-crit-note');
      if (old) old.remove();
      fetch('/__bt/crit', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ operation: operation, unit: unit, kind: kind }) })
        .then(function (res) {
          if (res.status === 204) { var d = dismissOf(actions); if (d) d.click(); return; }
          // 200: recorded, with something left for the players to do (the card couldn't be taken out): said in the dialog, which stays open.
          if (res.status === 200) return res.text().then(function (t) { b.textContent = 'APPLIED'; note(t, '#f0c24b'); });
          return res.text().then(function (t) { throw new Error((t || '').trim() || 'The critical hit could not be recorded.'); });
        })
        .catch(function (err) {
          b.disabled = false;
          note(err.message || 'The critical hit could not be recorded.', '#ff8d83');
        });
    });
    actions.insertBefore(b, dismiss);
  }
  function scan() {
    var titles = document.querySelectorAll('[dialog-title]');
    for (var i = 0; i < titles.length; i++) {
      if (text(titles[i]).toUpperCase() !== 'CRITICAL HIT ROLL') continue;
      var dialog = titles[i].parentNode;
      if (dialog) update(dialog);
    }
  }
  var queued = false;
  new MutationObserver(function () {
    if (queued) return;
    queued = true;
    Promise.resolve().then(function () { queued = false; scan(); });
  }).observe(document.documentElement, { childList: true, subtree: true, characterData: true });
})();
