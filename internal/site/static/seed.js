// The account dialog: the accounts this browser has used (switch, forget), adding one (new, by seed, or with Discord) and the one in use (name, seed,
// Discord). The server sets the cookies; the page only ever has the seed in use. Each campaign's hangar link is asked for on the campaign page.
(function () {
  var dialog = document.getElementById('seed-dialog');
  if (!dialog || typeof dialog.showModal !== 'function') return;

  var views = {};
  Array.prototype.forEach.call(dialog.querySelectorAll('[data-view]'), function (v) { views[v.dataset.view] = v; });
  var seedForm = document.getElementById('seed-form');
  var newForm = document.getElementById('new-form');
  var setupForm = document.getElementById('setup-form'); // the account in use (absent without one)
  var input = document.getElementById('seed-input');
  var seedError = document.getElementById('seed-error');
  var newName = document.getElementById('new-name');
  var newError = document.getElementById('new-error');
  var accountInput = document.getElementById('account-input');
  var setupError = document.getElementById('setup-error');

  var seed = dialog.dataset.seed; // the seed in use
  var hasSeed = seed !== '';
  var configured = dialog.dataset.configured === '1';

  var SEED_PATTERN = /^[a-z0-9]{8,32}$/;

  function skipped() { try { return sessionStorage.getItem('seedSkipped') === '1'; } catch (e) { return false; } }
  function remember() { try { sessionStorage.setItem('seedSkipped', '1'); } catch (e) {} }

  // Random seeds read like a callsign: two English words and 12 random letters and digits, e.g. "ironfalcon7k2m9qx4ta0b". The words are only flavour (about
  // 23 bits); the tail carries the strength (about 62 bits).
  var ADJECTIVES = [
	'amber', 'ashen', 'azure', 'bitter', 'black', 'bleak', 'bold', 'brazen', 'bright', 'brisk',
  	'broken', 'bronze', 'burning', 'calm', 'cold', 'copper', 'crimson', 'crooked', 'dark', 'dawn',
  	'deep', 'distant', 'dread', 'dusky', 'eager', 'early', 'empty', 'faded', 'fallen', 'feral',
  	'fierce', 'final', 'fleet', 'frozen', 'gilded', 'golden', 'grand', 'gray', 'grim', 'hard',
  	'hidden', 'hollow', 'hungry', 'idle', 'iron', 'ivory', 'keen', 'lone', 'loyal', 'lucid',
  	'mighty', 'mute', 'narrow', 'noble', 'northern', 'oaken', 'odd', 'pale', 'patient', 'proud',
  	'quick', 'quiet', 'rapid', 'restless', 'rough', 'rugged', 'rusted', 'sacred', 'savage',
  	'scarlet', 'sharp', 'silent', 'silver', 'slate', 'sleek', 'slow', 'solemn', 'stark', 'steady',
  	'steel', 'stern', 'stoic', 'stormy', 'sturdy', 'swift', 'tame', 'tawny', 'thorned', 'true',
  	'vast', 'vivid', 'weary', 'wild', 'winter', 'wise', 'wry'
  ];
  var NOUNS = [
	'anvil', 'arrow', 'ash', 'badger', 'banner', 'basalt', 'beacon', 'blade', 'blaze', 'bolt',
  	'boulder', 'bridge', 'canyon', 'cinder', 'circle', 'citadel', 'cliff', 'comet', 'crag',
  	'crest', 'crown', 'dagger', 'delta', 'dune', 'eagle', 'ember', 'falcon', 'fang', 'flame',
  	'forge', 'fox', 'frost', 'gale', 'gauntlet', 'glacier', 'granite', 'hammer', 'harbor', 'hawk',
  	'helm', 'hollow', 'horizon', 'hound', 'jackal', 'keep', 'lance', 'lantern', 'lynx', 'mantle',
  	'marsh', 'mesa', 'mirror', 'moon', 'oath', 'onyx', 'outpost', 'owl', 'pact', 'peak', 'pike',
  	'plain', 'prowler', 'quarry', 'raven', 'reef', 'relic', 'ridge', 'ripple', 'rook', 'sabre',
  	'sand', 'shield', 'shrike', 'siege', 'smoke', 'spear', 'spire', 'stag', 'steppe', 'stone',
  	'storm', 'summit', 'talon', 'tempest', 'thorn', 'thunder', 'tide', 'torch', 'tower', 'trial',
  	'tundra', 'valley', 'vanguard', 'vigil', 'viper', 'warden', 'wolf', 'wraith', 'zenith'
  ];

  // Unbiased random integer in [0, n): reject values that would skew the modulo.
  function randomInt(n) {
    var limit = Math.floor(0x100000000 / n) * n;
    var buf = new Uint32Array(1);
    do { crypto.getRandomValues(buf); } while (buf[0] >= limit);
    return buf[0] % n;
  }

  var TAIL = 'abcdefghijklmnopqrstuvwxyz0123456789';
  function randomSeed() {
    var tail = '';
    for (var i = 0; i < 12; i++) tail += TAIL.charAt(randomInt(TAIL.length));
    return ADJECTIVES[randomInt(ADJECTIVES.length)] + NOUNS[randomInt(NOUNS.length)] + tail;
  }

  function sanitize() {
    var clean = input.value.toLowerCase().replace(/[^a-z0-9]/g, '').slice(0, 32);
    if (clean !== input.value) input.value = clean;
  }

  function show(name) {
    Object.keys(views).forEach(function (k) { views[k].hidden = k !== name; });
    Array.prototype.forEach.call(dialog.querySelectorAll('.form-error'), function (e) { e.textContent = ''; });
    dialog.setAttribute('aria-labelledby', views[name].querySelector('h2').id);
    var f = views[name].querySelector('input:not([readonly])');
    if (f) { f.focus(); f.select(); }
  }

  // Where the dialog opens: the list of accounts; naming the one in use if it has no name; choosing one when there are none.
  function homeView() {
    if (!views.list) return 'add';
    return hasSeed && !configured ? 'details' : 'list';
  }

  function openDialog(view) {
    if (!dialog.open) {
      // Edits left when the dialog was closed are dropped.
      input.value = '';
      newName.value = ''; // a seed already made for a new account (pending) is kept: the cookie is on it
      if (accountInput) accountInput.value = accountInput.defaultValue;
      dialog.showModal();
    }
    show(view || homeView());
  }

  function close() {
    if (!hasSeed || !configured) remember();
    dialog.close();
  }

  function post(url, body) {
    return fetch(url, {
      method: 'POST',
      headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
      body: body,
      credentials: 'same-origin'
    });
  }
  function failure(res, fallback) { return res.text().then(function (t) { return t.trim() || fallback; }); }
  function reload() {
    try { sessionStorage.removeItem('seedSkipped'); } catch (e) {} // the skip belonged to the account before
    location.reload();
  }

  Array.prototype.forEach.call(dialog.querySelectorAll('[data-go]'), function (b) {
    b.addEventListener('click', function () { show(b.dataset.go); });
  });
  Array.prototype.forEach.call(dialog.querySelectorAll('[data-close]'), function (b) { b.addEventListener('click', close); });
  input.addEventListener('input', function () { sanitize(); seedError.textContent = ''; });
  document.getElementById('seed-random').addEventListener('click', function () {
    input.value = randomSeed();
    seedError.textContent = '';
    input.focus();
  });
  newName.addEventListener('input', function () { newError.textContent = ''; });
  if (accountInput) accountInput.addEventListener('input', function () { setupError.textContent = ''; });

  // The list: a click switches; the one in use opens its details; Forget drops one from this browser.
  var current = dialog.querySelector('.account-current');
  if (current) current.addEventListener('click', function () { show('details'); });
  var listError = document.getElementById('list-error');
  Array.prototype.forEach.call(dialog.querySelectorAll('.account-switch'), function (b) {
    b.addEventListener('click', function () {
      post('/api/seed/switch', 'id=' + encodeURIComponent(b.dataset.id)).then(function (res) {
        if (res.ok) return reload();
        return failure(res, 'Could not switch accounts.').then(function (t) { listError.textContent = t; });
      }, function () { listError.textContent = 'Could not reach the server.'; });
    });
  });
  Array.prototype.forEach.call(dialog.querySelectorAll('.account-forget'), function (b) {
    b.addEventListener('click', function () {
      Confirm.ask({
        title: 'Forget ' + b.dataset.name + '?',
        message: 'This browser stops listing the account. It is not deleted: you can come back with its seed' + (document.getElementById('discord-account') ? ' or Discord' : '') + ', so make sure you have it written down.',
        confirmLabel: 'Forget account',
        danger: true,
        action: function () {
          return post('/api/seed/forget', 'id=' + encodeURIComponent(b.dataset.id)).then(function (res) {
            return res.ok ? '' : failure(res, 'Could not forget the account.');
          }, function () { return 'Could not reach the server.'; });
        }
      }).then(function (ok) { if (ok) location.reload(); });
    });
  });

  // A new account: a random seed is made, then the account is named. A seed made but not named (the name was refused) is kept for the next try.
  var pending = '';
  newForm.addEventListener('submit', function (e) {
    e.preventDefault();
    var name = newName.value.trim();
    if (!name) { newError.textContent = 'Name your account.'; return; }
    var made = pending ? Promise.resolve() : post('/api/seed', 'add=1&seed=' + encodeURIComponent(pending = randomSeed())).then(function (res) {
      if (res.ok) return;
      pending = '';
      return failure(res, 'Could not make the account.').then(function (t) { throw new Error(t); });
    });
    made.then(function () {
      return post('/api/account', 'account=' + encodeURIComponent(name)).then(function (res) {
        if (res.ok) return reload();
        return failure(res, 'Could not save the account.').then(function (t) { newError.textContent = t; });
      });
    }).catch(function (err) { newError.textContent = err instanceof TypeError ? 'Could not reach the server.' : err.message; });
  });

  // An account from its seed: added to the ones this browser has; the page then opens on it, asking its name if it has none.
  seedForm.addEventListener('submit', function (e) {
    e.preventDefault();
    sanitize();
    if (!SEED_PATTERN.test(input.value)) {
      seedError.textContent = 'A seed is 8 to 32 lowercase letters and digits.';
      return;
    }
    post('/api/seed', 'add=1&seed=' + encodeURIComponent(input.value)).then(function (res) {
      if (res.ok) return reload();
      return failure(res, 'Could not use the seed.').then(function (t) { seedError.textContent = t; });
    }, function () { seedError.textContent = 'Could not reach the server.'; });
  });

  if (setupForm) {
    setupForm.addEventListener('submit', function (e) {
      e.preventDefault();
      var account = accountInput.value.trim();
      if (!account) { setupError.textContent = 'Name your account.'; return; }
      post('/api/account', 'account=' + encodeURIComponent(account)).then(function (res) {
        if (res.ok) return reload();
        return failure(res, 'Could not save the account.').then(function (t) { setupError.textContent = t; });
      }, function () { setupError.textContent = 'Could not reach the server.'; });
    });

    document.getElementById('seed-copy').addEventListener('click', function () {
      var btn = this, box = document.getElementById('seed-shown');
      function done(ok) {
        btn.textContent = ok ? 'Copied' : 'Press Ctrl+C';
        setTimeout(function () { btn.textContent = 'Copy'; }, 1500);
      }
      box.select();
      if (navigator.clipboard && navigator.clipboard.writeText) {
        navigator.clipboard.writeText(box.value).then(function () { done(true); }, function () { done(false); });
      } else {
        done(false);
      }
    });
  }

  // Discord sign-in and linking come back to this page: the link carries where it is.
  Array.prototype.forEach.call(document.querySelectorAll('a[data-discord]'), function (a) {
    a.addEventListener('click', function () {
      var u = new URL(a.href, location.href);
      u.searchParams.set('return', location.pathname + location.search);
      a.href = u.pathname + u.search;
    });
  });
  var unlink = document.getElementById('discord-unlink');
  if (unlink) unlink.addEventListener('click', function () {
    Confirm.ask({
      title: 'Unlink Discord?',
      message: 'Signing in with Discord will no longer open this account. Keep your seed: it is then the only way back in.',
      confirmLabel: 'Unlink Discord',
      danger: true,
      action: function () {
        return post('/api/discord/unlink', '').then(function (res) {
          return res.ok ? '' : failure(res, 'Could not unlink Discord.');
        }, function () { return 'Could not reach the server.'; });
      }
    }).then(function (ok) { if (ok) location.reload(); });
  });

  dialog.addEventListener('cancel', function () { if (!hasSeed || !configured) remember(); }); // Esc key
  document.getElementById('seed-btn').addEventListener('click', function () { openDialog(); });

  if (!skipped() && !dialog.dataset.quiet) { // a page that needs no account (the star map) doesn't ask
    if (!hasSeed || !configured) openDialog();
  }
})();
