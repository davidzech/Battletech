// The script the MekBay proxy injects into an Aces link's page (internal/mekbayproxy/critbridge.js): it gives MekBay's Alpha Strike crit-roll dialog an APPLY
// button for the critical hits MekBay can't mark, which reports the hit to /__bt/crit (the site takes a unit the hit ends out of its force) and dismisses the
// dialog. Run against a copy of MekBay's markup (critical-hit-roll-dialog.component.ts, the viewer's card cells), with the report endpoint stubbed.
const fs = require('fs');
const path = require('path');
const { test, expect } = require('@playwright/test');

const script = fs.readFileSync(path.join(__dirname, '..', '..', 'internal', 'mekbayproxy', 'critbridge.js'), 'utf8');

// MekBay's page: two cards, each with its crit-roll button, which opens the dialog with a result (window.openCrit(type, mitigation)).
const page_ = `<!doctype html><html><head><meta charset="utf-8"></head><body>
<div class="card-cell" data-unit-id="u-wolf"><button class="crit" id="crit-wolf">Roll critical</button></div>
<div class="card-cell" data-unit-id="u-savior"><button class="crit" id="crit-savior">Roll critical</button></div>
<script>
  var next = { type: 'Unit Destroyed', mitigation: '' };
  window.setNext = function (type, mitigation) { next = { type: type, mitigation: mitigation || '' }; };
  document.addEventListener('click', function (e) {
    if (!e.target.classList.contains('crit')) return;
    var d = document.createElement('div');
    d.className = 'cdk-overlay-pane';
    d.innerHTML = '<div class="content"><h2 dialog-title>CRITICAL HIT ROLL</h2><div dialog-content><div class="result-container"><div class="result-type"></div></div>' +
      (next.mitigation ? '<div class="mitigation-message ' + next.mitigation + '">mitigated</div>' : '') +
      '</div><div dialog-actions>' + (next.mitigation === 'case' ? '<button class="bt-button warning">ADD 1 DAMAGE</button>' : '') +
      '<button class="bt-button" id="dismiss">DISMISS</button></div></div>';
    d.querySelector('#dismiss').addEventListener('click', function () { d.remove(); });
    document.body.appendChild(d);
    // The result shows once the dice have rolled.
    setTimeout(function () { d.querySelector('.result-type').textContent = ' ' + next.type + ' '; }, 50);
  });
</script></body></html>`;

async function open(page, reply) {
  const posts = [];
  await page.route('**/mekbay-fixture/**', (route) => route.fulfill({ contentType: 'text/html', body: page_.replace('<head>', '<head><script>' + script + '</script>') }));
  await page.route('**/__bt/crit', async (route) => {
    posts.push(JSON.parse(route.request().postData()));
    await route.fulfill(reply || { status: 204, body: '' });
  });
  await page.goto('/mekbay-fixture/?operation=op-1');
  return posts;
}

test('APPLY reports a Unit Destroyed for the card it was rolled for, then dismisses', async ({ page }) => {
  const posts = await open(page);
  await page.locator('#crit-wolf').click();
  const dlg = page.locator('.cdk-overlay-pane');
  const apply = dlg.getByRole('button', { name: 'APPLY' });
  await expect(apply).toBeVisible();
  await expect(dlg.locator('[dialog-actions] button')).toHaveText(['APPLY', 'DISMISS']);
  await apply.click();
  await expect(dlg).toHaveCount(0);
  expect(posts).toEqual([{ operation: 'op-1', unit: 'u-wolf', kind: 'unit-destroyed' }]);
});

test('each crit MekBay can’t mark gets APPLY; others, and an Ammo Hit with CASE, don’t', async ({ page }) => {
  await open(page);
  const dlg = page.locator('.cdk-overlay-pane');
  for (const [type, mitigation, shown] of [['Crew Stunned', '', true], ['Crew Killed', '', true], ['Fuel Hit', '', true], ['Ammo Hit', '', true],
    ['Ammo Hit', 'case', false], ['Ammo Hit', 'immune', false], ['Weapon Hit', '', false], ['No Critical Hit', '', false]]) {
    await page.evaluate(([t, m]) => window.setNext(t, m), [type, mitigation]);
    await page.locator('#crit-savior').click();
    await expect(dlg.locator('.result-type')).toHaveText(type);
    await expect(dlg.getByRole('button', { name: 'APPLY' }), `${type} ${mitigation}`).toHaveCount(shown ? 1 : 0);
    await dlg.locator('#dismiss').click();
    await expect(dlg).toHaveCount(0);
  }
});

test('a refused report shows the site’s message and keeps the dialog open', async ({ page }) => {
  await open(page, { status: 409, body: 'This sortie is no longer in progress (it was aborted or completed), so nothing was recorded.' });
  await page.locator('#crit-wolf').click();
  const dlg = page.locator('.cdk-overlay-pane');
  await dlg.getByRole('button', { name: 'APPLY' }).click();
  await expect(dlg.getByRole('alert')).toHaveText(/no longer in progress/);
  await expect(dlg.getByRole('button', { name: 'APPLY' })).toBeEnabled();
});

test('recorded but the card not taken out: APPLIED, the site’s note, the dialog left open to dismiss', async ({ page }) => {
  await open(page, { status: 200, contentType: 'text/plain', body: 'Recorded for the sortie, but its card couldn’t be taken out of the force: remove it by hand.' });
  await page.locator('#crit-wolf').click();
  const dlg = page.locator('.cdk-overlay-pane');
  await dlg.getByRole('button', { name: 'APPLY' }).click();
  await expect(dlg.getByRole('alert')).toHaveText(/remove it by hand/);
  await expect(dlg.getByRole('button', { name: 'APPLIED' })).toBeDisabled();
  await dlg.locator('#dismiss').click();
  await expect(dlg).toHaveCount(0);
});
