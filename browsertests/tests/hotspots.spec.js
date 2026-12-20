// Hot Spots (campaign.js): one open-ended campaign in a section of its own, whose New force wizard asks where the command starts, its faction (whose units
// the unit search offers) and its kind: the book's new command, or a Veteran Command, whose four pilots share their SP and whose units the server checks.
const { test, expect, newAccount } = require('./helpers');

test('starts a Hot Spots Veteran Command in a region', async ({ page }) => {
  await newAccount(page, 'Arthur');
  await page.goto('/');
  const section = page.locator('#hotspots-campaigns');
  await expect(page.locator('h2.section-title').last()).toHaveText('Hot Spots');
  await expect(section.locator('.card')).toHaveCount(2); // the campaign, and the star map
  await expect(section.locator('.card').last()).toHaveAttribute('href', '/starmap/');
  await section.getByRole('link', { name: /Hot Spots Mercenaries Campaign/ }).click();
  await expect(page).toHaveURL(/\/classic\/hotspots\/$/);
  await expect(page.locator('#preview-open')).toHaveCount(0); // nothing to preview: the campaign has no path

  await page.locator('#wizard-open').click();
  const wiz = page.locator('#start-wizard');
  const next = wiz.locator('#wiz-next');
  await expect(wiz.locator('#wiz-count')).toHaveText('Step 1 of 8');
  await wiz.locator('#wiz-force').fill('Henshin Tigers');
  await next.click();

  // Where it starts: nothing is chosen until the player picks.
  await expect(wiz.locator('#wiz-title')).toHaveText('Where do you start?');
  await expect(next).toBeDisabled();
  await expect(wiz.locator('#wiz-region .option-row b')).toHaveText(['Hinterlands', 'Draconis Reach']);
  await wiz.getByRole('radio', { name: /Draconis Reach/ }).click();
  // It starts at one of the region's hiring halls, which must be chosen.
  await expect(next).toBeDisabled();
  await expect(wiz.locator('#wiz-system .option-row b')).toHaveText(['Tybalt', 'Proserpina']);
  await wiz.getByRole('radio', { name: /Proserpina/ }).click();
  await expect(next).toBeEnabled();
  // Another region offers its own halls; the one chosen is dropped.
  await wiz.getByRole('radio', { name: /Hinterlands/ }).click();
  await expect(wiz.getByRole('radio', { name: /Hinterlands/ })).toHaveAttribute('aria-checked', 'true');
  await expect(wiz.locator('#wiz-system .option-row b')).toHaveText(['Kandersteg']);
  await expect(wiz.locator('#wiz-system .option-row')).toContainText('Matahari on the star map');
  await expect(next).toBeDisabled();
  await wiz.locator('#wiz-jumps').check(); // the optional Tracking Jumps rule
  await wiz.getByRole('radio', { name: /Kandersteg/ }).click();
  await next.click();

  // Its faction, or Custom, from rows (with emblems) of the backgrounds of the starting region's book; the box offers both books'.
  await expect(wiz.locator('#wiz-title')).toHaveText('Choose your faction');
  await expect(next).toBeDisabled();
  const options = wiz.locator('#wiz-faction .option-row b');
  const pick = (name) => wiz.locator('#wiz-faction .option-row', { hasText: name }).click();
  await expect(options).toHaveText(['Mercenary', 'Lyran Commonwealth', 'Clan Jade Falcon', 'Pirates', 'Custom']);
  await expect(wiz.locator('#wiz-faction .option-row img').first()).toHaveAttribute('src', '/static/faction-mercenary.png');
  await wiz.locator('#wiz-any-region').check();
  await expect(options).toHaveText(['Mercenary', 'Lyran Commonwealth', 'Clan Jade Falcon', 'Pirates', 'Draconis Combine', 'Federated Suns', 'Republic of the Sphere', 'Custom']);
  // The list scrolls on its own: the dialog keeps its height.
  const list = wiz.locator('#wiz-faction');
  expect(await list.evaluate((l) => l.scrollHeight > l.clientHeight)).toBe(true);
  await pick('Draconis Combine');
  await expect(next).toBeEnabled();
  // Unticked, a faction of the other book is no longer offered, and has to be chosen again.
  await wiz.locator('#wiz-any-region').uncheck();
  await expect(next).toBeDisabled();
  await pick('Clan Jade Falcon');
  await next.click();

  // The kind of command: nothing chosen until the player picks; each row says what it starts with.
  await expect(wiz.locator('#wiz-title')).toHaveText('What kind of command?');
  await expect(next).toBeDisabled();
  await expect(wiz.locator('#wiz-command .option-row b')).toHaveText(['New command', 'Veteran Command']);
  await expect(wiz.locator('#wiz-command .option-row').first()).toContainText('Scale 1 · up to 3,000 BV of 1–2 ’Mechs · 3,000 SP · Reputation 1 · 2 named pilots with 150 SP each');
  await wiz.getByRole('radio', { name: /Veteran Command/ }).click();
  await expect(wiz.locator('#wiz-count')).toHaveText('Step 4 of 10'); // four pilots now
  await wiz.locator('#wiz-handicap').check(); // the optional handicap rule
  // A reload keeps the region, the faction and the kind.
  await page.reload();
  await expect(wiz.locator('#wiz-title')).toHaveText('What kind of command?');
  await expect(wiz.getByRole('radio', { name: /Veteran Command/ })).toHaveAttribute('aria-checked', 'true');
  await expect(wiz.locator('#wiz-handicap')).toBeChecked();
  await wiz.locator('#wiz-back').click();
  await expect(wiz.getByRole('radio', { name: /Clan Jade Falcon/ })).toHaveAttribute('aria-checked', 'true');
  await next.click();
  await next.click();

  await expect(wiz.locator('#wiz-title')).toHaveText('How many players?');
  await next.click();
  // Four pilots share 4,000 SP: each of the first three takes a share (500 to 2,000), the last what they leave.
  const share = wiz.locator('#wiz-share');
  await expect(share).toHaveValue('1000');
  await share.fill('2500');
  await share.dispatchEvent('change');
  await wiz.locator('#wiz-name').fill('Aiko');
  await expect(wiz.locator('#wiz-hint')).toHaveText('Give this pilot 500 to 2,000 SP, in steps of 10.');
  await share.fill('1500');
  await share.dispatchEvent('change');
  await expect(wiz.locator('.alloc-remaining')).toHaveText('1500 of 1500 SP left to allocate');
  await wiz.getByRole('spinbutton', { name: 'Gunnery' }).fill('1500');
  await next.click();
  for (const name of ['Damon', 'Kenji']) {
    await wiz.locator('#wiz-name').fill(name);
    await wiz.getByRole('spinbutton', { name: 'Gunnery' }).fill('1000');
    await next.click();
  }
  await expect(wiz.locator('#wiz-share')).toHaveCount(0);
  await expect(wiz.locator('.wiz-share')).toContainText('This pilot takes the 500 SP the others leave of the 4,000.');
  await wiz.locator('#wiz-name').fill('Mira');
  await wiz.getByRole('spinbutton', { name: 'Gunnery' }).fill('500');
  await next.click();

  // The hangar: up to 12,000 BV of at most nine units, no more than two of a design, two from outside the faction's units.
  await expect(wiz.locator('#wiz-title')).toHaveText('Build your force');
  await expect(wiz.locator('#wiz-body')).toContainText('at most 9 units, 2 of them from outside your faction’s and no more than 2 of a design, up to 12,000 BV in all');
  const search = wiz.locator('#wiz-units-search');
  const found = (name) => wiz.locator('.purchase-found .mech-row', { hasText: name }).first();
  // The search offers the faction's units: Jade Falcon fields Hellbringers in the ilClan era, not Commandos.
  const filter = wiz.getByText('Only units Clan Jade Falcon fields in the ilClan era');
  await expect(filter).toBeVisible();
  await search.fill('Hellbringer');
  await found('Hellbringer').click();
  await search.fill('Commando');
  await expect(wiz.getByText('No mechs match “Commando”. Untick the box above to search every unit.')).toBeVisible();
  await filter.click(); // every unit
  await expect(found('Commando')).toBeVisible();
  for (let i = 0; i < 3; i++) await found('Commando').click();
  // Three Commandos: too many of a design, and too many from outside the faction's units.
  await expect(wiz.locator('.purchase-staged .hc-problem')).toHaveText([/^At most 2 of one design: Commando/, 'Only 2 of your units may come from outside the Clan Jade Falcon units (you have 3).']);
  await expect(next).toBeDisabled();
  await found('Commando').click({ button: 'right' });
  // The server marks the two Commandos as from outside the faction's units, which a Veteran may have.
  await expect(wiz.locator('.purchase-staged .mech-row', { hasText: 'Outside faction' })).toHaveCount(2);
  await expect(wiz.locator('.hc-summary')).toContainText('2 of 2 from outside your faction’s');
  await expect(wiz.locator('.purchase-staged .hc-problem')).toHaveCount(0);
  await expect(next).toBeEnabled();
  await next.click();

  await expect(page).toHaveURL(/\/classic\/hotspots\/1\/$/);
  await expect(page.locator('#force-overview h2')).toHaveText('Henshin Tigers');
  await expect(page.locator('#overview-standing')).toHaveText('Scale 3 · Reputation 5 · April 3151 · at Kandersteg (Matahari)'); // the region is the title's and the banner's
  await expect(page.locator('#overview-system')).toHaveAttribute('href', '/starmap/?era=3151&sys=Matahari');
  // Between the force and its contract, a star map centred on Kandersteg; a plain wheel scrolls the page, and a click on a system selects it in place, with a card that opens the full map there.
  const map = page.locator('#starmap');
  await expect(map).toHaveAttribute('data-ready', '1');
  await expect(page.locator('#starmap-inline-title')).toHaveText('Location: Kandersteg (Matahari)');
  await map.scrollIntoViewIfNeeded();
  const box = await map.boundingBox();
  const before = await page.evaluate(() => window.scrollY);
  await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
  await page.mouse.wheel(0, 150);
  await expect.poll(() => page.evaluate(() => window.scrollY)).toBeGreaterThan(before);
  const at = await map.boundingBox();
  await page.mouse.click(at.x + at.width / 2, at.y + at.height / 2); // Matahari is at the centre
  const card = page.locator('#starmap-system');
  await expect(card.locator('h2')).toHaveText('Matahari');
  await expect(card).toContainText('You are here');
  await expect(page).toHaveURL(/\/classic\/hotspots\/[^/]+\/$/); // still on the force's page
  await card.getByRole('link', { name: 'Open on the star map' }).click();
  await expect(page).toHaveURL(/\/starmap\/\?era=3151&sys=Matahari$/);
  await expect(page.locator('#starmap-system h2')).toHaveText('Matahari');
  await page.goBack();
  await expect(page.locator('.page-head .page-banner')).toHaveAttribute('src', '/classic/hotspots/images/hinterlands-banner.jpg');
  await expect(page.locator('.overview-warchest').last()).toContainText('6,000 SP');
  await expect(page.locator('h2', { hasText: 'Scenarios' })).toHaveCount(0);

  // With the handicap rule, Manage shows the pilots' handicaps (Gunnery 1: 48; Gunnery 2: 28; Gunnery 3: 12) and their average, rounded up.
  await page.goto('/classic/hotspots/1/manage/');
  await expect(page.locator('#overview-handicap .aces-stat-value')).toHaveText('29');
  await expect(page.locator('.pilot-handicap .pilot-mvp-value')).toHaveText(['48', '28', '28', '12']);
});

// Moves a range input as a drag does: sets its value and fires input.
async function slide(locator, value) {
  await locator.evaluate((e, v) => { e.value = v; e.dispatchEvent(new Event('input', { bubbles: true })); }, String(value));
}

// A command's contract life cycle on its force page (contracts.js): Sign contract negotiates the terms as they are set (one step per Scale, sacrifices, then
// Reputation), Next month pays maintenance and collects Base Pay, End contract records a victory, and the contract moves to the earlier ones.
test('signs a contract, moves on a month and ends it in victory', async ({ page }) => {
  await newAccount(page, 'Arthur');
  const start = await page.request.post('/api/campaign/start', { form: {
    campaign: 'hotspots', force_name: 'Henshin Tigers', command: 'standard', region: 'Draconis Reach', system: 'Tybalt', faction: 'Mercenary', unit: 'BMKoshi_E', players: '1',
    pilot0_name: 'Aiko', pilot0_gunnery: '90', pilot0_edge_tokens: '60', pilot1_name: 'Damon', pilot1_gunnery: '90', pilot1_edge_tokens: '60',
  } });
  expect(start.ok()).toBeTruthy();
  await page.goto('/classic/hotspots/1/');
  const box = page.locator('#hotspots-contract');
  await expect(page.locator('#starmap-date')).toHaveText('Date April 3151'); // the campaign month, over the map's corner
  await expect(box).toContainText('No contract in force.');

  await box.locator('#contract-sign').click();
  const dlg = page.locator('dialog.contract-sign');
  const sign = dlg.getByRole('button', { name: 'Sign contract' });
  await expect(sign).toBeDisabled(); // no name, type or destination yet
  await dlg.locator('#contract-system').fill('Atlantis');
  await expect(dlg.locator('#contract-trip')).toHaveText('There is no system called Atlantis on the map in 3151.');
  await dlg.locator('#contract-system').fill('tikonov');
  await expect(dlg.locator('#contract-trip')).toHaveText('The command moves to Tikonov.'); // no Tracking Jumps: the generic transport
  await dlg.locator('#contract-name').fill('Operation Sundown');
  await dlg.locator('#contract-employer').fill('Federated Suns');
  await dlg.locator('#contract-kind').selectOption('Raid');
  // The pool: Reputation 1 at Scale 1, nothing given up yet.
  const power = dlg.locator('#contract-power .contract-power-left');
  await expect(power).toHaveText('1 of 1 step to raise left');
  // Base Pay up with the keyboard: one step (the Reputation), then the slider stops: one step per Scale at most.
  const basePay = dlg.locator('#agreed-base_pay');
  await basePay.focus();
  await page.keyboard.press('ArrowRight');
  await page.keyboard.press('ArrowRight');
  await expect(basePay).toHaveValue('8');
  await expect(power).toHaveText('0 of 1 step to raise left');
  await expect(dlg.locator('.contract-term', { hasText: 'Base Pay' })).toContainText('110%+1');
  // At Scale 2: Support down 2 steps (Straight/100% to /80%) pays for Salvage up 1; Salvage can't go further, out of power.
  await dlg.locator('#contract-scale').selectOption('2');
  await expect(power).toHaveText('0 of 1 step to raise left'); // Reputation 1 is all there is (the cap, 2 × Scale, is 4), spent on Base Pay
  await slide(dlg.locator('#agreed-salvage'), 10);
  await expect(dlg.locator('#agreed-salvage')).toHaveValue('8'); // nothing left after Base Pay
  // The yellow tail stays at the knob, not where the drag went.
  expect(await dlg.locator('#agreed-salvage').evaluate((e) => e.style.getPropertyValue('--val'))).toBe(await dlg.locator('#agreed-salvage').evaluate((e) => String((e.value - e.min) / (e.max - e.min))));
  await slide(dlg.locator('#agreed-support'), 6);
  await expect(power).toHaveText('1 of 2 steps to raise left');
  await slide(dlg.locator('#agreed-salvage'), 10);
  await expect(dlg.locator('#agreed-salvage')).toHaveValue('9'); // stopped where the power ran out
  await expect(power).toHaveText('0 of 2 steps to raise left');
  // Dragged down with the mouse across Command's dashes, the step only ever comes down (it once bounced between Liaison and Independent).
  const command = dlg.locator('#agreed-command');
  await command.scrollIntoViewIfNeeded();
  const cb = await command.boundingBox();
  await page.mouse.move(cb.x + cb.width - 8, cb.y + cb.height / 2);
  await page.mouse.down();
  const seen = [];
  for (let i = 1; i <= 30; i++) {
    await page.mouse.move(cb.x + cb.width - 8 - i * (cb.width * 0.6) / 30, cb.y + cb.height / 2);
    seen.push(+(await command.inputValue()));
  }
  await page.mouse.up();
  expect(seen.every((v, i) => i === 0 || v <= seen[i - 1])).toBeTruthy();
  expect(seen[seen.length - 1]).toBe(7); // House
  await slide(command, 11);
  // Command: Independent (11) pulled onto the dash next to it (10) stays; onto the one by Liaison (9), it is Liaison (8): 3 steps, the odd one paying for nothing.
  await slide(dlg.locator('#agreed-command'), 10);
  await expect(dlg.locator('#agreed-command')).toHaveValue('11');
  await slide(dlg.locator('#agreed-command'), 9);
  await expect(dlg.locator('#agreed-command')).toHaveValue('8');
  await expect(dlg.locator('.contract-term', { hasText: 'Command' })).toContainText('Liaison−3');
  await expect(power).toHaveText('1 of 3 steps to raise left'); // a second sacrifice
  await slide(dlg.locator('#agreed-command'), 11); // back to its offer
  await expect(power).toHaveText('0 of 2 steps to raise left');
  // Transport covered in full; April's maintenance (1,000) and Base Pay (1,100).
  await expect(dlg.locator('#contract-money')).toContainText('3,000 → 3,100 SP');
  await sign.click();

  await expect(box.locator('#contract-active .contract-name')).toHaveText('Operation Sundown');
  await expect(box.locator('#contract-active')).toContainText('Month 1 of 3');
  await expect(box.locator('#contract-active .contract-terms')).toContainText('110% (offered 100%)');
  await expect(box.locator('#contract-active .contract-trip')).toHaveText('On Tikonov (from Tybalt)');
  await expect(page.locator('#starmap-inline-title')).toHaveText('Location: Tikonov');
  await expect(page.locator('.overview-warchest').last()).toContainText('3,100 SP');

  await box.locator('#contract-next').click();
  const confirm = page.locator('dialog.confirm-dialog');
  await expect(confirm.locator('#confirm-title')).toHaveText('Move on to May 3151?');
  await expect(confirm).toContainText('3,100 → 3,200 SP');
  await confirm.getByRole('button', { name: 'Next month' }).click();
  await expect(box.locator('#contract-active')).toContainText('Month 2 of 3');
  await expect(page.locator('#starmap-date')).toHaveText('Date May 3151');

  await box.locator('#contract-end').click();
  const end = page.locator('dialog.contract-dialog');
  await expect(end).toContainText('still has 1 month to run');
  await end.getByRole('radio', { name: /Victory/ }).check();
  await expect(end.locator('#contract-return')).toBeChecked(); // signed at Tybalt's hiring hall: the trip back is included
  await end.getByRole('button', { name: 'End contract' }).click();
  await expect(box).toContainText('No contract in force.');
  await expect(page.locator('#starmap-inline-title')).toHaveText('Location: Tybalt');
  await expect(box.locator('#contract-past li')).toHaveCount(1);
  await expect(box.locator('#contract-past li')).toContainText('Operation Sundown');
  await expect(box.locator('#contract-past .outcome-victory')).toHaveText('Victory');
  await expect(page.locator('#overview-standing')).toContainText('Reputation 2');
});

// With Tracking Jumps, Sign contract plots the route to the destination as it is chosen and charges it: (50 SP + 50 SP per jump) × Scale, less what the
// transportation term covers.
test('charges the jumps to the contract\'s system for a command that tracks jumps', async ({ page }) => {
  await newAccount(page, 'Arthur');
  const start = await page.request.post('/api/campaign/start', { form: {
    campaign: 'hotspots', force_name: 'Henshin Tigers', command: 'standard', region: 'Draconis Reach', system: 'Tybalt', jumps: '1', faction: 'Mercenary', unit: 'BMKoshi_E', players: '1',
    pilot0_name: 'Aiko', pilot0_gunnery: '90', pilot0_edge_tokens: '60', pilot1_name: 'Damon', pilot1_gunnery: '90', pilot1_edge_tokens: '60',
  } });
  expect(start.ok()).toBeTruthy();
  await page.goto('/classic/hotspots/1/');
  const box = page.locator('#hotspots-contract');
  await box.locator('#contract-sign').click();
  const dlg = page.locator('dialog.contract-sign');
  await dlg.locator('#contract-name').fill('Le Blanc Garrison');
  await dlg.locator('#contract-kind').selectOption('Garrison');
  await expect(dlg.locator('#contract-money')).toContainText('Choose the destination');
  await dlg.locator('#contract-system').fill('Tikonov');
  await expect(dlg.locator('#contract-trip')).toContainText(/^1 jump from Tybalt · [\d.]+ LY · under a month$/);
  // Transportation offered at 75%: the command pays a quarter of (50 + 50) SP, 25 SP.
  await dlg.locator('#offered-transport').selectOption({ label: '75%' });
  await expect(dlg.locator('#contract-money')).toContainText('Transport, your share (1 jump)');
  await expect(dlg.locator('#contract-money')).toContainText('−25 SP');
  await dlg.getByRole('button', { name: 'Sign contract' }).click();
  await expect(box.locator('#contract-active .contract-trip')).toHaveText('On Tikonov (from Tybalt, 1 jump)');
  await expect(page.locator('.overview-warchest').last()).toContainText('2,975 SP');
});
