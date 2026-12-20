// Seed popup. Step 1: choose or randomly generate a seed (the server sets the cookie).
// Step 2 (new accounts only): name the account.
// Each campaign's hangar link is asked for on the campaign page, when the campaign is started.
(function () {
  var dialog = document.getElementById('seed-dialog');
  if (!dialog || typeof dialog.showModal !== 'function') return;

  var seedForm = document.getElementById('seed-form');
  var setupForm = document.getElementById('setup-form');
  var input = document.getElementById('seed-input');
  var seedError = document.getElementById('seed-error');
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

  function showStep(step) {
    seedForm.hidden = step !== 'seed';
    setupForm.hidden = step !== 'setup';
    seedError.textContent = '';
    setupError.textContent = '';
    if (step === 'seed') { input.focus(); input.select(); } else { accountInput.focus(); }
  }

  function openDialog(step) {
    if (!dialog.open) {
      // Edits left when the dialog was closed are dropped: it opens on the seed in use and the account's saved name.
      input.value = seed;
      accountInput.value = accountInput.defaultValue;
      dialog.showModal();
    }
    showStep(step);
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

  input.addEventListener('input', function () { sanitize(); seedError.textContent = ''; });
  accountInput.addEventListener('input', function () { setupError.textContent = ''; });

  document.getElementById('seed-random').addEventListener('click', function () {
    input.value = randomSeed();
    seedError.textContent = '';
    input.focus();
  });

  document.getElementById('seed-copy').addEventListener('click', function () {
    var btn = this;
    function done(ok) {
      btn.textContent = ok ? 'Copied' : 'Press Ctrl+C';
      setTimeout(function () { btn.textContent = 'Copy'; }, 1500);
    }
    input.select();
    if (navigator.clipboard && navigator.clipboard.writeText) {
      navigator.clipboard.writeText(input.value).then(function () { done(true); }, function () { done(false); });
    } else {
      done(false);
    }
  });

  seedForm.addEventListener('submit', function (e) {
    e.preventDefault();
    sanitize();
    if (!SEED_PATTERN.test(input.value)) {
      seedError.textContent = 'A seed is 8 to 32 lowercase letters and digits.';
      return;
    }
    post('/api/seed', 'seed=' + encodeURIComponent(input.value)).then(function (res) {
      if (!res.ok) return res.text().then(function (t) { seedError.textContent = t.trim() || 'Could not save the seed.'; });
      return res.json().then(function (data) {
        // A seed that replaces another one reloads even when its account is still unnamed: the page shows the old seed's campaign, and every request now runs as
        // the new one. The setup step opens again after the reload (the skip belonged to the old seed).
        if (data.configured || (seed && input.value !== seed)) {
          try { sessionStorage.removeItem('seedSkipped'); } catch (e) {}
          location.reload();
          return;
        }
        seed = input.value;
        hasSeed = true;
        configured = false;
        showStep('setup');
      });
    }, function () { seedError.textContent = 'Could not reach the server.'; });
  });

  setupForm.addEventListener('submit', function (e) {
    e.preventDefault();
    var account = accountInput.value.trim();
    if (!account) { setupError.textContent = 'Name your account.'; return; }
    var body = 'account=' + encodeURIComponent(account);
    post('/api/account', body)
      .then(function (res) {
        if (res.ok) { location.reload(); return; }
        return res.text().then(function (t) { setupError.textContent = t.trim() || 'Could not save the account.'; });
      }, function () { setupError.textContent = 'Could not reach the server.'; });
  });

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
          if (res.ok) return '';
          return res.text().then(function (t) { return t.trim() || 'Could not unlink Discord.'; });
        }, function () { return 'Could not reach the server.'; });
      }
    }).then(function (ok) { if (ok) location.reload(); });
  });

  document.getElementById('seed-cancel').addEventListener('click', close);
  document.getElementById('setup-cancel').addEventListener('click', close);
  document.getElementById('setup-back').addEventListener('click', function () { showStep('seed'); });
  var openSetup = document.getElementById('open-setup');
  if (openSetup) openSetup.addEventListener('click', function () { showStep('setup'); });
  dialog.addEventListener('cancel', function () { if (!hasSeed || !configured) remember(); }); // Esc key

  document.getElementById('seed-btn').addEventListener('click', function () {
    openDialog(hasSeed && !configured ? 'setup' : 'seed');
  });

  if (!skipped() && !dialog.dataset.quiet) { // a page that needs no account (the star map) doesn't ask
    if (!hasSeed) openDialog('seed');
    else if (!configured) openDialog('setup');
  }
})();
