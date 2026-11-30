// The Aces pages (aces.js): the New force wizard on /aces/, and on a force's page buying a unit and logging a sortie, whose sheet is worked out as it is
// filled in and charges the warchest, and undoing it.
const { test, expect, newAccount } = require('./helpers');

// Makes a force through the wizard (the Classic start wizard's steps, for Aces): the force, its campaign, difficulty and number of named pilots (three
// here), a step per pilot, then Build your force with a Timber Wolf Prime and a Savior Repair Vehicle.
async function makeForce(page) {
  await newAccount(page, 'Sand Foxes');
  await page.goto('/aces/');
  await page.locator('#aces-new').click();
  const dlg = page.locator('#start-wizard');
  await expect(dlg).toBeVisible();
  await expect(dlg.locator('#wiz-title')).toHaveText('Name your force');
  await dlg.locator('#wiz-force').fill('Desert Rats');
  await dlg.locator('#wiz-campaign').selectOption('scouring_sands');
  // Scouring Sands starts with 2 to 6 named pilots.
  await expect(dlg.locator('#wiz-pilot-count .deploy-count')).toHaveText(['2', '3', '4', '5', '6']);
  await dlg.getByRole('button', { name: '3 named pilots' }).click();
  // The rulebook's five difficulty levels, Standard chosen to begin with and Rookie above it.
  await expect(dlg.locator('#wiz-pv-level option')).toHaveText(['Rookie (120%)', 'Standard (100%)', 'Veteran (90%)', 'Elite (80%)', 'Legendary (70%)']);
  await expect(dlg.locator('#wiz-pv-level')).toHaveValue('standard');
  await expect(dlg.locator('#wiz-sp-level')).toHaveValue('standard');
  await dlg.locator('#wiz-pv-level').selectOption('rookie');
  await expect(dlg.locator('.aces-start-summary')).toContainText('480 PV of units');
  // The two difficulty modifiers are chosen apart: Player Force PV % sets the starting PV, SP Earned % doesn't.
  await dlg.locator('#wiz-pv-level').selectOption('veteran');
  await expect(dlg.locator('.aces-start-summary')).toContainText('360 PV of units');
  await dlg.locator('#wiz-sp-level').selectOption('elite');
  await expect(dlg.locator('.aces-start-summary')).toContainText('360 PV of units');
  await dlg.locator('#wiz-pv-level').selectOption('standard');
  await dlg.locator('#wiz-sp-level').selectOption('standard');
  await expect(dlg.locator('.aces-start-summary')).toContainText('400 PV of units');
  await expect(dlg.locator('#wiz-count')).toHaveText('Step 1 of 5');
  await dlg.locator('#wiz-next').click();
  // A step per pilot: callsign, type, and their 150 starting SP allocated over the pilot card's single Skill, Edge tokens and Edge abilities.
  for (const [name, type] of [['Steve', 'BM'], ['Mario', 'CV'], ['Pepper', 'BM']]) {
    await expect(dlg.locator('#wiz-title')).toContainText('Named pilot');
    await expect(dlg.locator('.stat-box')).toHaveCount(3);
    await expect(dlg.locator('#wiz-next')).toBeDisabled();
    await dlg.locator('#wiz-name').fill(name);
    await dlg.locator('#wiz-type').selectOption(type);
    await expect(dlg.locator('#wiz-hint')).toContainText('Allocate all 150 SP');
    if (name === 'Mario') {
      // 90 on Edge tokens (Edge 2) and 60 on Edge abilities, which buys one to choose.
      await dlg.getByRole('spinbutton', { name: 'Edge tokens' }).fill('90');
      await dlg.getByRole('spinbutton', { name: 'Edge abilities' }).fill('60');
      await expect(dlg.locator('#wiz-hint')).toContainText('Edge ability');
      // As in the Classic wizard: a combo box per ability the level pays for, with the chosen ability's card under it.
      await dlg.getByRole('combobox', { name: 'Edge ability' }).selectOption('nimble');
      await expect(dlg.locator('.skill-card .skill-name')).toHaveText('Nimble');
      await expect(dlg.locator('.skill-card')).toContainText('still to be written up');
    } else {
      await dlg.getByRole('spinbutton', { name: 'Skill' }).fill('150');
    }
    await dlg.locator('#wiz-next').click();
  }
  // Build your force: the ground search finds vehicles too, each shown with its PV.
  await expect(dlg.locator('#wiz-title')).toHaveText('Build your force');
  const search = dlg.locator('#wiz-units-search');
  // Many results scroll with the Deploy wizard's cue under them: "▾ N more" while some are hidden below.
  await search.fill('timber wolf');
  await expect(dlg.locator('.scroll-more')).toHaveText(/^\u25BE \d+ more$/);
  await search.fill('timber wolf prime');
  await expect(dlg.locator('#wiz-units-results .mech-row').first()).toContainText('Prime'); // the narrower search's results, not the last ones
  await dlg.locator('#wiz-units-results .mech-row', { hasText: 'Timber Wolf' }).first().locator('.mr-pick').click();
  await search.fill('savior repair');
  // Scouring Sands starts with at least 8 units: seven Saviors (each click adds another) make eight.
  for (let i = 0; i < 6; i++) await dlg.locator('#wiz-units-results .mech-row', { hasText: 'Savior' }).first().locator('.mr-pick').click();
  await expect(dlg.locator('.hc-summary')).toContainText('7 units (at least 8)');
  await expect(dlg.locator('#wiz-next')).toBeDisabled();
  await expect(dlg.locator('#wiz-next')).toHaveAttribute('title', /at least 8 units/); // the summary above marks it; the button says why
  await dlg.locator('#wiz-units-results .mech-row', { hasText: 'Savior' }).first().locator('.mr-pick').click();
  await expect(dlg.locator('.purchase-staged .mech-row')).toHaveCount(8);
  await expect(dlg.locator('.purchase-staged .mr-chip', { hasText: 'PV: 54' })).toHaveCount(1);
  await expect(dlg.locator('.hc-summary')).toContainText('89 of 400 PV');
  await dlg.locator('#wiz-next').click();
  await expect(page).toHaveURL(/\/aces\/forces\/[^/]+\/$/);
  await expect(page.locator('#aces-force-name')).toHaveText('Desert Rats');
}

test('creates a force through the wizard', async ({ page }) => {
  await makeForce(page);
  await expect(page.locator('#aces-warchest')).toContainText('400 SP');
  await expect(page.locator('#aces-total-pv')).toContainText('89');
  await expect(page.locator('#aces-roster .mech-row')).toHaveCount(8);
  const cards = page.locator('#aces-pilots .pilot');
  await expect(cards).toHaveCount(3);
  await expect(cards.first()).toContainText('Steve');
  await expect(page.locator('.aces-co')).toHaveCount(0); // a commander is chosen for each sortie, not kept on the force
  await expect(cards.nth(1)).toContainText('Combat Vehicle');
  // The forces list shows it.
  await page.goto('/aces/');
  await expect(page.locator('.aces-card', { hasText: 'Desert Rats' })).toContainText('Scouring Sands');
});

// Purchase New Units, under the roster: the Classic Manage page's dialog (warchest in its head, Your cart, Total cost, Buy for N SP), each unit at PV x 40.
test('shows a unit as Alpha Strike: its size, its MekBay card and its AS card', async ({ page }) => {
  await makeForce(page);
  const wolf = page.locator('#aces-roster .mech-row', { hasText: 'Timber Wolf' });
  // A size, not a tonnage, and the target movement modifier.
  await expect(wolf.locator('.mr-size')).toHaveText('SZ: 3');
  await expect(wolf.locator('.mr-tmm')).toHaveText('TMM: 2');
  // The link opens MekBay in Alpha Strike, on the unit's card.
  await expect(wolf.locator('a[href*="mekbay.com"]')).toHaveAttribute('href', 'https://mekbay.com/?gs=as&shareUnit=BMMadCat_Prime&tab=Card');
  // Hovered, its Alpha Strike card.
  await wolf.scrollIntoViewIfNeeded(); // first: a scroll closes the card
  await page.waitForTimeout(200);
  await wolf.locator('.mr-chips').hover();
  const card = page.locator('#pill-tip .as-card');
  await expect(card).toBeVisible();
  await expect(card.locator('.tip-bv')).toHaveText('PV: 54');
  await expect(card.locator('.as-stats').first()).toContainText('TMM2');
  await expect(card.locator('.as-range b')).toHaveText(['5', '5', '4']);
  await expect(card.locator('.as-pips.armor .as-pip')).toHaveCount(8);
  await expect(card.locator('.as-pips.structure .as-pip')).toHaveCount(4);
  await expect(card.locator('.as-special .mr-chip')).toHaveText(['CASE', 'IF2', 'LRM1/1/2', 'OMNI']); // each special a chip
  await page.mouse.move(0, 0);
});

test('sells a unit for half its purchase price', async ({ page }) => {
  await makeForce(page);
  const savior = page.locator('#aces-roster .mech-row', { hasText: 'Savior' }).first();
  // Selling replaced the Lost and Remove buttons.
  await expect(page.locator('#aces-roster').getByRole('button', { name: 'Lost' })).toHaveCount(0);
  await expect(page.locator('#aces-roster').getByRole('button', { name: 'Remove' })).toHaveCount(0);
  const saviors = await page.locator('#aces-roster .mech-row', { hasText: 'Savior' }).count();
  // A Savior (5 PV) cost 200 SP and sells for 100.
  await savior.getByRole('button', { name: 'Sell' }).click();
  const dlg = page.locator('dialog.confirm-dialog');
  await expect(dlg.locator('#confirm-title')).toHaveText('Sell Savior Repair Vehicle?');
  await expect(dlg).toContainText('5 PV \u00d7 40 \u00b7 200 SP');
  await expect(dlg).toContainText('Warchest 400 \u2192 500 SP.');
  await dlg.getByRole('button', { name: 'Sell for 100 SP' }).click();
  await expect(dlg).toBeHidden();
  await expect(page.locator('#aces-roster .mech-row', { hasText: 'Savior' })).toHaveCount(saviors - 1);
  await expect(page.locator('.aces-stat', { hasText: 'Warchest' })).toContainText('500 SP');
});

test('buys a unit for its PV times 40', async ({ page }) => {
  await makeForce(page);
  await page.locator('#aces-buy').click();
  const dlg = page.locator('dialog.aces-purchase');
  await expect(dlg.locator('#aces-purchase-title')).toHaveText('Purchase new units');
  await expect(dlg.locator('.purchase-warchest')).toHaveText('Warchest: 400 SP');
  await expect(dlg.locator('.purchase-empty')).toHaveText('Your cart is empty. Click a unit above to add it.');
  await expect(dlg.locator('#aces-buy-confirm')).toHaveText('Buy');
  // A Fire Moth A (20 PV, 800 SP) is more than the 400 SP warchest holds.
  await dlg.locator('#aces-buy-search').fill('fire moth a');
  await dlg.locator('#aces-buy-results .mech-row', { hasText: 'Fire Moth' }).first().locator('.mr-pick').click();
  await expect(dlg.locator('.repair-cost')).toHaveText('Total cost: 800 SP');
  await expect(dlg.locator('.repair-cost')).toHaveClass(/short/);
  await expect(dlg.locator('#aces-buy-confirm')).toBeDisabled();
  await dlg.locator('.purchase-staged').getByRole('button', { name: /Remove/ }).click();
  // Two Saviors (5 PV each): a result clicked again adds another.
  await dlg.locator('#aces-buy-search').fill('savior repair');
  const savior = dlg.locator('#aces-buy-results .mech-row', { hasText: 'Savior' }).first();
  await savior.locator('.mr-pick').click();
  await savior.locator('.mr-pick').click();
  await expect(dlg.locator('.purchase-staged-head')).toHaveText('Your cart (2)');
  await expect(dlg.locator('#aces-buy-results .mech-row', { hasText: 'Savior' }).first()).toContainText('2 in cart');
  await expect(dlg.locator('#aces-buy-confirm')).toHaveText('Buy for 400 SP');
  await dlg.locator('#aces-buy-confirm').click();
  await expect(dlg).toBeHidden();
  await expect(page.locator('#aces-roster .mech-row')).toHaveCount(10);
  await expect(page.locator('#aces-warchest')).toContainText('0 SP');
});

// A logged sortie (the endpoint the sortie's completion posts to) is a line of the campaign log: its sheet, line by line, and Undo puts everything back.
test('shows a logged sortie in the campaign log, its sheet, and undoes it', async ({ page }) => {
  await makeForce(page);
  const force = page.url().match(/\/aces\/forces\/([^/]+)\//)[1];
  const cards = await (await page.request.post('/api/aces/force/settings', { data: { force: force, name: 'Desert Rats', pvLevel: 'standard', spLevel: 'standard' } })).json();
  const steve = cards.pilots.find((p) => p.name === 'Steve').id;
  const wolf = cards.units.find((u) => u.unit === 'BMMadCat_Prime').id;
  // Sortie 1: 900 + 450, the Timber Wolf (size 3) with armor damage, one rearm; Steve earns 100 and is MVP (+20).
  const res = await page.request.post('/api/aces/sorties', { data: { force: force, playedOn: '2025-12-22', number: 1, name: 'Meeting the Locals', win: true,
    primary: 900, other: 450, rearm: 1, damage: { [wolf]: 'armor' }, awards: [{ pilot: steve, sp: 100, played: true, mvp: true }] } });
  expect(res.ok()).toBeTruthy();
  await page.reload();
  await expect(page.locator('#aces-log-sortie')).toHaveCount(0); // a sortie is launched, not logged by hand
  await expect(page.locator('#aces-warchest')).toContainText('1,550 SP'); // 400 + (1,350 - 80) - 120
  const row = page.locator('.aces-log-table tbody tr').nth(1);
  await expect(row).toContainText('Meeting the Locals');
  await expect(row).toContainText('1,270');
  await row.getByRole('button', { name: 'Sheet' }).click();
  const sheet = page.getByRole('dialog', { name: /Sortie 001: Meeting the Locals/ });
  await expect(sheet).toContainText('Total expenses');
  await expect(sheet).toContainText('80 SP');
  await sheet.getByRole('button', { name: 'Close' }).click();
  // Steve's card (the Classic pilot card): 270 SP earned, 120 of it to allocate with Manage SP.
  const steveCard = page.locator('#aces-pilots .pilot').first();
  await expect(steveCard.locator('.pilot-stat').first()).toHaveText('SP earned 270');
  await expect(steveCard.locator('.pilot-stat.unalloc')).toHaveCount(0); // on the button, not a line of its own
  await steveCard.getByRole('button', { name: 'Manage SP (120)' }).click();
  const sp = page.locator('dialog.aces-manage-sp');
  await sp.getByRole('spinbutton', { name: 'Edge tokens' }).fill('120');
  await expect(sp.locator('.alloc-remaining')).toHaveText('0 of 120 SP left to allocate');
  await sp.getByRole('button', { name: 'Allocate' }).click();
  await expect(sp).toBeHidden();
  await expect(steveCard.getByRole('button', { name: 'Manage SP', exact: true })).toBeVisible();
  await expect(steveCard.locator('.stat-box').nth(1)).toContainText('3');
  // Undo puts everything back.
  await row.getByRole('button', { name: 'Undo' }).click();
  await page.getByRole('dialog', { name: /Undo sortie 001/ }).getByRole('button', { name: 'Undo sortie' }).click();
  await expect(page.locator('.aces-log-table tbody tr')).toHaveCount(1);
  await expect(page.locator('#aces-warchest')).toContainText('400 SP');
});

test('deletes a force from its Danger zone, after two confirmations', async ({ page }) => {
  await makeForce(page);
  await page.locator('#danger-zone summary').click();
  await page.locator('#delete-open').click();
  await expect(page.locator('#delete-title')).toHaveText('Delete Desert Rats?');
  await page.locator('#delete-confirm').click();
  await page.getByRole('dialog', { name: 'Are you sure?' }).getByRole('button', { name: 'Yes, delete it' }).click();
  await expect(page).toHaveURL(/\/aces\/$/);
  await expect(page.locator('#aces-empty')).toBeVisible();
});

// A reload brings the New force wizard back where it was (#new=... in the URL): the step, the force, its pilots and the units picked.
test('the New force wizard survives a reload', async ({ page }) => {
  await newAccount(page, 'Sand Foxes');
  await page.goto('/aces/');
  await page.locator('#aces-new').click();
  const dlg = page.locator('#start-wizard');
  await dlg.locator('#wiz-force').fill('Desert Rats');
  await dlg.locator('#wiz-sp-level').selectOption('veteran');
  await dlg.getByRole('button', { name: '3 named pilots' }).click();
  await dlg.locator('#wiz-next').click();
  await dlg.locator('#wiz-name').fill('Steve');
  await dlg.getByRole('spinbutton', { name: 'Skill' }).fill('150');
  await dlg.locator('#wiz-next').click();
  await dlg.locator('#wiz-name').fill('Mario');
  await dlg.locator('#wiz-type').selectOption('CV');
  await dlg.getByRole('spinbutton', { name: 'Edge abilities' }).fill('150');
  await dlg.getByRole('combobox', { name: 'Edge ability' }).selectOption('nimble');
  await dlg.locator('#wiz-next').click();
  await dlg.locator('#wiz-name').fill('Pepper');
  await dlg.getByRole('spinbutton', { name: 'Skill' }).fill('150');
  await dlg.locator('#wiz-next').click();
  await dlg.locator('#wiz-units-search').fill('savior repair');
  for (let i = 0; i < 3; i++) await dlg.locator('#wiz-units-results .mech-row', { hasText: 'Savior' }).first().locator('.mr-pick').click();
  await expect(page).toHaveURL(/#new=/);

  await page.reload();
  await expect(dlg).toBeVisible();
  await expect(dlg.locator('#wiz-title')).toHaveText('Build your force');
  await expect(dlg.locator('#wiz-count')).toHaveText('Step 5 of 5');
  await expect(dlg.locator('.purchase-staged .mech-row')).toHaveCount(3);
  await expect(dlg.locator('#wiz-units-search')).toHaveValue('savior repair');
  // Back through the pilots: each as it was left.
  await dlg.locator('#wiz-back').click();
  await expect(dlg.locator('#wiz-name')).toHaveValue('Pepper');
  await dlg.locator('#wiz-back').click();
  await expect(dlg.locator('#wiz-name')).toHaveValue('Mario');
  await expect(dlg.locator('#wiz-type')).toHaveValue('CV');
  await expect(dlg.getByRole('combobox', { name: 'Edge ability' })).toHaveValue('nimble');
  await dlg.locator('#wiz-back').click();
  await dlg.locator('#wiz-back').click();
  await expect(dlg.locator('#wiz-force')).toHaveValue('Desert Rats');
  await expect(dlg.locator('#wiz-sp-level')).toHaveValue('veteran');
  await expect(dlg.getByRole('button', { name: '3 named pilots' })).toHaveAttribute('aria-pressed', 'true');
  // Closing the wizard takes it out of the URL.
  await dlg.locator('#wiz-cancel').click();
  await expect(page).not.toHaveURL(/#new=/);
});

// Launch a sortie: the Classic Deploy wizard for an Aces force. Its first page takes the sortie (number, name, the book's PV, which the Player Force PV %
// scales into the limit); a named pilot only takes a unit of their type; the Commander step picks who commands this sortie; Launch sortie opens the MekBay
// link, and the force page says the sortie is in progress until it is aborted (or logged).
test('launches a sortie with pilots of the right type and a commander', async ({ page }) => {
  await newAccount(page, 'Sand Foxes');
  const units = ['BMMadCat_Prime'].concat(Array(7).fill('SVSaviorRepairVehicle'));
  const r = await page.request.post('/api/aces/force', { data: { name: 'Desert Rats', campaign: 'scouring_sands', pvLevel: 'veteran', spLevel: 'standard',
    pilots: [{ callsign: 'Steve', type: 'BM', sp: { skill: 150 } }, { callsign: 'Mario', type: 'CV', sp: { skill: 150 } }], units: units } });
  const { url } = await r.json();
  await page.goto(url);
  await page.locator('#aces-launch').click();
  const dlg = page.locator('#deploy-dialog');
  await expect(dlg.locator('#deploy-title')).toHaveText('Launch a sortie');
  // The first page is the sortie's: the players, its number and name, and the PV the book allows, which the force's 90% makes the limit. No units yet.
  await expect(dlg.locator('#deploy-players-pick .deploy-count')).toHaveText(['1', '2', '3', '4']);
  await expect(dlg.locator('#deploy-list')).toBeHidden();
  await expect(dlg.locator('#deploy-pilots')).toBeHidden();
  await expect(dlg.locator('#deploy-count')).toHaveText('Step 1 of 3');
  await expect(dlg.locator('#deploy-next')).toBeDisabled();
  await expect(dlg.locator('#deploy-sortie-number')).toHaveAttribute('placeholder', 'e.g. 004');
  // At most three digits, and nothing but digits.
  await dlg.locator('#deploy-sortie-number').pressSequentially('12e-34');
  await expect(dlg.locator('#deploy-sortie-number')).toHaveValue('123');
  await dlg.locator('#deploy-sortie-number').fill('');
  await dlg.locator('#deploy-sortie-number').fill('4');
  await dlg.locator('#deploy-sortie-name').fill('Tunnel Raid');
  await expect(dlg.locator('#deploy-sortie-number')).toHaveValue('004'); // the book's three digits, once the box is left
  await expect(dlg.locator('#deploy-sortie-number')).toHaveAttribute('type', 'number'); // a number box, with its arrows
  await dlg.locator('#deploy-sortie-number').focus();
  await page.keyboard.press('ArrowUp'); // a step keeps the padding
  await expect(dlg.locator('#deploy-sortie-number')).toHaveValue('005');
  await page.keyboard.press('ArrowDown');
  await dlg.locator('#deploy-sortie-name').focus();
  await expect(dlg.locator('#deploy-sortie-number')).toHaveValue('004');
  await expect(dlg.locator('#deploy-next')).toBeDisabled(); // still the book's PV to come
  await dlg.locator('#deploy-sortie-pv').fill('300');
  await expect(dlg.locator('.deploy-sortie-limit')).toContainText('270 PV');
  await dlg.locator('#deploy-next').click();
  // Then the units and the pilots.
  await expect(dlg.locator('#deploy-sortie')).toBeHidden();
  await expect(dlg.locator('#deploy-meter')).toContainText('/ 270 PV');
  const rows = dlg.locator('#deploy-list .deploy-unit');
  await rows.filter({ hasText: 'Timber Wolf' }).locator('input[type=checkbox]').check();
  // Held or dragged, a pilot greys out the units they can't take: Mario flies vehicles, so the Timber Wolf, not the Saviors.
  const marioChip = dlg.locator('#deploy-pilots-list .deploy-pilot', { hasText: 'Mario' });
  await marioChip.click();
  await expect(rows.filter({ hasText: 'Timber Wolf' })).toHaveClass(/incompatible/);
  await expect(rows.filter({ hasText: 'Savior' }).first()).not.toHaveClass(/incompatible/);
  await marioChip.click(); // put back down
  await expect(rows.filter({ hasText: 'Timber Wolf' })).not.toHaveClass(/incompatible/);
  // Dragged over "▾ N more", the list scrolls down under it.
  const list = dlg.locator('#deploy-list');
  const more = dlg.locator('#deploy-more');
  await expect(more).toBeVisible();
  const dt = await page.evaluateHandle(() => new DataTransfer());
  await marioChip.dispatchEvent('dragstart', { dataTransfer: dt });
  await expect(rows.filter({ hasText: 'Timber Wolf' })).toHaveClass(/incompatible/);
  const before = await list.evaluate((l) => l.scrollTop);
  await more.dispatchEvent('dragover', { dataTransfer: dt });
  await expect.poll(() => list.evaluate((l) => l.scrollTop)).toBeGreaterThan(before);
  await more.dispatchEvent('dragleave', { dataTransfer: dt });
  await marioChip.dispatchEvent('dragend', { dataTransfer: dt });
  await expect(rows.filter({ hasText: 'Timber Wolf' })).not.toHaveClass(/incompatible/);
  await list.evaluate((l) => { l.scrollTop = 0; });
  // Mario won't take the Timber Wolf.
  await marioChip.click();
  await rows.filter({ hasText: 'Timber Wolf' }).locator('.deploy-slot').click();
  await expect(dlg.locator('#deploy-error')).toContainText('Combat Vehicle pilot');
  await expect(rows.filter({ hasText: 'Timber Wolf' }).locator('.deploy-slot')).not.toContainText('Mario');
  // Steve takes the Timber Wolf, Mario a Savior.
  await dlg.locator('#deploy-pilots-list .deploy-pilot', { hasText: 'Steve' }).dragTo(rows.filter({ hasText: 'Timber Wolf' }).locator('.deploy-slot'));
  const savior = rows.filter({ hasText: 'Savior' }).first();
  await savior.locator('input[type=checkbox]').check();
  await dlg.locator('#deploy-pilots-list .deploy-pilot', { hasText: 'Mario' }).dragTo(savior.locator('.deploy-slot'));
  await expect(savior.locator('.deploy-slot')).toContainText('Mario');
  await dlg.locator('#deploy-next').click();
  // Two named pilots: who commands this sortie.
  await expect(dlg.locator('#deploy-step')).toHaveText('Choose your commander');
  await dlg.locator('.commander-pick', { hasText: 'Mario' }).click();
  await dlg.locator('#deploy-next').click();
  await expect(dlg.locator('#deploy-step')).toHaveText('Review your plan');
  await expect(dlg.locator('.deploy-review-player h3')).toContainText('2 units · 59 PV');
  // The force total against the sortie's limit, with its bar, as on the Classic review.
  await expect(dlg.locator('.deploy-review-total')).toContainText('/ 270 PV');
  await expect(dlg.locator('.deploy-review-total .bv-bar')).toBeVisible();
  // OMNI units can be reconfigured for the sortie, as Classic omnimechs can: the dialog counts PV and prices it as the rulebook does (to a configuration of
  // equal or lower PV, its size x5: the Timber Wolf's 3 x 5 = 15 SP), staged on the review and paid when the sortie launches.
  await dlg.locator('.deploy-review-player .mech-row', { hasText: 'Timber Wolf' }).getByRole('button', { name: 'Reconfigure' }).click();
  const swap = page.locator('#swap-dialog');
  await expect(swap.locator('#swap-select option').first()).toContainText('54 PV');
  const cheaper = await swap.locator('#swap-select option.swap-down:not([value=""]), #swap-select option.swap-same:not([value=""])').first().getAttribute('value');
  await swap.locator('#swap-select').selectOption(cheaper);
  await expect(swap.locator('#swap-breakdown')).toContainText('SZ 3 \u00b7 15 SP');
  await expect(swap.locator('#swap-cost')).toContainText('Warchest 400 \u2192 385 SP.');
  await swap.getByRole('button', { name: 'Choose' }).click();
  await expect(swap).toBeHidden();
  await expect(dlg.locator('.deploy-review-player .mech-row', { hasText: 'Timber Wolf' })).toContainText('Prime \u2192');
  await expect(dlg.locator('.deploy-drop-cost')).toContainText('Reconfiguration: Cost 15 SP.');
  await expect(dlg.locator('#deploy-go')).toHaveText('Launch sortie');
  await dlg.locator('#deploy-go').click();
  await expect(dlg.locator('#deploy-title')).toHaveText('Operation in progress');
  await expect(dlg.locator('.battle-link-url')).toContainText('mekbay-');
  // Closing it, the force page says the sortie is in progress; Launch is gone until it is logged or aborted.
  await dlg.locator('#deploy-cancel').click();
  await expect(page.locator('#aces-sortie-live')).toContainText('Sortie 004: Tunnel Raid is in progress');
  await expect(page.locator('#aces-launch')).toHaveCount(0);
  // The reconfiguration was paid for and made on the roster at launch.
  await expect(page.locator('.aces-stat', { hasText: 'Warchest' })).toContainText('385 SP');
  await expect(page.locator('#aces-roster .mech-row', { hasText: 'Timber Wolf' })).not.toContainText('Prime');
  // View sortie opens its link again; Abort sortie (under More options) gives it up.
  await page.locator('#aces-sortie-live').getByRole('button', { name: 'View sortie' }).click();
  await expect(dlg.locator('.battle-link-url')).toContainText('mekbay-');
  await dlg.locator('#op-abort summary').click();
  await dlg.locator('#abort-open').click();
  await page.getByRole('dialog', { name: 'Abort the sortie?' }).getByRole('button', { name: 'Abort sortie' }).click();
  await expect(page.locator('#aces-launch')).toBeVisible();
  await expect(page.locator('#aces-sortie-live')).toHaveCount(0);
});

test('removes a named pilot from their More menu, its only item, and shows their status', async ({ page }) => {
  await makeForce(page);
  const pilots = page.locator('.pilot-list li.pilot');
  const count = await pilots.count();
  const mario = pilots.filter({ hasText: 'Mario' });
  // Wounds are the rules', shown, never set: a Status box.
  await expect(mario.locator('.pilot-status')).toContainText('Healthy');
  await mario.locator('details.more summary').click();
  await expect(mario.locator('.more-menu button')).toHaveText(['Remove pilot']);
  await mario.getByRole('button', { name: 'Remove pilot' }).click();
  const dlg = page.locator('dialog.confirm-dialog');
  await expect(dlg.locator('#confirm-title')).toHaveText('Remove Mario?');
  await dlg.getByRole('button', { name: 'Remove pilot' }).click();
  await expect(pilots).toHaveCount(count - 1);
  await expect(page.locator('.pilot-list')).not.toContainText('Mario');
  await expect(page.locator('#aces-memorial')).toHaveCount(0); // fired, not fallen
});

test('lists the force history and rolls back to its creation', async ({ page }) => {
  await makeForce(page);
  const warchest = page.locator('.aces-stat', { hasText: 'Warchest' });
  const before = await warchest.textContent();
  // Sell a Savior: a line in the history, with what it paid.
  await page.locator('#aces-roster .mech-row', { hasText: 'Savior' }).first().getByRole('button', { name: 'Sell' }).click();
  await page.locator('dialog.confirm-dialog').getByRole('button', { name: /Sell for/ }).click();
  await expect(warchest).not.toHaveText(before);
  await page.locator('#history-open').click();
  const dlg = page.locator('#history-dialog');
  await expect(dlg.locator('#history-title')).toHaveText('Force history');
  await expect(dlg.locator('.history-entry').first()).toContainText('Sold Savior Repair Vehicle.');
  await expect(dlg.locator('.history-entry').first().locator('.history-sp')).toHaveText('+100 SP');
  // Filters by kind.
  await dlg.locator('.history-filter', { hasText: 'Units' }).click();
  await expect(dlg.locator('.history-entry:visible')).toHaveCount(1);
  await dlg.locator('.history-filter', { hasText: 'All' }).click();
  // The creation is a rollback point: two confirmations, and the sale never happened.
  const created = dlg.locator('.history-entry', { hasText: 'Created' });
  await created.getByRole('button', { name: 'Roll back' }).click();
  await page.getByRole('dialog', { name: 'Roll back the force?' }).getByRole('button', { name: 'Roll back' }).click();
  await page.getByRole('dialog', { name: 'Are you sure?' }).getByRole('button', { name: 'Yes, roll back' }).click();
  await expect(dlg).toHaveCount(0);
  await expect(warchest).toHaveText(before);
  // The Danger zone's Rollback shows only the rollback points; the history now says a rollback happened.
  await page.locator('#danger-zone summary').click();
  await page.locator('#rollback-open').click();
  await expect(page.locator('#history-title')).toHaveText('Rollback points');
  await expect(page.locator('#history-dialog .history-entry:visible')).toHaveCount(1);
  await page.locator('#history-dialog').getByRole('button', { name: 'Close' }).click();
  await page.locator('#history-open').click();
  await expect(page.locator('#history-dialog .history-entry').first()).toContainText('Rolled back to “Force created”.');
});

test('recruits a named pilot, allocating all 150 starting SP first', async ({ page }) => {
  await makeForce(page);
  const pilots = page.locator('.pilot-list li.pilot');
  const count = await pilots.count();
  await page.getByRole('button', { name: 'Recruit New Pilot' }).click();
  const dlg = page.locator('dialog.aces-recruit');
  await expect(dlg.locator('h2')).toHaveText('Recruit a named pilot');
  await dlg.locator('#aces-add-callsign').fill('Sorrel');
  await dlg.getByRole('button', { name: 'Next' }).click();
  // The allocation page: Recruit pilot waits until every point is allocated.
  await expect(dlg.locator('h2')).toHaveText('Allocate Sorrel’s starting SP');
  const go = dlg.getByRole('button', { name: 'Recruit pilot' });
  await expect(go).toBeDisabled();
  await dlg.getByRole('spinbutton', { name: 'Skill' }).fill('100');
  await expect(dlg.locator('.alloc-remaining')).toHaveText('50 SP left to allocate');
  await expect(go).toBeDisabled();
  await dlg.getByRole('spinbutton', { name: 'Edge tokens' }).fill('50');
  await expect(dlg.locator('.alloc-remaining')).toHaveText('0 SP left to allocate');
  await expect(go).toBeEnabled();
  await go.click();
  await expect(dlg.locator('.form-error')).toHaveText('');
  await expect(dlg).toHaveCount(0);
  await expect(pilots).toHaveCount(count + 1);
  const sorrel = pilots.filter({ hasText: 'Sorrel' });
  await expect(sorrel.getByRole('button', { name: 'Manage SP', exact: true })).toBeVisible(); // nothing left to allocate
});
