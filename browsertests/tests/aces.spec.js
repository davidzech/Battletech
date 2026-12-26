// The Aces pages (aces.js): the New force wizard on /aces/, and on a force's page buying a unit and logging a sortie, whose sheet is worked out as it is
// filled in and charges the warchest, and undoing it.
const { test, expect, newAccount } = require('./helpers');

// Makes a force through the wizard (the Classic start wizard's steps, for Aces): the force, its campaign, difficulty and number of named pilots (three
// here), a step per pilot, then Build your force with a Timber Wolf Prime and a Savior Repair Vehicle.
async function makeForce(page) {
  await newAccount(page, 'Sand Foxes');
  await page.goto('/aces/custom/');
  await page.locator('#aces-new').click();
  const dlg = page.locator('#start-wizard');
  await expect(dlg).toBeVisible();
  await expect(dlg.locator('#wiz-title')).toHaveText('Name your force');
  await dlg.getByRole('button', { name: 'Random name' }).click();
  await expect(dlg.locator('#wiz-force')).not.toHaveValue('');
  await dlg.locator('#wiz-force').fill('Desert Rats');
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
      // The Aces card's own rule (not Hot Spots'), and a combat vehicle pilot isn't offered a 'Mech-only card.
      await expect(dlg.locator('.skill-card')).toContainText('If your printed TMM is 3 or more, this ability costs 2 Edge.');
      await expect(dlg.getByRole('combobox', { name: 'Edge ability' }).locator('option', { hasText: 'Coolant Flush' })).toHaveCount(0);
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
  // A unit that would take the force over 400 PV is greyed: five more Timber Wolves (359 PV) leave no room for a sixth.
  await search.fill('timber wolf prime');
  const wolf = dlg.locator('#wiz-units-results .mech-row', { hasText: 'Timber Wolf' }).first();
  for (let i = 0; i < 5; i++) await wolf.locator('.mr-pick').click();
  await expect(dlg.locator('.hc-summary')).toContainText('359 of 400 PV');
  await expect(wolf).toHaveClass(/too-dear/);
  await expect(wolf.locator('.mr-pick')).toBeDisabled();
  for (let i = 0; i < 5; i++) await wolf.click({ button: 'right' });
  await expect(dlg.locator('.hc-summary')).toContainText('89 of 400 PV');
  await expect(dlg.locator('.hc-summary')).toContainText('12,840 SP warchest'); // 400 + 311 PV unspent x 40
  await expect(wolf).not.toHaveClass(/too-dear/);
  await dlg.locator('#wiz-next').click();
  await expect(page).toHaveURL(/\/aces\/custom\/[^/]+\/$/);
  await expect(page.locator('#aces-force-name')).toHaveText('Desert Rats');
}

test('creates a force through the wizard', async ({ page }) => {
  await makeForce(page);
  await expect(page.locator('#aces-warchest')).toContainText('12,840 SP');
  await expect(page.locator('#aces-total-pv')).toContainText('89');
  await expect(page.locator('#aces-roster .mech-row')).toHaveCount(8);
  const cards = page.locator('#aces-pilots .pilot');
  await expect(cards).toHaveCount(3);
  await expect(cards.first()).toContainText('Steve');
  await expect(page.locator('.aces-co')).toHaveCount(0); // a commander is chosen for each sortie, not kept on the force
  await expect(cards.nth(1)).toContainText('Combat Vehicle');
  // The forces list shows it: its numbers as stat boxes, the warchest first, and its difficulty tags, Standard too.
  await page.goto('/aces/custom/');
  const card = page.locator('.aces-card', { hasText: 'Desert Rats' });
  await expect(card.locator('.aces-card-stat .aces-stat-label')).toHaveText(['Warchest', 'Sorties', 'Units', 'Pilots']);
  await expect(card.locator('.aces-card-stat.warchest b')).toHaveText('12,840 SP');
  await expect(card.locator('.aces-card-tag')).toHaveText(['PV Standard 100%', 'SP Standard 100%']);
  await expect(page.locator('h1')).toHaveText('Custom'); // the campaign's own list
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
  await expect(dlg).toContainText('Warchest 12,840 \u2192 12,940 SP.');
  await dlg.getByRole('button', { name: 'Sell for 100 SP' }).click();
  await expect(dlg).toBeHidden();
  await expect(page.locator('#aces-roster .mech-row', { hasText: 'Savior' })).toHaveCount(saviors - 1);
  await expect(page.locator('.aces-stat', { hasText: 'Warchest' })).toContainText('12,940 SP');
});

test('buys a unit for its PV times 40', async ({ page }) => {
  await makeForce(page);
  await page.locator('#aces-buy').click();
  const dlg = page.locator('dialog.aces-purchase');
  await expect(dlg.locator('#aces-purchase-title')).toHaveText('Purchase new units');
  await expect(dlg.locator('.purchase-warchest')).toHaveText('Warchest: 12,840 SP');
  await expect(dlg.locator('.purchase-empty')).toHaveText('Your cart is empty. Click a unit above to add it.');
  await expect(dlg.locator('#aces-buy-confirm')).toHaveText('Buy');
  // Seventeen Fire Moth As (20 PV, 800 SP each) are more than the 12,840 SP warchest holds.
  await dlg.locator('#aces-buy-search').fill('fire moth a');
  for (let i = 0; i < 17; i++) await dlg.locator('#aces-buy-results .mech-row', { hasText: 'Fire Moth' }).first().locator('.mr-pick').click();
  await expect(dlg.locator('.repair-cost')).toHaveText('Total cost: 13,600 SP');
  await expect(dlg.locator('.repair-cost')).toHaveClass(/short/);
  await expect(dlg.locator('#aces-buy-confirm')).toBeDisabled();
  for (let i = 0; i < 17; i++) await dlg.locator('.purchase-staged').getByRole('button', { name: /Remove/ }).first().click();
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
  await expect(page.locator('#aces-warchest')).toContainText('12,440 SP');
});

// A logged sortie (the endpoint the sortie's completion posts to) is a line of the campaign log: its sheet, line by line, and Undo puts everything back.
test('applies a logged sortie, shows it in the History, and undoes it', async ({ page }) => {
  await makeForce(page);
  const force = page.url().match(/\/aces\/custom\/([^/]+)\//)[1];
  const cards = await (await page.request.post('/api/aces/force/settings', { data: { force: force, name: 'Desert Rats', pvLevel: 'standard', spLevel: 'standard' } })).json();
  const steve = cards.pilots.find((p) => p.name === 'Steve').id;
  const wolf = cards.units.find((u) => u.unit === 'BMMadCat_Prime').id;
  // Sortie 1: 900 + 450, the Timber Wolf (size 3) with armor damage, one rearm; Steve earns 100 and is MVP (+20).
  const res = await page.request.post('/api/aces/sorties', { data: { force: force, playedOn: '2025-12-22', number: 1, name: 'Meeting the Locals', win: true,
    primary: 900, other: 450, rearm: 1, damage: { [wolf]: 'armor' }, awards: [{ pilot: steve, sp: 100, played: true, mvp: true }] } });
  expect(res.ok()).toBeTruthy();
  await page.reload();
  await expect(page.locator('#aces-log')).toHaveCount(0); // no campaign log on the page: the History holds the sorties
  await expect(page.locator('#aces-warchest')).toContainText('14,010 SP'); // 12,840 + (1,350 - 80) - 100 (the MVP's +20 comes from nowhere)
  await page.locator('#history-open').click();
  await expect(page.locator('#history-dialog .history-entry').first()).toContainText('Logged Sortie 01: Meeting the Locals');
  await page.locator('#history-dialog').getByRole('button', { name: 'Close' }).click();
  // Steve's card (the Classic pilot card): 270 SP earned, 120 of it to allocate with Manage SP.
  const steveCard = page.locator('#aces-pilots .pilot').first();
  await expect(steveCard.locator('.pilot-stat').first()).toHaveText('SP earned 270');
  await steveCard.getByRole('button', { name: 'Manage SP (120)' }).click();
  const sp = page.locator('dialog.aces-manage-sp');
  await sp.getByRole('spinbutton', { name: 'Edge tokens' }).fill('120');
  await expect(sp.locator('.alloc-remaining')).toHaveText('0 of 120 SP left to allocate');
  await sp.getByRole('button', { name: 'Allocate' }).click();
  await expect(sp).toBeHidden();
  await expect(steveCard.getByRole('button', { name: 'Manage SP', exact: true })).toBeVisible();
  await expect(steveCard.locator('.stat-box').nth(1)).toContainText('3');
  // Undoing the sortie puts the warchest back.
  expect((await page.request.post('/api/aces/sorties/undo', { data: { force: force } })).ok()).toBeTruthy();
  await page.reload();
  await expect(page.locator('#aces-warchest')).toContainText('12,840 SP');
});

test('deletes a force from its Danger zone, after two confirmations', async ({ page }) => {
  await makeForce(page);
  await page.locator('#danger-zone summary').click();
  await page.locator('#delete-open').click();
  await expect(page.locator('#delete-title')).toHaveText('Delete Desert Rats?');
  await page.locator('#delete-confirm').click();
  await page.getByRole('dialog', { name: 'Are you sure?' }).getByRole('button', { name: 'Yes, delete it' }).click();
  await expect(page).toHaveURL(/\/aces\/custom\/$/); // back to the campaign's forces
  await expect(page.locator('#aces-empty')).toBeVisible();
});

// A reload brings the New force wizard back where it was (#new=... in the URL): the step, the force, its pilots and the units picked.
test('the New force wizard survives a reload', async ({ page }) => {
  await newAccount(page, 'Sand Foxes');
  await page.goto('/aces/custom/');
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
  const r = await page.request.post('/api/aces/force', { data: { name: 'Desert Rats', campaign: 'custom', pvLevel: 'veteran', spLevel: 'standard',
    pilots: [{ callsign: 'Steve', type: 'BM', sp: { skill: 150 } }, { callsign: 'Mario', type: 'CV', sp: { skill: 150 } }], units: units } });
  const { url } = await r.json();
  await page.goto(url);
  await page.locator('#aces-launch').click();
  const dlg = page.locator('#deploy-dialog');
  await expect(dlg.locator('#deploy-title')).toHaveText('Start sortie');
  // The first page is the sortie's: the players, its number and name, and the PV the book allows, which the force's 90% makes the limit. No units yet.
  await expect(dlg.locator('#deploy-players-pick .deploy-count')).toHaveText(['1', '2', '3', '4', '5', '6']); // an Aces campaign: 1 to 6 players
  await expect(dlg.locator('#deploy-list')).toBeHidden();
  await expect(dlg.locator('#deploy-pilots')).toBeHidden();
  await expect(dlg.locator('#deploy-count')).toHaveText('Step 1 of 3');
  await expect(dlg.locator('#deploy-next')).toBeDisabled();
  await expect(dlg.locator('#deploy-sortie-number')).toHaveAttribute('placeholder', 'e.g. 04');
  // At most three digits, and nothing but digits.
  await dlg.locator('#deploy-sortie-number').pressSequentially('12e-34');
  await expect(dlg.locator('#deploy-sortie-number')).toHaveValue('123');
  await dlg.locator('#deploy-sortie-number').fill('');
  await dlg.locator('#deploy-sortie-number').fill('4');
  await dlg.locator('#deploy-sortie-name').fill('Tunnel Raid');
  await expect(dlg.locator('#deploy-sortie-number')).toHaveValue('04'); // the book's three digits, once the box is left
  await expect(dlg.locator('#deploy-sortie-number')).toHaveAttribute('type', 'number'); // a number box, with its arrows
  await dlg.locator('#deploy-sortie-number').focus();
  await page.keyboard.press('ArrowUp'); // a step keeps the padding
  await expect(dlg.locator('#deploy-sortie-number')).toHaveValue('05');
  await page.keyboard.press('ArrowDown');
  await dlg.locator('#deploy-sortie-name').focus();
  await expect(dlg.locator('#deploy-sortie-number')).toHaveValue('04');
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
  await expect(swap.locator('#swap-cost')).toContainText('Warchest 11,240 \u2192 11,225 SP.');
  await swap.getByRole('button', { name: 'Choose' }).click();
  await expect(swap).toBeHidden();
  await expect(dlg.locator('.deploy-review-player .mech-row', { hasText: 'Timber Wolf' })).toContainText('Prime \u2192');
  await expect(dlg.locator('.deploy-drop-cost')).toContainText('Reconfiguration: Cost 15 SP.');
  await expect(dlg.locator('#deploy-go')).toHaveText('Start sortie');
  await dlg.locator('#deploy-go').click();
  await expect(dlg.locator('#deploy-title')).toHaveText('Sortie in progress');
  await expect(dlg.locator('.battle-link-url')).toContainText('mekbay-');
  // Closing it, the force page shows Classic's lock banner for the sortie; Launch is gone and the force's controls are disabled until it is completed or
  // aborted.
  await dlg.locator('#deploy-cancel').click();
  await expect(page.locator('#battle-lock')).toHaveText(/Sortie 04: Tunnel Raid is in progress\./);
  await expect(page.locator('#battle-lock svg')).toBeVisible(); // the padlock
  await expect(page.locator('#aces-launch')).toBeDisabled(); // shown, greyed out, as Classic's Deploy force
  await expect(page.locator('#aces-buy')).toBeDisabled();
  // The reconfiguration was paid for and made on the roster at launch.
  await expect(page.locator('.aces-stat', { hasText: 'Warchest' })).toContainText('11,225 SP');
  await expect(page.locator('#aces-roster .mech-row', { hasText: 'Timber Wolf' })).not.toContainText('Prime');
  // View sortie opens its link again; Abort sortie (under More options) gives it up, with Classic's two ways: Roll back (here) or Just close.
  await page.locator('#battle-lock').getByRole('button', { name: 'View sortie' }).click();
  await expect(dlg.locator('#aces-complete-open')).toBeVisible(); // Complete sortie, as Classic's Complete scenario
  await expect(dlg.locator('.battle-link-url')).toContainText('mekbay-');
  await dlg.locator('#op-abort summary').click();
  await dlg.locator('#abort-open').click();
  const abort = page.getByRole('dialog', { name: 'Abort the sortie?' });
  await expect(abort).toContainText('Return the campaign to the end of the previous sortie.');
  await abort.getByRole('button', { name: 'Roll back' }).click();
  await expect(page.locator('#aces-launch')).toBeEnabled();
  await expect(page.locator('#battle-lock')).toHaveCount(0);
  // Rolled back to the force's creation: the reconfiguration paid at launch is undone.
  await expect(page.locator('.aces-stat', { hasText: 'Warchest' })).toContainText('11,240 SP');
  await expect(page.locator('#aces-roster .mech-row', { hasText: 'Timber Wolf' })).toContainText('Prime');
});

test('removes a named pilot from their More menu, under their service record, and shows their status', async ({ page }) => {
  await makeForce(page);
  const pilots = page.locator('.pilot-list li.pilot');
  const count = await pilots.count();
  const mario = pilots.filter({ hasText: 'Mario' });
  // Wounds are the rules', shown, never set: a Status box.
  await expect(mario.locator('.pilot-status')).toContainText('Healthy');
  await mario.locator('details.more summary').click();
  await expect(mario.locator('.more-menu button')).toHaveText(['Service record', 'Remove pilot']);
  await mario.getByRole('button', { name: 'Remove pilot' }).click();
  const dlg = page.locator('dialog.confirm-dialog');
  await expect(dlg.locator('#confirm-title')).toHaveText('Remove Mario?');
  await dlg.getByRole('button', { name: 'Remove pilot' }).click();
  await expect(pilots).toHaveCount(count - 1);
  await expect(page.locator('.pilot-list')).not.toContainText('Mario');
  await expect(page.locator('#aces-memorial')).toHaveCount(0); // fired, not fallen
});

test('sets a pilot’s SP by hand from the Danger zone, forgetting the Edge abilities no longer paid for', async ({ page }) => {
  await makeForce(page);
  await page.locator('#danger-zone summary').click();
  await page.locator('#pilot-sp-open').click();
  const dlg = page.locator('dialog.aces-pilot-sp');
  await expect(dlg.getByRole('combobox', { name: 'Pilot' }).locator('option')).toHaveText(['Steve', 'Mario', 'Pepper']);
  const save = dlg.getByRole('button', { name: 'Save' });
  await expect(save).toBeDisabled(); // nothing changed yet
  // Mario: 150 earned, 90 on Edge tokens and 60 on Edge abilities, which paid for Nimble.
  await dlg.getByRole('combobox', { name: 'Pilot' }).selectOption({ label: 'Mario' });
  await expect(dlg.getByRole('spinbutton', { name: 'SP earned' })).toHaveValue('150');
  await expect(dlg.getByRole('spinbutton', { name: 'Edge abilities SP' })).toHaveValue('60');
  await dlg.getByRole('spinbutton', { name: 'SP earned' }).fill('100');
  await expect(dlg.locator('#pilot-sp-summary')).toHaveText('150 SP allocated is more than the 100 earned.');
  await expect(save).toBeDisabled();
  await dlg.getByRole('spinbutton', { name: 'SP earned' }).fill('300');
  await dlg.getByRole('spinbutton', { name: 'Edge abilities SP' }).fill('0');
  await expect(dlg.locator('#pilot-sp-summary')).toHaveText('90 of 300 SP allocated, 210 unallocated.');
  await expect(dlg.locator('#pilot-sp-forgotten')).toHaveText('Forgotten: Nimble.');
  await dlg.getByRole('spinbutton', { name: 'MVPs' }).fill('2');
  await save.click();
  await expect(dlg).toBeHidden();
  const mario = page.locator('.pilot-list li.pilot').filter({ hasText: 'Mario' });
  await expect(mario.locator('.pilot-stat').first()).toHaveText('SP earned 300');
  await expect(mario.getByRole('button', { name: 'Manage SP (210)' })).toBeVisible();
  await expect(mario).not.toContainText('Nimble');
  // Logged as a correction.
  await page.locator('#history-open').click();
  await expect(page.locator('#history-dialog .history-entry').first()).toContainText('Mario: Edge abilities −60 SP; MVPs 0 → 2; SP earned 150 → 300.');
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

// A Scouring Sands force follows the book: its page is the overview with the sorties on the path (the three openings open), a sortie's page launches that sortie
// (its number, name and force PV fixed), and Manage has no Launch of its own.
test('follows the Scouring Sands path from the overview to a sortie launch', async ({ page }) => {
  await newAccount(page, 'Sand Foxes');
  const r = await page.request.post('/api/aces/force', { data: { name: 'Desert Rats', campaign: 'scouring_sands', pvLevel: 'veteran', spLevel: 'standard',
    pilots: [{ callsign: 'Steve', type: 'BM', sp: { skill: 150 } }, { callsign: 'Mario', type: 'CV', sp: { skill: 150 } }], units: ['BMMadCat_Prime'].concat(Array(7).fill('SVSaviorRepairVehicle')) } });
  const { url } = await r.json();
  await page.goto(url);
  await expect(page.locator('#scenario-cards li:visible .card')).toHaveCount(3);
  await expect(page.locator('#scenario-cards .card.available .name')).toContainText(['Meeting the Locals', 'Putting Down Roots', 'Coming in Hot']);
  await page.locator('#scenario-cards .card', { hasText: 'Meeting the Locals' }).click();
  await expect(page.locator('h1')).toHaveText('Meeting the Locals');
  await expect(page.locator('#sortie-facts')).toContainText('162 PV');
  await page.locator('#sortie-launch').click();
  const dlg = page.locator('#deploy-dialog');
  await expect(dlg.locator('#deploy-sortie-name')).toHaveValue('Meeting the Locals');
  await expect(dlg.locator('#deploy-sortie-name')).toBeDisabled(); // the book's: shown, not to be changed
  await expect(dlg.locator('#deploy-sortie-number')).toBeDisabled();
  await expect(dlg.locator('#deploy-sortie-pv')).toBeDisabled();
  await expect(dlg.locator('#deploy-players-pick .deploy-count')).toHaveText(['1', '2', '3', '4', '5', '6']);
  await expect(dlg.locator('#deploy-sortie-pv')).toHaveValue('180');
  await expect(dlg.locator('.deploy-sortie-limit')).toContainText('162 PV');
  await expect(dlg.locator('#deploy-next')).toBeEnabled();
  await dlg.locator('#deploy-cancel').click();
  // A sortie with an opposing force in its book (02 on the test server: a Timber Wolf with Star Commander Maya, and two Saviors in reserve) lists it,
  // the main force and its reserve apart, each a unit row with its Skill and its Alpha Strike card on hover.
  // A card goes away when the page scrolls, as hovering a row out of view would make it: a tall window keeps the rows in view.
  await page.setViewportSize({ width: 1280, height: 2400 });
  await page.goto(url + '02/');
  await expect(page.locator('#sortie-opfor')).toContainText('Probe');
  const groups = page.locator('#sortie-opfor .aces-opfor');
  const opfor = groups.nth(0).locator('.mech-row');
  await expect(opfor).toHaveCount(1);
  await expect(opfor.first()).toContainText('Timber Wolf');
  await expect(opfor.first().locator('.mr-chip.crew')).toHaveText('3');
  // Under its AI deck; the commander marked with MekBay's chevron after the name, and "Commander" in yellow under the row.
  await expect(groups.nth(0).locator('.aces-opfor-deck')).toHaveText('Deck: Skirmisher[JMPS]');
  await expect(opfor.first().locator('.mr-name .commander-mark')).toBeVisible();
  await expect(groups.nth(0).locator('.force-meta')).toHaveText('Commander · Star Commander Maya');
  await expect(groups.nth(0).locator('.force-commander')).toHaveText('Commander');
  await expect(groups.nth(1).locator('.mech-row')).toHaveCount(2);
  await opfor.first().hover();
  await expect(page.locator('.as-card').first()).toBeVisible();
  await page.goto(url + 'manage/');
  await expect(page.locator('#aces-pilots')).toBeVisible();
  await expect(page.locator('#aces-launch')).toHaveCount(0);
});

// The overviews' hover cards: a pilot shows the Manage page's full pilot card (Classic and Aces), an Aces unit its Alpha Strike card.
test('shows full pilot cards and unit cards on hover in the overviews', async ({ page }) => {
  await newAccount(page, 'Sand Foxes');
  const r = await page.request.post('/api/aces/force', { data: { name: "Wolf's Dragoons", campaign: 'scouring_sands', pvLevel: 'veteran', spLevel: 'standard',
    pilots: [{ callsign: 'Ulric', type: 'BM', sp: { skill: 150 } }, { callsign: 'Thea', type: 'BM', sp: { edge_abilities: 150 }, abilities: ['nimble'] }], units: ['BMMadCat_Prime'].concat(Array(7).fill('SVSaviorRepairVehicle')) } });
  await page.goto((await r.json()).url);
  const thea = page.locator('.roster-pilot', { hasText: 'Thea' });
  await thea.scrollIntoViewIfNeeded();
  await thea.hover();
  const tip = page.locator('#pill-tip');
  await expect(tip.locator('.pilot-tip-card')).toBeVisible();
  await expect(tip.locator('.rank-label')).toHaveText('BattleMech');
  await expect(tip.locator('.stat-box')).toHaveCount(3);
  await expect(tip.locator('.skill-chip')).toHaveText(['Nimble']);
  await expect(tip.locator('.pilot-status')).toContainText('Healthy');
  await page.mouse.move(0, 0);
  const wolf = page.locator('#force-units img').first();
  await wolf.scrollIntoViewIfNeeded();
  await page.waitForTimeout(200);
  await wolf.hover();
  await expect(tip.locator('.as-card')).toBeVisible();
  await expect(tip.locator('.as-card .tip-bv')).toHaveText('PV: 54');
});

// The Aces overview: a pilot's hover card is the Manage page's full card, a unit's its Alpha Strike card; clicking either opens Manage at it, flashed.
test('shows pilot and unit cards on the Aces overview, and opens Manage at what was clicked', async ({ page }) => {
  await newAccount(page, 'Sand Foxes');
  const r = await page.request.post('/api/aces/force', { data: { name: "Wolf's Dragoons", campaign: 'scouring_sands', pvLevel: 'veteran', spLevel: 'standard',
    pilots: [{ callsign: 'Ulric', type: 'BM', sp: { skill: 150 } }, { callsign: 'Thea', type: 'BM', sp: { edge_abilities: 150 }, abilities: ['nimble'] }], units: ['BMMadCat_Prime'].concat(Array(7).fill('SVSaviorRepairVehicle')) } });
  const { url } = await r.json();
  await page.goto(url);
  const tip = page.locator('#pill-tip');
  const thea = page.locator('.roster-pilot', { hasText: 'Thea' });
  await thea.scrollIntoViewIfNeeded();
  await thea.hover();
  await expect(tip.locator('.pilot-tip-card')).toBeVisible();
  await expect(tip.locator('.rank-label')).toHaveText('BattleMech');
  await expect(tip.locator('.stat-box')).toHaveCount(3);
  await expect(tip.locator('.skill-chip')).toHaveText(['Nimble']);
  await page.mouse.move(0, 0);
  const wolf = page.locator('#force-units img').first();
  await wolf.scrollIntoViewIfNeeded();
  await page.waitForTimeout(200);
  await wolf.hover();
  await expect(tip.locator('.as-card .tip-bv')).toHaveText('PV: 54');
  // Clicking the Timber Wolf opens Manage at its row; clicking Thea, at her card.
  await wolf.click();
  await expect(page).toHaveURL(/\/manage\/#unit-/);
  await expect(page.locator('#aces-roster .mech-row.focus-flash')).toContainText('Timber Wolf');
  await page.goto(url);
  await page.locator('.roster-pilot', { hasText: 'Thea' }).click();
  await expect(page).toHaveURL(/\/manage\/#pilot-/);
  await expect(page.locator('.pilot-list li.pilot.focus-flash')).toContainText('Thea');
  await expect(page.locator('.pilot-list li.pilot.focus-flash')).toBeInViewport();
});

// The Aces Manage page renames in place, as Classic does: the force's name from the pencil beside the title, a pilot's callsign from the one on their card;
// the embedded check or Enter saves, Escape cancels.
test('renames the force and a pilot in place', async ({ page }) => {
  await newAccount(page);
  const r = await page.request.post('/api/aces/force', { data: { name: "Wolf's Dragoons", campaign: 'custom', pvLevel: 'standard', spLevel: 'standard',
    pilots: [{ callsign: 'Ulric', type: 'BM', sp: { skill: 150 } }, { callsign: 'Thea', type: 'BM', sp: { skill: 150 } }], units: ['BMMadCat_Prime'].concat(Array(7).fill('SVSaviorRepairVehicle')) } });
  await page.goto((await r.json()).url);
  await page.locator('#aces-force-rename').click();
  const form = page.locator('.force-name .force-name-form');
  await expect(form.locator('input')).toBeFocused();
  await form.locator('input').fill('Kell Hounds');
  await page.keyboard.press('Escape');
  await expect(page.locator('#aces-force-name')).toHaveText("Wolf's Dragoons");
  await page.locator('#aces-force-rename').click();
  await form.locator('input').fill('Kell Hounds');
  await form.locator('button.name-ok').click();
  await expect(page.locator('#aces-force-name')).toHaveText('Kell Hounds');
  const ulric = page.locator('.pilot-list li.pilot', { hasText: 'Ulric' });
  await ulric.locator('.name-edit').click();
  await ulric.locator('.name-form input').fill('Phelan');
  await page.keyboard.press('Enter');
  await expect(page.locator('.pilot-list li.pilot .name-text').first()).toHaveText('Phelan');
});

test('completes a sortie in progress from its Operation view, with MekBay’s damage', async ({ page }) => {
  await makeForce(page);
  const force = page.url().match(/\/aces\/custom\/([^/]+)\//)[1];
  // A pilot recruited since the last sortie is charged on this one.
  expect((await page.request.post('/api/aces/pilots/add', { data: { force: force, callsign: 'Sorrel', type: 'BM', sp: { skill: 150 } } })).ok()).toBeTruthy();
  const setup = await (await page.request.get('/api/aces/sortie/setup?force=' + force)).json();
  const wolf = setup.units.find((u) => u.unit === 'BMMadCat_Prime').id;
  const res = await page.request.post('/api/aces/sortie/start', { form: { force: force, sortie_number: '4', sortie_name: 'Tunnel Raid', book_pv: '300', players: '1',
    p1_units: wolf, p1_assign_unit: wolf, p1_assign_pilot: 'Steve', commander: 'Steve' } });
  expect(res.ok()).toBeTruthy();
  // MekBay's record sheet: the Timber Wolf lost 2 armor.
  expect((await page.request.post('/__test/battle-units', { data: { [wolf]: { id: wolf, state: { armor: [2, 0], internal: [0, 0] } } } })).ok()).toBeTruthy();
  await page.reload();
  await page.locator('#battle-lock').getByRole('button', { name: 'View sortie' }).click();
  const op = page.locator('#deploy-dialog');
  // The Operation view lists the sortie's units as Classic's does, with MekBay's damage; a reload with it open (#operation) opens it again.
  await expect(op.locator('#deploy-title')).toHaveText('Sortie in progress');
  await expect(op.locator('.op-force h3')).toContainText('1 unit');
  await expect(op.locator('.op-force .mech-row', { hasText: 'Timber Wolf' })).toContainText('Armor');
  await expect(op.locator('.op-force .mech-row', { hasText: 'Timber Wolf' }).locator('.mr-chip.cond-armor')).toHaveText('Armor damage');
  await expect(page).toHaveURL(/#operation$/);
  await page.reload();
  await expect(op).toBeVisible();
  await expect(op.locator('.op-force .mech-row', { hasText: 'Timber Wolf' })).toBeVisible();
  await op.locator('#aces-complete-open').click();
  const dlg = page.locator('#aces-complete-dialog');
  // A wizard by the rulebook's After-Sortie Steps: Outcome, Damage, (Salvage and Crew Checks when a unit was destroyed), Expenses, Named pilots, Review.
  await expect(dlg.locator('.aces-complete-label')).toHaveText('Sortie 04: Tunnel Raid');
  await expect(dlg.locator('#aces-complete-step')).toHaveText('Outcome');
  await expect(dlg.locator('#aces-complete-count')).toHaveText('Step 1 of 5');
  await dlg.getByRole('spinbutton', { name: 'Primary objective SP' }).fill('900');
  // Without the primary objective the sortie failed: the wizard is only that, recorded as a loss.
  await dlg.getByText('Primary objective met').click();
  await expect(dlg.locator('#aces-complete-count')).toHaveText('Step 1 of 2');
  await dlg.locator('#aces-complete-next').click();
  await expect(dlg.locator('#aces-complete-step')).toHaveText('Sortie failed');
  await expect(dlg.locator('#aces-complete-commit')).toHaveText('Record the failure');
  await dlg.locator('#aces-complete-back').click();
  await dlg.getByText('Primary objective met').click();
  await dlg.locator('#aces-complete-next').click();
  // Damage: as MekBay shows it, the condition chip on the unit's row (its tip says what it took).
  await expect(dlg.locator('#aces-complete-step')).toHaveText('Damage');
  const row = dlg.locator('.aces-damage-list .mech-row', { hasText: 'Timber Wolf' });
  await expect(row.locator('.mr-chip.cond-armor')).toHaveText('Armor damage');
  await expect(dlg.locator('#aces-complete-body select')).toHaveCount(0);
  await expect(dlg.locator('#aces-complete-count')).toHaveText('Step 2 of 5');
  await dlg.locator('#aces-complete-next').click();
  // Named pilots, before Expenses: Steve, the only one who can be the MVP, is.
  await expect(dlg.locator('#aces-complete-step')).toHaveText('Named pilots');
  await dlg.getByRole('spinbutton', { name: 'Pilots\u2019 maximum SP' }).fill('50');
  const steve = dlg.locator('.outcome-pilot', { hasText: 'Steve' });
  await expect(steve.locator('.outcome-took')).toHaveText('In Timber Wolf Prime');
  await expect(steve.locator('.deploy-stat-label')).toHaveText(['SKILL', 'EDGE', 'ABIL']);
  await expect(dlg.locator('.outcome-pilot', { hasText: 'Mario' })).toContainText('Sat this one out');
  await expect(dlg.locator('.outcome-pilot', { hasText: 'Mario' }).getByRole('checkbox')).toHaveCount(0);
  await expect(steve.getByRole('checkbox', { name: 'MVP' })).toBeChecked();
  await expect(dlg.locator('#aces-complete-next')).toBeEnabled();
  await dlg.locator('#aces-complete-next').click();
  // Expenses: rearming 20, the armor 60 (size 3 x 20) and the recruit 150: 230, so 670 earned.
  await expect(dlg.locator('#aces-complete-step')).toHaveText('Expenses');
  const armor = dlg.locator('.aces-log-line', { hasText: 'Only armor damage' });
  await expect(armor.locator('.aces-log-qty')).toHaveText('3');
  await expect(armor.locator('.aces-log-sp')).toHaveText('60');
  await expect(dlg.locator('.aces-log-total .aces-log-sp')).toHaveText('230');
  await expect(dlg.locator('.aces-log-line', { hasText: 'New named pilots' }).locator('.aces-log-sp')).toHaveText('150');
  await expect(dlg.locator('#aces-complete-earnings')).toHaveText('Earnings: 670 SP');
  // The waypoints' SP is the one entry, required (0 if none): it is an expense too.
  await expect(dlg.locator('#aces-complete-next')).toBeDisabled();
  await dlg.getByRole('textbox', { name: 'Waypoints SP' }).fill('20');
  await expect(dlg.locator('.aces-log-total .aces-log-sp')).toHaveText('250');
  await dlg.getByRole('textbox', { name: 'Waypoints SP' }).fill('0');
  await expect(dlg.locator('#aces-complete-next')).toBeEnabled();
  await dlg.locator('#aces-complete-next').click();
  // Review: the rest of the Sortie Log (earnings 900 - 230; the pilots' shares: Steve took part, 50, the three others sat out, 25 each; the warchest
  // 12,840 + 670 - 125), then what the sortie does.
  await expect(dlg.locator('#aces-complete-step')).toHaveText('Review');
  await expect(dlg.locator('.aces-log-earnings .aces-log-sp.total')).toHaveText('670');
  const tookPart = dlg.locator('.aces-log-line', { hasText: 'Took part' });
  await expect(tookPart.locator('.aces-log-qty')).toHaveText('1');
  await expect(tookPart.locator('.aces-log-op').first()).toHaveText('\u00d7 50');
  await expect(dlg.locator('.aces-log-line', { hasText: 'Sat out' }).locator('.aces-log-sp')).toHaveText('75');
  await expect(dlg.locator('.aces-log-warchest .aces-log-sp.total')).toHaveText('13,385');
  await expect(dlg.locator('.aces-review-facts')).toContainText('MVP: Steve (+20 SP)');
  // Each pilot's SP is their share of the earnings (Steve took part, 50, +20 as MVP; the three others sat out, 25 each), allocated later.
  await expect(dlg.locator('.aces-review-facts')).toContainText('Steve +70');
  await expect(dlg.locator('.aces-review-facts')).toContainText('Mario +25 (sat out)');
  await dlg.locator('#aces-complete-commit').click();
  await page.getByRole('dialog', { name: 'Complete this sortie?' }).getByRole('button', { name: 'Complete' }).click();
  // Logged: the force is unlocked, and the History says so.
  await expect(page.locator('#battle-lock')).toHaveCount(0);
  await expect(page.locator('#aces-launch')).toBeEnabled();
  await page.locator('#history-open').click();
  await expect(page.locator('#history-dialog .history-entry').first()).toContainText('Sortie 04: Tunnel Raid');
});

test('asks why a unit was removed in MekBay, then its Salvage and Crew Checks', async ({ page }) => {
  await makeForce(page);
  const force = page.url().match(/\/aces\/custom\/([^/]+)\//)[1];
  const setup = await (await page.request.get('/api/aces/sortie/setup?force=' + force)).json();
  const wolf = setup.units.find((u) => u.unit === 'BMMadCat_Prime').id;
  const savior = setup.units.find((u) => u.unit === 'SVSaviorRepairVehicle').id;
  const form = new URLSearchParams({ force: force, sortie_number: '4', sortie_name: 'Tunnel Raid', book_pv: '300', players: '1', commander: 'Steve' });
  form.append('p1_units', wolf); form.append('p1_units', savior);
  form.append('p1_assign_unit', wolf); form.append('p1_assign_pilot', 'Steve');
  expect((await page.request.post('/api/aces/sortie/start', { headers: { 'Content-Type': 'application/x-www-form-urlencoded' }, data: form.toString() })).ok()).toBeTruthy();
  // MekBay: the Savior was destroyed in play; the Timber Wolf was removed from the force (a critical hit MekBay doesn't record).
  expect((await page.request.post('/__test/battle-units', { data: { [savior]: { id: savior, state: { destroyed: true } } } })).ok()).toBeTruthy();
  await page.reload();
  await page.locator('#battle-lock').getByRole('button', { name: 'View sortie' }).click();
  await page.locator('#aces-complete-open').click();
  const dlg = page.locator('#aces-complete-dialog');
  await dlg.getByText('Primary objective met').waitFor();
  await dlg.locator('#aces-complete-next').click();
  // Damage: the Savior's chip; the Timber Wolf apart, its reason to choose before going on.
  await expect(dlg.locator('.aces-damage-list .mech-row', { hasText: 'Savior' }).locator('.mr-chip.cond-destroyed')).toBeVisible();
  const removed = dlg.locator('.aces-removed');
  await expect(removed).toContainText('Out of play by a critical hit');
  await expect(removed.locator('.mech-row')).toContainText('Timber Wolf');
  await expect(dlg.locator('#aces-complete-next')).toBeDisabled();
  await removed.locator('select').selectOption('crew-crit');
  await dlg.locator('#aces-complete-next').click();
  // Salvage Checks for both, in the Damage step's order (the Savior, then the removed Timber Wolf), each Destroyed until its dice are in; Next waits for them.
  await expect(dlg.locator('#aces-complete-step')).toHaveText('Salvage Checks');
  await expect(dlg.locator('.aces-complete-unit .mr-name')).toHaveText(['Savior Repair Vehicle', 'Timber Wolf']);
  await expect(dlg.locator('.aces-complete-unit .mr-chip.cond-destroyed')).toHaveCount(2);
  await expect(dlg.locator('.dice-sum')).toHaveText(['', '']);
  await expect(dlg.locator('#aces-complete-next')).toBeDisabled();
  // Dice rolled at the table, typed in (each held to 1 to 6): 3 + 2 fails the Savior's 6+, so it is truly destroyed. The second die seals the result.
  const saviorCheck = dlg.locator('.aces-complete-unit').nth(0);
  const die1 = saviorCheck.getByRole('textbox', { name: 'Savior Repair Vehicle, die 1' });
  const die2 = saviorCheck.getByRole('textbox', { name: 'Savior Repair Vehicle, die 2' });
  await die1.fill('9');
  await expect(die1).toHaveValue('6');
  await die1.fill('3');
  await die2.fill('2');
  await expect(saviorCheck.locator('.dice-sum')).toHaveText('5');
  await expect(saviorCheck.locator('.dice-status')).toHaveText('Truly destroyed');
  await expect(saviorCheck.locator('.mr-chip.cond-truly')).toHaveText('Truly destroyed');
  await saviorCheck.locator('.mr-chip.cond-truly').hover();
  await expect(page.locator('.pill-tip')).toContainText('Unit is permanently removed from the campaign');
  await expect(die1).not.toBeEditable();
  await expect(saviorCheck.getByRole('button', { name: 'Roll', exact: true })).toBeDisabled();
  // Or rolled here, sealed the same way.
  const wolfCheck = dlg.locator('.aces-complete-unit').nth(1);
  await wolfCheck.getByRole('button', { name: 'Roll', exact: true }).click();
  await expect(wolfCheck.locator('.dice-sum')).toHaveText(/^\d+$/);
  await expect(wolfCheck.locator('.dice-status')).toHaveText(/^(Salvaged|Truly destroyed)$/);
  await expect(wolfCheck.getByRole('button', { name: 'Roll', exact: true })).toBeDisabled();
  await dlg.locator('#aces-complete-next').click();
  // Stepping back to the checks from the next step keeps them; going back past them and returning clears them, to roll again.
  await dlg.locator('#aces-complete-back').click();
  await expect(dlg.locator('.dice-sum').first()).toHaveText('5');
  await dlg.locator('#aces-complete-back').click();
  await dlg.locator('#aces-complete-next').click();
  await expect(dlg.locator('.dice-sum')).toHaveText(['', '']);
  await dlg.getByRole('button', { name: 'Roll', exact: true }).nth(0).click();
  await dlg.getByRole('button', { name: 'Roll', exact: true }).nth(1).click();
  await dlg.locator('#aces-complete-next').click();
  // Crew Checks, with the same dice: Steve's crew killed by the critical hit (shown, no roll); the Savior's unnamed crew to roll, the dice flickering before they
  // land and the result sealed. Next waits for it.
  await expect(dlg.locator('#aces-complete-step')).toHaveText('Crew Checks');
  const steve = dlg.locator('.aces-complete-unit', { hasText: 'Timber Wolf' });
  await expect(steve.locator('.aces-crew-who b')).toHaveText('Steve');
  await expect(steve.locator('.aces-crew-who span')).toHaveText('In Timber Wolf Prime');
  await expect(steve.locator('.deploy-stat-label')).toHaveText(['SKILL', 'EDGE', 'ABIL']);
  await expect(steve.locator('.dice-status')).toHaveText('Killed');
  await expect(steve.locator('.kia-stamp')).toHaveText('K.I.A.');
  await expect(steve.getByRole('button', { name: 'Roll', exact: true })).toBeDisabled();
  const crew = dlg.locator('.aces-complete-unit', { hasText: 'Savior' });
  await expect(crew.locator('.aces-crew-who b')).toHaveText('Unnamed crew');
  await expect(dlg.locator('#aces-complete-next')).toBeDisabled();
  await crew.getByRole('button', { name: 'Roll', exact: true }).click();
  await expect(crew.locator('.dice-status')).toHaveText(/^(Unscathed|Wounded|Killed)$/);
  const fate = await crew.locator('.dice-status').textContent();
  await expect(crew.locator('.kia-stamp')).toHaveCount(fate === 'Killed' ? 1 : 0);
  await expect(crew.locator('.wounded-mark')).toHaveCount(fate === 'Wounded' ? 1 : 0);
  await expect(crew.getByRole('textbox').first()).not.toBeEditable();
  await expect(dlg.locator('#aces-complete-next')).toBeEnabled();
});

// A book's sortie: right after the Outcome, the Keywords step shows what the sortie grants by its data, and lets the players tick another keyword the book's
// outcome text gives (here Early Warning, which 01 doesn't grant by the data); the Review lists it.
test('ticks a keyword the book grants on the Keywords step', async ({ page }) => {
  await newAccount(page);
  const res = await page.request.post('/api/aces/force', { data: { name: 'Sand Foxes', campaign: 'scouring_sands', pvLevel: 'standard', spLevel: 'standard',
    pilots: [{ callsign: 'Steve', type: 'BM', sp: { skill: 150 } }, { callsign: 'Mario', type: 'CV', sp: { skill: 150 } }],
    units: ['BMMadCat_Prime'].concat(Array(7).fill('SVSaviorRepairVehicle')) } });
  const { id, url } = await res.json();
  const setup = await (await page.request.get('/api/aces/sortie/setup?force=' + id)).json();
  const wolf = setup.units[0].id;
  const form = new URLSearchParams({ force: id, sortie_number: '1', sortie_name: 'Meeting the Locals', book_pv: '180', players: '1', commander: 'Steve' });
  form.append('p1_units', wolf); form.append('p1_assign_unit', wolf); form.append('p1_assign_pilot', 'Steve');
  expect((await page.request.post('/api/aces/sortie/start', { headers: { 'Content-Type': 'application/x-www-form-urlencoded' }, data: form.toString() })).ok()).toBeTruthy();
  expect((await page.request.post('/__test/battle-units', { data: { [wolf]: { id: wolf, state: {} } } })).ok()).toBeTruthy(); // unhurt
  await page.goto(url + '01/#operation');
  await page.locator('#aces-complete-open').click();
  const dlg = page.locator('#aces-complete-dialog');
  await dlg.locator('.aces-complete-goal').nth(0).locator('label').click();
  await dlg.locator('#aces-complete-next').click();
  await expect(dlg.locator('#aces-complete-step')).toHaveText('Keywords');
  await expect(dlg.locator('#aces-complete-body')).toContainText('None, by the objectives you met.');
  // Only the keywords no sortie grants by the data, as toggle chips.
  await expect(dlg.locator('.keyword-pick')).toHaveText(['Early Warning', 'Sendoff']);
  await dlg.getByRole('button', { name: 'Early Warning' }).click();
  await expect(dlg.getByRole('button', { name: 'Early Warning' })).toHaveAttribute('aria-pressed', 'true');
  await dlg.locator('#aces-complete-next').click();
  // Damage: the Timber Wolf took none, and says so.
  await expect(dlg.locator('.aces-damage-list .mr-chip.cond-pristine')).toHaveText('Pristine');
  for (const step of ['Named pilots', 'Expenses']) {
    await dlg.locator('#aces-complete-next').click();
    await expect(dlg.locator('#aces-complete-step')).toHaveText(step);
  }
  await dlg.getByRole('textbox', { name: 'Waypoints SP' }).fill('0');
  await dlg.locator('#aces-complete-next').click();
  await expect(dlg.locator('.aces-review-facts')).toContainText('Keywords granted: Early Warning');
});

// A wounded pilot sits the next sortie out: the Start wizard's tray still shows them, greyed, with the wounded cross, and they can't be picked up.
test('shows a wounded pilot greyed out in the Start sortie tray', async ({ page }) => {
  await newAccount(page);
  const units = ['BMMadCat_Prime'].concat(Array(7).fill('SVSaviorRepairVehicle'));
  const r = await page.request.post('/api/aces/force', { data: { name: 'Desert Rats', campaign: 'custom', pvLevel: 'standard', spLevel: 'standard',
    pilots: [{ callsign: 'Steve', type: 'BM', sp: { skill: 150 } }, { callsign: 'Mario', type: 'CV', sp: { skill: 150 } }], units: units } });
  const { id, url } = await r.json();
  await page.goto(url);
  const force = JSON.parse(await page.locator('#aces-force').getAttribute('data-force'));
  const mario = force.pilots.find((p) => p.name === 'Mario').id;
  expect((await page.request.post('/api/aces/sorties', { data: { force: id, playedOn: '2026-12-01', number: 1, name: 'Meeting the Locals', win: true, primary: 900,
    awards: [{ pilot: mario, sp: 0, played: true, wounded: true }] } })).ok()).toBeTruthy();
  await page.goto(url);
  await page.locator('#aces-launch').click();
  const dlg = page.locator('#deploy-dialog');
  await dlg.locator('#deploy-sortie-number').fill('2');
  await dlg.locator('#deploy-sortie-name').fill('Putting Down Roots');
  await dlg.locator('#deploy-sortie-pv').fill('300');
  await dlg.locator('#deploy-next').click();
  const wounded = dlg.locator('#deploy-pilots-list .deploy-pilot.wounded');
  await expect(wounded).toHaveCount(1);
  await expect(wounded).toContainText('Mario');
  await expect(wounded).toContainText('Wounded');
  await expect(wounded).toHaveAttribute('aria-disabled', 'true');
  await expect(wounded.locator('.wounded-mark')).toBeVisible();
  await expect(wounded).not.toHaveAttribute('draggable', 'true');
  await expect(dlg.locator('#deploy-pilots-list button.deploy-pilot')).toHaveText([/Steve/]); // only Steve can be placed
});

// Import an existing force, External (kept on paper log sheets): its warchest is entered (the campaign's if lower or empty), its pilots bring any SP (all
// allocated), and its units are any at all, any number of them, with no PV limit.
test('imports an existing force from paper log sheets', async ({ page }) => {
  await newAccount(page, 'Sand Foxes');
  await page.goto('/aces/scouring_sands/');
  await page.locator('#aces-new').click();
  const dlg = page.locator('#start-wizard');
  await dlg.locator('#wiz-force').fill("Wolf's Dragoons");
  await expect(dlg.locator('#wiz-warchest')).toBeHidden();
  await dlg.getByText('Import an existing force').click();
  await expect(dlg.getByRole('button', { name: 'External' })).toHaveAttribute('aria-pressed', 'true');
  await expect(dlg.locator('.aces-start-summary')).toContainText('Any units');
  await expect(dlg.locator('#wiz-warchest')).toHaveAttribute('placeholder', '400');
  await expect(dlg.locator('#wiz-next')).toBeEnabled(); // an empty warchest is the campaign's 400
  await dlg.locator('#wiz-warchest').fill('300');
  await expect(dlg.locator('.aces-start-summary')).toContainText('400 SP warchest'); // raised to the campaign's
  await dlg.locator('#wiz-warchest').fill('2500');
  await expect(dlg.locator('.aces-start-summary')).toContainText('2,500 SP warchest');
  await dlg.locator('#wiz-next').click();
  // Natasha brings 1,900 Skill SP (Skill 1) and 60 on Edge abilities (one to choose); Jaime nothing more than her card says: no budget to use up.
  await dlg.locator('#wiz-name').fill('Natasha');
  await dlg.locator('#wiz-mvps').fill('3'); // her card's MVP count
  await dlg.getByRole('spinbutton', { name: 'Skill' }).fill('1900');
  await dlg.getByRole('spinbutton', { name: 'Edge abilities' }).fill('60');
  await expect(dlg.locator('.alloc-remaining')).toHaveText('1,960 SP in all');
  await dlg.getByRole('combobox', { name: 'Edge ability' }).selectOption('nimble');
  await dlg.locator('#wiz-next').click();
  await dlg.locator('#wiz-name').fill('Jaime');
  await dlg.locator('#wiz-next').click();
  // Eight Timber Wolves: far past a new force's 400 PV, and fine for an imported one.
  const search = dlg.locator('#wiz-units-search');
  await search.fill('timber wolf prime');
  for (let i = 0; i < 8; i++) await dlg.locator('#wiz-units-results .mech-row', { hasText: 'Timber Wolf' }).first().locator('.mr-pick').click();
  await expect(dlg.locator('.hc-summary')).toContainText('432 PV');
  await expect(dlg.locator('.hc-summary')).not.toContainText(' of ');
  await dlg.locator('#wiz-next').click();
  await expect(page).toHaveURL(/\/aces\/scouring_sands\/[^/]+\/$/);
  await expect(page.locator('.overview-warchest')).toContainText('2,500 SP');
  await page.goto(page.url() + 'manage/');
  await expect(page.locator('.pilot-card', { hasText: 'Natasha' }).locator('.pilot-mvp-value')).toHaveText('3');
});

// Import an existing force, Digital: another of the account's forces (into Custom, any of them), chosen on the next page; its pilots, units and warchest carry
// over.
test('imports another of the account\u2019s forces', async ({ page }) => {
  await newAccount(page, 'Sand Foxes');
  await page.request.post('/api/aces/force', { data: { name: "Wolf's Dragoons", campaign: 'scouring_sands', pvLevel: 'standard', spLevel: 'standard',
    pilots: [{ callsign: 'Natasha', type: 'BM', sp: { skill: 150 } }, { callsign: 'Jaime', type: 'CV', sp: { skill: 150 } }],
    units: ['BMMadCat_Prime'].concat(Array(7).fill('SVSaviorRepairVehicle')) } });
  await page.goto('/aces/custom/');
  await expect(page.locator('.lede')).toHaveText('Your Custom forces.');
  await page.locator('#aces-new').click();
  const dlg = page.locator('#start-wizard');
  await dlg.getByText('Import an existing force').click();
  await dlg.getByRole('button', { name: 'Digital' }).click();
  await expect(dlg.locator('#wiz-force')).toBeDisabled(); // it keeps its own name
  await expect(dlg.getByRole('button', { name: 'Random name' })).toBeDisabled();
  await expect(dlg.locator('.aces-start-summary')).toContainText('The imported force\u2019s name, named pilots, units and warchest');
  await expect(dlg.locator('#wiz-warchest')).toBeHidden();
  await expect(dlg.locator('#wiz-pilot-count')).toBeHidden(); // it brings its own pilots
  await expect(dlg.locator('#wiz-count')).toHaveText('Step 1 of 2');
  await dlg.locator('#wiz-next').click();
  await expect(dlg.locator('#wiz-title')).toHaveText('Import a force');
  await expect(dlg.locator('#wiz-next')).toHaveText('Create force');
  await expect(dlg.locator('#wiz-next')).toBeDisabled();
  await dlg.getByRole('radio', { name: /Wolf's Dragoons/ }).click();
  await expect(dlg.getByRole('radio', { name: /Wolf's Dragoons/ })).toHaveAttribute('aria-checked', 'true');
  await dlg.locator('#wiz-next').click();
  await expect(page).toHaveURL(/\/aces\/custom\/[^/]+\/$/);
  await expect(page.locator('#aces-force-name')).toHaveText("Wolf's Dragoons");
  await expect(page.locator('#aces-pilots')).toContainText('Natasha');
});

// A Snowblind sortie's Reconnaissance options are ticked in the Start wizard, priced by the book; Complete sortie counts what an objective counts, and the
// results its outcome text rewards are ticked.
test('ticks a Snowblind sortie’s reconnaissance and counts its objectives', async ({ page }) => {
  await newAccount(page, 'Ice Wolves');
  const r = await page.request.post('/api/aces/force', { data: { name: 'Thule Watch', campaign: 'snowblind', pvLevel: 'standard', spLevel: 'standard',
    pilots: [{ callsign: 'Steve', type: 'BM', sp: { skill: 150 } }, { callsign: 'Mario', type: 'CV', sp: { skill: 150 } }], units: ['BMMadCat_Prime'].concat(Array(7).fill('SVSaviorRepairVehicle')) } });
  const { url, id } = await r.json();
  await page.goto(url + '02/');
  await expect(page.locator('#sortie-recon')).toContainText('Buy time to flank');
  await page.locator('#sortie-launch').click();
  const dlg = page.locator('#deploy-dialog');
  // The options instead of a number to type: ticking one adds its price.
  await expect(dlg.locator('#deploy-sortie-recon')).toHaveCount(0);
  await expect(dlg.locator('.deploy-recon-total')).toHaveText('Reconnaissance: 0 SP');
  await dlg.getByText('Buy time to flank (read 02-Z)').click();
  await expect(dlg.locator('.deploy-recon-total')).toHaveText('Reconnaissance: 200 SP');
  await dlg.locator('#deploy-cancel').click();

  // 03 started with its storm option (200 SP).
  const setup = await (await page.request.get('/api/aces/sortie/setup?force=' + id)).json();
  const wolf = setup.units.find((u) => u.unit === 'BMMadCat_Prime').id;
  const savior = setup.units.find((u) => u.unit === 'SVSaviorRepairVehicle').id;
  const form = new URLSearchParams({ force: id, sortie_number: '3', sortie_name: 'x', book_pv: '1', players: '1', commander: 'Steve', recon_pick: '0' });
  for (const [unit, pilot] of [[wolf, 'Steve'], [savior, 'Mario']]) {
    form.append('p1_units', unit); form.append('p1_assign_unit', unit); form.append('p1_assign_pilot', pilot);
  }
  const res = await page.request.post('/api/aces/sortie/start', { headers: { 'Content-Type': 'application/x-www-form-urlencoded' }, data: form.toString() });
  expect(res.ok()).toBeTruthy();
  // MekBay's record sheets: both came back undamaged.
  const none = { armor: [0, 0], internal: [0, 0] };
  expect((await page.request.post('/__test/battle-units', { data: { [wolf]: { id: wolf, state: none }, [savior]: { id: savior, state: none } } })).ok()).toBeTruthy();
  await page.goto(url + '03/');
  await page.locator('#sortie-launch').click();
  await page.locator('#aces-complete-open').click();
  const done = page.locator('#aces-complete-dialog');
  await expect(done.locator('#aces-complete-step')).toHaveText('Outcome');
  await done.getByText('Search & Rescue (primary)').click();
  // Pirate Hunting counts the 'Mechs and vehicles destroyed: three, 300 SP.
  await done.getByText('Pirate Hunting: \'Mechs and vehicles').click();
  await done.getByRole('spinbutton', { name: 'How many: enemy \'Mech or vehicle destroyed' }).fill('3');
  await expect(done.locator('.aces-complete-goal', { hasText: 'Pirate Hunting: \'Mechs and vehicles' }).locator('.aces-objective-sp')).toHaveText('300 SP');
  // 03-M's 100 SP, ticked as a result: income 900 + 300 + 100, less the reconnaissance (200) and rearming the Timber Wolf (20).
  await done.getByText('Read 03-M').click();
  // Income 900 + 300 + 100, less the reconnaissance (200) and rearming the Timber Wolf (20; the Savior has no ammunition).
  await expect(done.locator('#aces-complete-earnings')).toContainText('1,080');
  // On Named pilots, either pilot can be the MVP: their row picks them as well as the checkbox.
  for (let i = 0; i < 6 && (await done.locator('#aces-complete-step').textContent()) !== 'Named pilots'; i++) await done.locator('#aces-complete-next').click();
  await expect(done.locator('#aces-complete-step')).toHaveText('Named pilots');
  const mario = done.locator('.aces-pilot-line', { hasText: 'Mario' });
  await mario.locator('.aces-crew-row').click();
  await expect(mario.getByRole('checkbox', { name: 'MVP' })).toBeChecked();
  await expect(done.locator('.aces-pilot-line', { hasText: 'Steve' }).getByRole('checkbox', { name: 'MVP' })).not.toBeChecked();
});

// A keyword we correct the book on (Snowblind 08's Denier-1) carries an asterisk with its footnote on Complete sortie's Keywords step, and on the completed
// sortie's page.
test('marks our correction to the book in a Snowblind sortie’s outcome', async ({ page }) => {
  await newAccount(page, 'Ice Wolves');
  const r = await page.request.post('/api/aces/force', { data: { name: 'Thule Watch', campaign: 'snowblind', pvLevel: 'standard', spLevel: 'standard',
    pilots: [{ callsign: 'Steve', type: 'BM', sp: { skill: 150 } }, { callsign: 'Mario', type: 'CV', sp: { skill: 150 } }], units: ['BMMadCat_Prime'].concat(Array(7).fill('SVSaviorRepairVehicle')) } });
  const { url, id } = await r.json();
  const wolf = (await (await page.request.get('/api/aces/sortie/setup?force=' + id)).json()).units.find((u) => u.unit === 'BMMadCat_Prime').id;
  await page.goto(url + 'manage/');
  const pilots = JSON.parse(await page.locator('#aces-force').getAttribute('data-force')).pilots;
  const by = (name) => pilots.find((p) => p.name === name).id;
  for (const number of [1, 4]) {
    expect((await page.request.post('/api/aces/sorties', { data: { force: id, playedOn: '2026-12-23', number, name: 'x', win: true, primary: 1000,
      awards: [{ pilot: by('Steve'), sp: 0, played: true, mvp: true }, { pilot: by('Mario'), sp: 0 }] } })).ok()).toBeTruthy();
  }
  const form = new URLSearchParams({ force: id, sortie_number: '8', sortie_name: 'x', book_pv: '1', players: '1', commander: 'Steve' });
  form.append('p1_units', wolf); form.append('p1_assign_unit', wolf); form.append('p1_assign_pilot', 'Steve');
  expect((await page.request.post('/api/aces/sortie/start', { headers: { 'Content-Type': 'application/x-www-form-urlencoded' }, data: form.toString() })).ok()).toBeTruthy();
  expect((await page.request.post('/__test/battle-units', { data: { [wolf]: { id: wolf, state: {} } } })).ok()).toBeTruthy();
  await page.goto(url + '08/#operation');
  await expect(page.locator('.aces-correction')).toHaveCount(0);
  await page.locator('#aces-complete-open').click();
  const dlg = page.locator('#aces-complete-dialog');
  await dlg.locator('.aces-complete-goal').nth(0).locator('label').click();
  await dlg.locator('#aces-complete-next').click();
  await expect(dlg.locator('#aces-complete-step')).toHaveText('Keywords');
  await expect(dlg.locator('.keyword-chip')).toHaveText(['Denier-1*']);
  await expect(dlg.locator('.aces-correction')).toContainText('* Our correction.');
  expect((await page.request.post('/api/aces/sortie/complete', { data: { force: id, playedOn: '2026-12-23', mvp: by('Steve'), objectives: [0], units: { [wolf]: { damage: '' } } } })).ok()).toBeTruthy();
  await page.goto(url + '08/');
  await expect(page.locator('#sortie-results .keyword-chip').first()).toHaveText('Denier-1*');
  await expect(page.locator('.aces-correction')).toContainText('p. 77');
});

// Snowblind 04's Capture the Convoy removes Smooth Ride, and Smooth Ride takes at least one vehicle counted.
test('keeps Snowblind 04’s convoy objectives to what the book allows', async ({ page }) => {
  await newAccount(page, 'Ice Wolves');
  const r = await page.request.post('/api/aces/force', { data: { name: 'Thule Watch', campaign: 'snowblind', pvLevel: 'standard', spLevel: 'standard',
    pilots: [{ callsign: 'Steve', type: 'BM', sp: { skill: 150 } }, { callsign: 'Mario', type: 'CV', sp: { skill: 150 } }], units: ['BMMadCat_Prime'].concat(Array(7).fill('SVSaviorRepairVehicle')) } });
  const { url, id } = await r.json();
  const wolf = (await (await page.request.get('/api/aces/sortie/setup?force=' + id)).json()).units.find((u) => u.unit === 'BMMadCat_Prime').id;
  expect((await page.request.post('/api/aces/sorties', { data: { force: id, playedOn: '2026-12-23', number: 1, name: 'x', win: true, primary: 1000 } })).ok()).toBeTruthy();
  const form = new URLSearchParams({ force: id, sortie_number: '4', sortie_name: 'x', book_pv: '1', players: '1', commander: 'Steve' });
  form.append('p1_units', wolf); form.append('p1_assign_unit', wolf); form.append('p1_assign_pilot', 'Steve');
  expect((await page.request.post('/api/aces/sortie/start', { headers: { 'Content-Type': 'application/x-www-form-urlencoded' }, data: form.toString() })).ok()).toBeTruthy();
  expect((await page.request.post('/__test/battle-units', { data: { [wolf]: { id: wolf, state: {} } } })).ok()).toBeTruthy();
  await page.goto(url + '04/#operation');
  await page.locator('#aces-complete-open').click();
  const dlg = page.locator('#aces-complete-dialog');
  const goal = (i) => dlg.locator('.aces-complete-goal').nth(i);
  const next = dlg.locator('#aces-complete-next');
  // Protect the Convoy with Smooth Ride: nothing counted yet, so it waits.
  await goal(0).locator('label.themed-check').click();
  await goal(2).locator('label.themed-check').click();
  await expect(next).toBeDisabled();
  await goal(2).getByRole('spinbutton').fill('2');
  await expect(next).toBeEnabled();
  await expect(goal(2).locator('.aces-objective-sp')).toHaveText('300 SP');
  // Capture the Convoy removes it, and its SP and keyword with it.
  await goal(1).locator('label.themed-check').click();
  await expect(goal(2).getByRole('checkbox')).toBeDisabled();
  await expect(goal(2).getByRole('checkbox')).not.toBeChecked();
  await expect(goal(2)).toContainText('Not with Capture the Convoy');
  await next.click();
  await expect(dlg.locator('#aces-complete-step')).toHaveText('Keywords');
  await expect(dlg.locator('.keyword-chip')).toHaveText(['Denier-1']);
});

// Snowblind 05 has eight supplies, and an ally leaves Show of Force one opposing force to count: a count is held to what there can be.
test('holds Snowblind 05’s counts to what there can be', async ({ page }) => {
  await newAccount(page, 'Ice Wolves');
  const r = await page.request.post('/api/aces/force', { data: { name: 'Thule Watch', campaign: 'snowblind', pvLevel: 'standard', spLevel: 'standard',
    pilots: [{ callsign: 'Steve', type: 'BM', sp: { skill: 150 } }, { callsign: 'Mario', type: 'CV', sp: { skill: 150 } }], units: ['BMMadCat_Prime'].concat(Array(7).fill('SVSaviorRepairVehicle')) } });
  const { url, id } = await r.json();
  const wolf = (await (await page.request.get('/api/aces/sortie/setup?force=' + id)).json()).units.find((u) => u.unit === 'BMMadCat_Prime').id;
  expect((await page.request.post('/api/aces/sorties', { data: { force: id, playedOn: '2026-12-23', number: 1, name: 'x', win: true, primary: 1000 } })).ok()).toBeTruthy();
  const form = new URLSearchParams({ force: id, sortie_number: '5', sortie_name: 'x', book_pv: '1', players: '1', commander: 'Steve', recon_pick: '0:1' });
  form.append('p1_units', wolf); form.append('p1_assign_unit', wolf); form.append('p1_assign_pilot', 'Steve');
  expect((await page.request.post('/api/aces/sortie/start', { headers: { 'Content-Type': 'application/x-www-form-urlencoded' }, data: form.toString() })).ok()).toBeTruthy();
  expect((await page.request.post('/__test/battle-units', { data: { [wolf]: { id: wolf, state: {} } } })).ok()).toBeTruthy();
  await page.goto(url + '05/#operation');
  await page.locator('#aces-complete-open').click();
  const dlg = page.locator('#aces-complete-dialog');
  const goal = (i) => dlg.locator('.aces-complete-goal').nth(i);
  // Siding with the Deniers (the option taken): its primary starts ticked.
  const supplies = goal(0).getByRole('spinbutton');
  await supplies.fill('12');
  await expect(supplies).toHaveValue('8');
  await goal(4).locator('label.themed-check').click();
  const forces = goal(4).getByRole('spinbutton');
  await forces.fill('2');
  await expect(forces).toHaveValue('1');
  await expect(goal(4).locator('.aces-objective-sp')).toHaveText('250 SP');
  // Seizing the supplies instead leaves both forces opposing.
  await goal(2).locator('label.themed-check').click();
  await forces.fill('2');
  await expect(goal(4).locator('.aces-objective-sp')).toHaveText('500 SP');
  // Back with an ally, the count comes down with the limit.
  await goal(0).locator('label.themed-check').click();
  await expect(forces).toHaveValue('1');
});

// A sortie that has the players take exactly one Reconnaissance option (Snowblind 05) shows them as radio buttons, and the wizard waits for one.
test('makes a Snowblind sortie take exactly one reconnaissance option', async ({ page }) => {
  await newAccount(page, 'Ice Wolves');
  const r = await page.request.post('/api/aces/force', { data: { name: 'Thule Watch', campaign: 'snowblind', pvLevel: 'standard', spLevel: 'standard',
    pilots: [{ callsign: 'Steve', type: 'BM', sp: { skill: 150 } }, { callsign: 'Mario', type: 'CV', sp: { skill: 150 } }], units: ['BMMadCat_Prime'].concat(Array(7).fill('SVSaviorRepairVehicle')) } });
  const { url, id } = await r.json();
  expect((await page.request.post('/api/aces/sorties', { data: { force: id, playedOn: '2026-12-06', number: 1, name: 'x', win: true, primary: 1000 } })).ok()).toBeTruthy();
  await page.goto(url + '05/');
  await page.locator('#sortie-launch').click();
  const dlg = page.locator('#deploy-dialog');
  await expect(dlg.locator('.deploy-recon input[type=radio]')).toHaveCount(4);
  await expect(dlg.locator('#deploy-next')).toBeDisabled();
  await dlg.getByText('Destroy the supplies (read 05-Z)').click();
  await expect(dlg.locator('#deploy-next')).toBeEnabled();
  // Another choice replaces it: still one.
  await dlg.getByText('Support the Joiners (read 05-X)').click();
  await expect(dlg.locator('.deploy-recon input[type=radio]:checked')).toHaveCount(1);
});

// An option that adds to another (19's two more cards, for its Air Support) can be ticked only with it, and goes when it does.
test('ties a Snowblind reconnaissance option to the one it adds to', async ({ page }) => {
  await newAccount(page, 'Ice Wolves');
  const r = await page.request.post('/api/aces/force', { data: { name: 'Thule Watch', campaign: 'snowblind', pvLevel: 'standard', spLevel: 'standard',
    pilots: [{ callsign: 'Steve', type: 'BM', sp: { skill: 150 } }, { callsign: 'Mario', type: 'CV', sp: { skill: 150 } }], units: ['BMMadCat_Prime'].concat(Array(7).fill('SVSaviorRepairVehicle')) } });
  const { url, id } = await r.json();
  for (const number of [1, 6, 7, 14, 16]) {
    expect((await page.request.post('/api/aces/sorties', { data: { force: id, playedOn: '2026-12-06', number, name: 'x', win: true, primary: 1000 } })).ok()).toBeTruthy();
  }
  await page.goto(url + '19/');
  await page.locator('#sortie-launch').click();
  const dlg = page.locator('#deploy-dialog');
  const support = dlg.getByLabel(/Request Air Support/);
  const more = dlg.getByLabel(/Two more Battlefield Support cards/);
  const total = dlg.locator('.deploy-recon-total');
  await expect(more).toBeDisabled();
  await dlg.getByText(/Request Air Support/).click();
  await dlg.getByText(/Two more Battlefield Support cards/).click();
  await expect(more).toBeChecked();
  await expect(total).toHaveText('Reconnaissance: 300 SP');
  await dlg.getByText(/Request Air Support/).click();
  await expect(support).not.toBeChecked();
  await expect(more).not.toBeChecked();
  await expect(more).toBeDisabled();
  await expect(total).toHaveText('Reconnaissance: 0 SP');
});

// A unit card opened above its row (no room below, at the bottom of the page) sits right above it, even once it has settled (it can change size after
// it opens: it is placed again then).
test('places a unit card right above a row at the bottom of the window', async ({ page }) => {
  await page.setViewportSize({ width: 1200, height: 700 });
  await newAccount(page, 'Ice Wolves');
  const r = await page.request.post('/api/aces/force', { data: { name: 'Thule Watch', campaign: 'snowblind', pvLevel: 'standard', spLevel: 'standard',
    pilots: [{ callsign: 'Steve', type: 'BM', sp: { skill: 150 } }, { callsign: 'Mario', type: 'CV', sp: { skill: 150 } }], units: ['BMMadCat_Prime'].concat(Array(7).fill('SVSaviorRepairVehicle')) } });
  const { url } = await r.json();
  await page.goto(url + '04/');
  const last = page.locator('#sortie-opfor .mech-row').last();
  await last.scrollIntoViewIfNeeded();
  await page.evaluate(() => window.scrollTo(0, document.body.scrollHeight));
  await last.locator('.mr-name').hover();
  const tip = page.locator('#pill-tip');
  await expect(tip).toBeVisible();
  await expect(tip).toHaveClass(/above/);
  await page.waitForTimeout(600); // let the card settle (fonts, its icon)
  const rowBox = await last.boundingBox();
  const tipBox = await tip.boundingBox();
  const gap = rowBox.y - (tipBox.y + tipBox.height);
  expect(gap).toBeGreaterThanOrEqual(0);
  expect(gap).toBeLessThan(20);
});

// Pinch-zoomed (Safari's trackpad pinch), the part of the page in view is smaller than the window and offset inside it: a card is placed within it, not
// within the window. The zoomed view is stood in for by Dom.visibleBox.
test('places a unit card within a pinch-zoomed view', async ({ page }) => {
  await page.setViewportSize({ width: 1200, height: 900 });
  await newAccount(page, 'Ice Wolves');
  const r = await page.request.post('/api/aces/force', { data: { name: 'Thule Watch', campaign: 'snowblind', pvLevel: 'standard', spLevel: 'standard',
    pilots: [{ callsign: 'Steve', type: 'BM', sp: { skill: 150 } }, { callsign: 'Mario', type: 'CV', sp: { skill: 150 } }], units: ['BMMadCat_Prime'].concat(Array(7).fill('SVSaviorRepairVehicle')) } });
  const { url } = await r.json();
  await page.goto(url + '04/');
  const row = page.locator('#sortie-opfor .mech-row').nth(2);
  await row.scrollIntoViewIfNeeded();
  // The zoomed view ends 40px under the row: there is no room below it there, though the window has plenty.
  const box = await row.boundingBox();
  await page.evaluate((bottom) => { Dom.visibleBox = function () { return { left: 0, top: 0, right: 1200, bottom: bottom }; }; }, box.y + box.height + 40);
  await row.locator('.mr-name').hover();
  const tip = page.locator('#pill-tip');
  await expect(tip).toBeVisible();
  await expect(tip).toHaveClass(/above/);
  const t = await tip.boundingBox();
  expect(t.y + t.height).toBeLessThanOrEqual(box.y);
});

// A pilot card's ability chips take their category's color, as the ability cards do.
test('colors ability chips by their category', async ({ page }) => {
  await newAccount(page, 'Ice Wolves');
  const r = await page.request.post('/api/aces/force', { data: { name: 'Thule Watch', campaign: 'snowblind', pvLevel: 'standard', spLevel: 'standard',
    pilots: [{ callsign: 'Steve', type: 'BM', sp: { skill: 90, edge_abilities: 60 }, abilities: ['sniper'] }, { callsign: 'Mario', type: 'CV', sp: { skill: 90, edge_abilities: 60 }, abilities: ['local_observer'] }],
    units: ['BMMadCat_Prime'].concat(Array(7).fill('SVSaviorRepairVehicle')) } });
  const { url } = await r.json();
  await page.goto(url + 'manage/');
  await expect(page.locator('.skill-chip', { hasText: 'Sniper' })).toHaveClass(/cat-attack/);
  await expect(page.locator('.skill-chip', { hasText: 'Local Observer' })).toHaveClass(/cat-indirect-fire/);
});

// A named pilot's More menu opens their service record: their totals and a line per sortie logged.
test('opens a pilot’s service record from their More menu', async ({ page }) => {
  await newAccount(page, 'Ice Wolves');
  const r = await page.request.post('/api/aces/force', { data: { name: 'Desert Rats', campaign: 'custom', pvLevel: 'standard', spLevel: 'standard',
    pilots: [{ callsign: 'Steve', type: 'BM', sp: { skill: 150 } }, { callsign: 'Mario', type: 'CV', sp: { skill: 150 } }], units: ['BMMadCat_Prime'].concat(Array(7).fill('SVSaviorRepairVehicle')) } });
  const { url, id } = await r.json();
  await page.goto(url);
  const pilots = JSON.parse(await page.locator('#aces-force').getAttribute('data-force')).pilots;
  const steveID = pilots.find((p) => p.name === 'Steve').id, mario = pilots.find((p) => p.name === 'Mario').id;
  const steve = page.locator('.pilot', { hasText: 'Steve' });
  expect((await page.request.post('/api/aces/sorties', { data: { force: id, playedOn: '2026-12-06', number: 1, name: 'Raid', win: true, primary: 1000,
    awards: [{ pilot: steveID, sp: 100, played: true, mvp: true }, { pilot: mario, sp: 50 }] } })).ok()).toBeTruthy();
  await page.reload();
  await steve.locator('details.more summary').click();
  const item = steve.getByRole('button', { name: 'Service record' });
  await expect(item).toHaveClass(/more-item/);
  await item.click();
  const dlg = page.getByRole('dialog', { name: 'Steve’s service record' });
  await expect(dlg).toBeVisible();
  await expect(dlg.locator('.aces-service-line')).toHaveCount(1);
  await expect(dlg.locator('.aces-service-line')).toContainText('Sortie 01: Raid');
  await expect(dlg.locator('.aces-service-line')).toContainText('Took part');
  await expect(dlg.locator('.aces-service-line')).toContainText('MVP');
  await expect(dlg.locator('.aces-service-line')).toContainText('+120 SP');
});

// A force's campaign chip takes its campaign's theme color: Scouring Sands' Jade Falcon green, Snowblind's Ghost Bear blue.
test('colors the campaign chip by the campaign', async ({ page }) => {
  await newAccount(page, 'Ice Wolves');
  for (const [campaign, rgb] of [['scouring_sands', 'rgb(63, 174, 122)'], ['snowblind', 'rgb(127, 182, 230)']]) {
    const r = await page.request.post('/api/aces/force', { data: { name: 'Thule Watch', campaign: campaign, pvLevel: 'standard', spLevel: 'standard',
      pilots: [{ callsign: 'Steve', type: 'BM', sp: { skill: 150 } }, { callsign: 'Mario', type: 'CV', sp: { skill: 150 } }], units: ['BMMadCat_Prime'].concat(Array(7).fill('SVSaviorRepairVehicle')) } });
    const { url } = await r.json();
    await page.goto(url + 'manage/');
    await expect(page.locator('.aces-campaign-tag')).toHaveCSS('color', rgb);
  }
});

test('critical hits reported from MekBay\u2019s dialog: listed, withdrawn, and filled in when completing', async ({ page }) => {
  await makeForce(page);
  const force = page.url().match(/\/aces\/custom\/([^/]+)\//)[1];
  const setup = await (await page.request.get('/api/aces/sortie/setup?force=' + force)).json();
  const wolf = setup.units.find((u) => u.unit === 'BMMadCat_Prime').id;
  const savior = setup.units.find((u) => u.unit === 'SVSaviorRepairVehicle').id;
  const form = new URLSearchParams({ force: force, sortie_number: '4', sortie_name: 'Tunnel Raid', book_pv: '300', players: '1', commander: 'Steve' });
  form.append('p1_units', wolf); form.append('p1_units', savior);
  form.append('p1_assign_unit', wolf); form.append('p1_assign_pilot', 'Steve');
  expect((await page.request.post('/api/aces/sortie/start', { headers: { 'Content-Type': 'application/x-www-form-urlencoded' }, data: form.toString() })).ok()).toBeTruthy();
  // Both units still in the battle; the Timber Wolf's Unit Destroyed and the Savior's Crew Stunned reported from MekBay's dialog.
  expect((await page.request.post('/__test/battle-units', { data: { [wolf]: { id: wolf }, [savior]: { id: savior } } })).ok()).toBeTruthy();
  const status = await (await page.request.get('/api/aces/sortie/status?force=' + force)).json();
  for (const [unit, kind] of [[wolf, 'unit-destroyed'], [savior, 'crew-stunned']]) {
    expect((await page.request.post('/__test/crit', { data: { url: status.url, unit: unit, kind: kind } })).status()).toBe(204);
  }
  await page.reload();
  await page.locator('#battle-lock').getByRole('button', { name: 'View sortie' }).click();
  // The Operation view lists them; the Timber Wolf is destroyed. The Savior's Crew Stunned is withdrawn.
  const op = page.locator('#deploy-dialog');
  await expect(op.locator('.op-crit')).toHaveText([/Unit Destroyed: Timber Wolf/, /Crew Stunned: Savior Repair Vehicle/]);
  await op.getByRole('button', { name: 'Withdraw the Crew Stunned of Savior Repair Vehicle' }).click();
  await expect(op.locator('.op-crit')).toHaveText([/Unit Destroyed: Timber Wolf/]);
  // Completing: the Timber Wolf is out of play, its reason chosen, so Next is open at once; then its crew is killed with no roll.
  await page.locator('#aces-complete-open').click();
  const dlg = page.locator('#aces-complete-dialog');
  await dlg.getByText('Primary objective met').waitFor();
  await dlg.locator('#aces-complete-next').click();
  const removed = dlg.locator('.aces-removed');
  await expect(removed.locator('.mech-row')).toContainText('Timber Wolf');
  await expect(removed.locator('select')).toHaveValue('crew-crit');
  await expect(dlg.locator('#aces-complete-next')).toBeEnabled();
  await dlg.locator('#aces-complete-next').click();
  await expect(dlg.locator('#aces-complete-step')).toHaveText('Salvage Checks');
  await expect(dlg.locator('.aces-complete-unit .mr-name')).toHaveText(['Timber Wolf']);
});

test('a book force may buy only from its purchase list, shown whole in the Purchase dialog', async ({ page }) => {
  await newAccount(page, 'Ghost Bears');
  const units = ['BMMadCat_Prime'].concat(Array(7).fill('SVSaviorRepairVehicle'));
  const res = await page.request.post('/api/aces/force', { data: { name: 'Ghost Bears', campaign: 'snowblind', pvLevel: 'standard', spLevel: 'standard', units: units,
    pilots: [{ callsign: 'Steve', type: 'BM', sp: { skill: 150 } }, { callsign: 'Mario', type: 'CV', sp: { skill: 150 } }] } });
  expect(res.ok()).toBeTruthy();
  const created = await res.json();
  await page.goto(created.url + 'manage/');
  // Off to begin with: the Purchase dialog searches every unit.
  await page.getByRole('button', { name: 'Settings', exact: true }).click();
  const box = page.locator('#aces-book-list');
  await expect(box).not.toBeChecked();
  await expect(page.locator('label.aces-book-list')).toHaveText('Buy only from the Snowblind purchase list');
  await box.check();
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(box).toBeHidden();
  // On: the dialog says so and lists the book's 21 units before anything is typed; typing narrows the list.
  await page.locator('#aces-buy').click();
  const dlg = page.locator('dialog.aces-purchase');
  await expect(dlg.locator('.aces-book-list-note')).toContainText('buys only from the Snowblind purchase list');
  await expect(dlg.locator('.purchase-found .mech-row')).toHaveCount(21);
  await expect(dlg.locator('.purchase-found .mech-row').first()).toContainText('Panther');
  await dlg.getByRole('searchbox').fill('cyclops');
  await expect(dlg.locator('.purchase-found .mech-row')).toHaveCount(2);
});

// Steve in the Timber Wolf, launched through the API.
async function startSortie(page, force) {
  const setup = await (await page.request.get('/api/aces/sortie/setup?force=' + force)).json();
  const wolf = setup.units.find((u) => u.unit === 'BMMadCat_Prime').id;
  const res = await page.request.post('/api/aces/sortie/start', { form: { force: force, sortie_number: '4', sortie_name: 'Tunnel Raid', book_pv: '300', players: '1',
    p1_units: wolf, p1_assign_unit: wolf, p1_assign_pilot: 'Steve', commander: 'Steve' } });
  expect(res.ok()).toBeTruthy();
  return wolf;
}

test('keeps a surviving unit\u2019s wounded crew when the Complete sortie wizard is reloaded', async ({ page }) => {
  await makeForce(page);
  const force = page.url().match(/\/aces\/custom\/([^/]+)\//)[1];
  const wolf = await startSortie(page, force);
  // One crew hit wounds Steve; the Timber Wolf fights on.
  expect((await page.request.post('/__test/battle-units', { data: { [wolf]: { id: wolf, state: { crits: [{ key: 'crew', timestamp: 1 }] } } } })).ok()).toBeTruthy();
  await page.reload();
  await page.locator('#battle-lock').getByRole('button', { name: 'View sortie' }).click();
  await page.locator('#aces-complete-open').click();
  const dlg = page.locator('#aces-complete-dialog');
  await dlg.getByRole('spinbutton', { name: 'Primary objective SP' }).fill('900');
  await dlg.locator('#aces-complete-next').click();
  await dlg.locator('#aces-complete-next').click();
  await expect(dlg.locator('#aces-complete-step')).toHaveText('Named pilots');
  const steve = dlg.locator('#aces-pilot-cards .aces-pilot-line', { hasText: 'Steve' });
  await expect(steve).toContainText('Wounded');
  const earnings = await dlg.locator('#aces-complete-earnings').textContent();
  await page.reload();
  await expect(dlg.locator('#aces-complete-step')).toHaveText('Named pilots');
  await expect(steve).toContainText('Wounded');
  await expect(dlg.locator('#aces-complete-earnings')).toHaveText(earnings);
});

test('starts a sortie in debt', async ({ page }) => {
  await makeForce(page);
  const force = page.url().match(/\/aces\/custom\/([^/]+)\//)[1];
  expect((await page.request.post('/api/aces/sorties', { data: { force: force, playedOn: '2025-12-22', number: 1, name: 'A bad day', win: true, waypoints: 20000 } })).ok()).toBeTruthy();
  await page.reload();
  await expect(page.locator('#aces-warchest')).toContainText('7,160 SP');
  await page.locator('#aces-launch').click();
  const dlg = page.locator('#deploy-dialog');
  await dlg.locator('#deploy-sortie-number').fill('2');
  await dlg.locator('#deploy-sortie-name').fill('Next');
  await dlg.locator('#deploy-sortie-pv').fill('300');
  await dlg.locator('#deploy-next').click();
  const wolf = dlg.locator('#deploy-list .deploy-unit', { hasText: 'Timber Wolf' });
  await wolf.locator('input[type=checkbox]').check();
  await dlg.locator('#deploy-pilots-list .deploy-pilot', { hasText: 'Steve' }).dragTo(wolf.locator('.deploy-slot'));
  await dlg.locator('#deploy-next').click();
  await expect(dlg.locator('#deploy-step')).toHaveText('Review your plan');
  await expect(dlg.locator('#deploy-go')).toBeEnabled();
  await dlg.locator('#deploy-go').click();
  await expect(dlg.locator('#deploy-title')).toHaveText('Sortie in progress');
});

// The Start sortie wizard's unit rows show the unit's Alpha Strike card on hover, in the configuration it will be flown in; the row still ticks its box.
test('shows a unit’s card on hover where the players pick their units', async ({ page }) => {
  await newAccount(page, 'Sand Foxes');
  const r = await page.request.post('/api/aces/force', { data: { name: 'Desert Rats', campaign: 'custom', pvLevel: 'standard', spLevel: 'standard',
    pilots: [{ callsign: 'Steve', type: 'BM', sp: { skill: 150 } }, { callsign: 'Mario', type: 'CV', sp: { skill: 150 } }], units: ['BMMadCat_Prime'].concat(Array(7).fill('SVSaviorRepairVehicle')) } });
  await page.goto((await r.json()).url);
  await page.locator('#aces-launch').click();
  const dlg = page.locator('#deploy-dialog');
  await dlg.locator('#deploy-sortie-number').fill('4');
  await dlg.locator('#deploy-sortie-name').fill('Tunnel Raid');
  await dlg.locator('#deploy-sortie-pv').fill('300');
  await dlg.locator('#deploy-next').click();
  const wolf = dlg.locator('#deploy-list .deploy-unit', { hasText: 'Timber Wolf' });
  const card = page.locator('#pill-tip .as-card');
  await wolf.locator('.mr-name').hover();
  await expect(card.locator('.tip-bv')).toHaveText('PV: 54');
  await expect(card.locator('.tip-model')).toHaveText('Prime');
  await wolf.locator('.mr-name').click();
  await expect(wolf.locator('input[type=checkbox]')).toBeChecked();
  await page.mouse.move(0, 0);
  await expect(card).toBeHidden();
  // Reconfigured, its card is the new configuration's.
  await wolf.getByRole('button', { name: 'Reconfigure' }).click();
  const swap = page.locator('#swap-dialog');
  const option = swap.locator('#swap-select option.swap-down:not([value=""]), #swap-select option.swap-same:not([value=""])').first();
  await swap.locator('#swap-select').selectOption(await option.getAttribute('value'));
  await swap.locator('#swap-apply').click();
  await expect(swap).toBeHidden();
  await wolf.locator('.mr-name').hover();
  await expect(card).toBeVisible();
  await expect(card.locator('.tip-model')).not.toHaveText('Prime');
});
