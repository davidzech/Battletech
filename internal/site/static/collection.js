// A Hot Spots command's collection of miniatures, in the Manage page's Settings dialog: the MekBay tag its random tables draw from. Changing it takes effect from the next month.
(function () {
  var root = document.getElementById('collection');
  if (!root) return;
  var el = Dom.el;
  var state = {};
  try { state = JSON.parse(root.dataset.collection || '{}') || {}; } catch (e) { state = {}; }

  function post(link) {
    return fetch('/api/hotspots/collection', {
      method: 'POST', credentials: 'same-origin',
      headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
      body: 'campaign=' + encodeURIComponent(root.dataset.campaign) + '&link=' + encodeURIComponent(link)
    });
  }

  // The stored tag ("publicId:name") as the MekBay link it came from, so the box shows what is set.
  function linkOf(tag) {
    var i = tag.indexOf(':');
    if (i < 0) return '';
    return 'https://mekbay.com/?filters=' + encodeURIComponent('_tags:' + tag.slice(i + 1)).replace(/%20/g, '+') + '&pt=' + encodeURIComponent(tag).replace(/%20/g, '+') + '&gs=cbt';
  }
  function nameOf(link) { var i = link.indexOf(':'); return i < 0 ? link : link.slice(i + 1); }

  root.textContent = '';
  root.appendChild(el('h3', 'collection-title', 'Miniatures'));
  root.appendChild(el('p', 'muted', 'The plastic your group owns: a MekBay tag of the units and chassis you have. Every unit a market or the Scrapyard rolls that isn’t in it is replaced by one that is, of the same kind and weight class, from the command’s faction if you have one, and of a similar BV. A change applies from the next month.'));
  var status = el('p', 'collection-status');
  if (state.link) status.appendChild(document.createTextNode('Playing with “' + nameOf(state.link) + '”.'));
  else status.appendChild(document.createTextNode('Not set: the markets offer the book’s units as they are.'));
  if (state.change) {
    status.appendChild(document.createTextNode(' From next month: ' + (state.next ? '“' + nameOf(state.next) + '”' : 'no collection') + '.'));
  }
  root.appendChild(status);
  var form = el('form', 'collection-form');
  var label = el('label', null, 'MekBay tag link');
  label.setAttribute('for', 'collection-link');
  var input = document.createElement('input');
  input.id = 'collection-link'; input.className = 'wide'; input.type = 'url'; input.autocomplete = 'off'; input.spellcheck = false;
  input.placeholder = 'https://mekbay.com/?pt=\u2026';
  var current = state.change ? state.next : state.link; // what is set, or will be from next month
  if (current) input.value = linkOf(current);
  form.appendChild(label);
  form.appendChild(input);
  var save = el('button', 'button', 'Set collection');
  save.type = 'submit';
  var clear = el('button', null, 'Clear');
  clear.type = 'button';
  clear.hidden = !(state.link || state.next);
  var actions = el('div', 'collection-actions');
  actions.appendChild(save);
  actions.appendChild(clear);
  form.appendChild(actions);
  var error = el('p', 'form-error');
  error.setAttribute('role', 'alert');
  form.appendChild(error);
  root.appendChild(form);

  // A MekBay page link whose pt parameter is a tag: a public id (a UUID), a colon (encoded or not) and the tag's name, whatever its owner called it.
  var TAG_LINK = /^https?:\/\/(?:[\w-]+\.)*mekbay\.com\/?\?(?:[^#]*&)?pt=[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}(?:%3A|:)[^&#]+/i;
  function valid() { return TAG_LINK.test(input.value.trim()); }
  function sync() { save.disabled = !valid(); }
  input.addEventListener('input', sync);
  sync();

  function send(link, button) {
    error.textContent = '';
    button.disabled = true;
    post(link).then(function (res) {
      if (res.ok) { location.reload(); return; }
      button.disabled = false;
      return res.text().then(function (t) { error.textContent = t.trim() || 'Something went wrong.'; });
    }, function () { button.disabled = false; error.textContent = 'Could not reach the server.'; });
  }
  form.addEventListener('submit', function (e) {
    e.preventDefault();
    if (!valid()) return;
    send(input.value.trim(), save);
  });
  clear.addEventListener('click', function () {
    Confirm.ask({
      title: 'Clear the collection?',
      message: 'From next month the markets and the Scrapyard offer the book\u2019s units as they are, and a random OpFor is drawn from the whole catalog.',
      confirmLabel: 'Clear', busyLabel: 'Clearing', danger: true,
      action: function () { return post('').then(function (res) { return res.ok ? '' : res.text().then(function (t) { return t.trim() || 'Something went wrong.'; }); }, function () { return 'Could not reach the server.'; }); }
    }).then(function (yes) { if (yes) location.reload(); });
  });
})();
