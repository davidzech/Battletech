// The Manage page's Overview: the default number of players, the same [1][2][3][4] picker as the Deploy wizard's, up to the campaign's maximum, in the Settings
// dialog (as an Aces force's Settings). It is where every Deploy starts (a single deploy can still change it).
(function () {
  var settings = document.getElementById('settings-dialog'), settingsOpen = document.getElementById('settings-open');
  if (settings && settingsOpen && typeof settings.showModal === 'function') {
    settingsOpen.addEventListener('click', function () { settings.showModal(); });
    document.getElementById('settings-close').addEventListener('click', function () { settings.close(); });
    settings.addEventListener('click', function (e) { if (e.target === settings) settings.close(); });
  }
})();
(function () {
  var box = document.getElementById('overview');
  var pick = document.getElementById('overview-players-pick');
  if (!box || !pick) return;
  var max = Math.min(4, Math.max(1, parseInt(box.dataset.maxPlayers, 10) || 1));
  var min = Math.min(max, Math.max(1, parseInt(box.dataset.minPlayers, 10) || 1));
  var players = Math.min(max, Math.max(min, parseInt(box.dataset.players, 10) || min));
  var error = document.getElementById('overview-error');
  var busy = false;

  var el = Dom.el;
  var show = null; // the picker's buttons, made only when there is a choice (see the end)
  function render() { show(players, busy); }

  function choose(n) {
    if (n === players || busy) return;
    error.textContent = '';
    busy = true;
    render();
    fetch('/api/campaign/players', {
      method: 'POST', headers: { 'Content-Type': 'application/x-www-form-urlencoded' }, credentials: 'same-origin',
      body: 'campaign=' + encodeURIComponent(box.dataset.campaign) + '&players=' + n
    }).then(function (res) {
      busy = false;
      if (res.ok) { players = n; render(); return; }
      render();
      return res.text().then(function (t) { error.textContent = t.trim() || 'Could not save the player count.'; });
    }, function () { busy = false; render(); error.textContent = 'Could not reach the server.'; });
  }

  // The force's name, renamed in place as a pilot's is on their card (pilots.js): the pencil turns it into a text field with a confirm check embedded in it
  // (the check or Enter saves, Escape cancels), the field yellow-bordered while it has the focus.
  var CHECK = '<svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M20 6 9 17l-5-5"/></svg>';
  var nameBox = document.getElementById('force-name');
  var nameValue = document.getElementById('force-name-value');
  var nameEdit = document.getElementById('force-name-edit');
  if (nameBox && nameValue && nameEdit) {
    var form = null;
    nameEdit.addEventListener('click', function () {
      if (form) return;
      var current = nameEdit.dataset.name || '';
      form = el('form', 'name-form force-name-form');
      var input = el('input');
      input.type = 'text'; input.maxLength = 40; input.value = current; input.autocomplete = 'off'; input.spellcheck = false;
      input.setAttribute('aria-label', 'Force name');
      var ok = el('button', 'name-ok');
      ok.type = 'submit'; ok.title = 'Save the name'; ok.setAttribute('aria-label', 'Save the name');
      ok.innerHTML = CHECK; // a constant above, never data
      form.appendChild(input);
      form.appendChild(ok);
      nameValue.hidden = true; nameEdit.hidden = true;
      nameBox.appendChild(form);
      input.focus(); input.select();
      function close() { form.remove(); form = null; nameValue.hidden = false; nameEdit.hidden = false; }
      form.addEventListener('submit', function (e) {
        e.preventDefault();
        var name = input.value.trim();
        if (!name) { error.textContent = 'Name your force.'; return; }
        if (name === current) { error.textContent = ''; close(); return; }
        error.textContent = '';
        ok.disabled = true;
        fetch('/api/campaign/force-name', {
          method: 'POST', headers: { 'Content-Type': 'application/x-www-form-urlencoded' }, credentials: 'same-origin',
          body: 'campaign=' + encodeURIComponent(box.dataset.campaign) + '&name=' + encodeURIComponent(name)
        }).then(function (res) {
          if (res.ok) { nameValue.textContent = name.replace(/\s+/g, ' '); nameEdit.dataset.name = name.replace(/\s+/g, ' '); close(); return; }
          ok.disabled = false;
          return res.text().then(function (t) { error.textContent = t.trim() || 'Could not rename the force.'; });
        }, function () { ok.disabled = false; error.textContent = 'Could not reach the server.'; });
      });
      input.addEventListener('keydown', function (e) { if (e.key === 'Escape') { e.preventDefault(); error.textContent = ''; close(); } });
    });
  }

  // A campaign that is always played by the same number of players has nothing to choose: show the number.
  if (min === max) {
    pick.appendChild(el('b', 'hangar-stat-value', String(min)));
    return;
  }
  show = Dom.players(pick, min, max, choose);
  render();
})();
