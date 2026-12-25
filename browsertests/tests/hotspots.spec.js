// Hot Spots (campaign.js): one open-ended campaign in a section of its own, whose New force wizard asks where the command starts, its faction (whose units
// the unit search offers) and its kind: the book's new command, or a Veteran Command, whose four pilots share their SP and whose units the server checks.
const { test, expect, newAccount, unit, setHangar, setBattle } = require('./helpers');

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
  await wiz.getByRole('button', { name: 'Random name' }).click();
  await expect(wiz.locator('#wiz-force')).not.toHaveValue('');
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
  await expect(wiz.locator('#wiz-faction .option-row img').first()).toHaveAttribute('src', /^\/static\/faction-mercenary\.png\?v=[0-9a-f]{16}$/);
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
  // 'Mech Commander is the default: 3,500 BV to start; Battlefield Support Points, opted into, 500 less.
  await expect(wiz.locator('#wiz-command .option-row').first()).toContainText('Scale 1 · up to 3,500 BV of 1–2 ’Mechs · 3,000 SP · Reputation 1 · 2 named pilots with 150 SP each');
  await wiz.locator('#wiz-bsp').check();
  await expect(wiz.locator('#wiz-command .option-row').first()).toContainText('Scale 1 · up to 3,000 BV of 1–2 ’Mechs');
  await wiz.locator('#wiz-bsp').uncheck();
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
  await expect(wiz.locator('#wiz-body')).toContainText('at most 9 units, 2 of them from outside your faction’s and no more than 2 of a design, up to 13,500 BV in all');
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
  // The search finds battle armor named Commando too: the 'Mech is the row with no battle armor in its name.
  const commando = wiz.locator('.purchase-found .mech-row', { hasText: 'Commando' }).filter({ hasNotText: 'Battle Armor' }).first();
  await expect(commando).toBeVisible();
  for (let i = 0; i < 3; i++) await commando.click();
  // Three Commandos: too many of a design, and too many from outside the faction's units.
  await expect(wiz.locator('.purchase-staged .hc-problem')).toHaveText([/^At most 2 of one design: Commando/, 'Only 2 of your units may come from outside the Clan Jade Falcon units (you have 3).']);
  await expect(next).toBeDisabled();
  await commando.click({ button: 'right' });
  // The server marks the two Commandos as from outside the faction's units, which a Veteran may have.
  await expect(wiz.locator('.purchase-staged .mech-row', { hasText: 'Outside faction' })).toHaveCount(2);
  await expect(wiz.locator('.hc-summary')).toContainText('2 of 2 from outside your faction’s');
  await expect(wiz.locator('.purchase-staged .hc-problem')).toHaveCount(0);
  await expect(next).toBeEnabled();
  // Under 'Mech Commander the search offers combat vehicles and battle armor too.
  await search.fill('Drillson');
  await expect(found('Drillson')).toBeVisible();
  // What the force leaves of its starting BV goes into the warchest, 1 SP a BV.
  await expect(wiz.locator('#wiz-body')).toContainText('Each BV you leave unspent adds 1 SP to your warchest.');
  const num = (s) => Number(s.replace(/,/g, ''));
  const spent = num((await wiz.locator('.hc-summary').textContent()).match(/([\d,]+) of 13,500 BV/)[1]);
  const warchest = (6000 + 13500 - spent).toLocaleString('en-US');
  await expect(wiz.locator('.wiz-warchest')).toHaveText(warchest + ' SP warchest (' + (13500 - spent).toLocaleString('en-US') + ' from unspent BV)');
  await next.click();

  await expect(page).toHaveURL(/\/classic\/hotspots\/1\/$/);
  await expect(page.locator('#force-overview h2')).toHaveText('Henshin Tigers');
  await expect(page.locator('#overview-standing')).toHaveText('Scale 3 · Reputation 5 · April 3151'); // the region is the title's and the banner's, the system the map's
  await expect(page.locator('#starmap-inline-title')).toHaveText('Location: Kandersteg (Matahari)');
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
  await expect(page.locator('.page-head .page-banner')).toHaveAttribute('src', /^\/classic\/hotspots\/images\/hinterlands-banner\.jpg(\?v=[0-9a-f]{16})?$/);
  await expect(page.locator('.overview-warchest').last()).toContainText(warchest + ' SP');
  await expect(page.locator('h2', { hasText: 'Scenarios' })).toHaveCount(0);

  // With the handicap rule, Manage shows the pilots' handicaps (Gunnery 1: 48; Gunnery 2: 28; Gunnery 3: 12) and their average, rounded up.
  await page.goto('/classic/hotspots/1/manage/');
  await expect(page.locator('#overview-handicap .aces-stat-value')).toHaveText('29');
  await expect(page.locator('.pilot-handicap .pilot-mvp-value')).toHaveText(['48', '28', '28', '12']);
});

// Rolls the Terrain step's dice one after another (each roll says which comes next) until Next opens.
async function rollTerrain(prep) {
  const open = prep.locator('#track-terrain .dice-roll:enabled, #track-terrain .terrain-final').first();
  for (let i = 0; i < 10; i++) {
    await expect(open).toBeVisible();
    if (await prep.locator('#track-terrain .terrain-final').count()) break;
    await prep.locator('#track-terrain .dice-roll:enabled').first().click();
  }
  await expect(prep.locator('#track-terrain .terrain-final')).toBeVisible();
}

// Walks Prepare track's wizard to its end: each step's Next, rolling whatever Complications dice are waiting, then the Review's Prepare track. Anything a test
// sets on a step (the hires of Special rules) is done by the caller first, by passing a function for that step's name.
async function walkPrepare(prep, steps = {}) {
  for (let i = 0; i < 6; i++) {
    const title = await prep.locator('h2').textContent();
    const step = title.split('·')[1].trim();
    if (steps[step]) await steps[step]();
    if (step === 'Complications') {
      for (const btn of await prep.locator('.dice-roll:enabled').all()) await btn.click();
      await expect(prep.locator('.dice-check.sealed')).not.toHaveCount(0);
    }
    if (step === 'Terrain') await rollTerrain(prep);
    if (step === 'Review') { await prep.locator('#track-prepare-go').click(); return; }
    await prep.locator('#track-next').click();
  }
}

// Moves a range input as a drag does: sets its value and fires input.
async function slide(locator, value) {
  await locator.evaluate((e, v) => { e.value = v; e.dispatchEvent(new Event('input', { bubbles: true })); }, String(value));
}

// A command's contract life cycle on its force page (contracts.js): Find a contract shows the contracts on offer as cards in a dialog (the hall's random
// offer first, then the region's hot spots); Negotiate opens Sign contract on a contract's offered terms, negotiated as they are set (one step per Scale, sacrifices, then Reputation); Next month
// pays maintenance and collects Base Pay, End contract records a victory, the contract moves to the earlier ones and its hot spot is greyed.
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
  await expect(box.locator('#contract-idle')).toContainText('Not under contract');
  await expect(box.locator('#contract-idle .contract-idle-cost')).toHaveText('Waiting at Tybalt · maintenance 100 SP a month (the hiring hall’s reduced rate: 6 months of it left)');
  // Find a contract, beside Next month, opens the cards: Tybalt's random offer of the month first, then the Draconis Reach's hot spots, none of the
  // Hinterlands'.
  const finder = page.locator('dialog.contract-offers-dialog');
  await box.locator('#contract-find').click();
  const random = finder.locator('#contract-offers .contract-offer').first();
  await expect(random).toHaveClass(/contract-offer-random/);
  await expect(random.locator('.contract-offer-tag')).toHaveText('Random contract · monthly');
  await expect(random).toContainText('Dobless Information Services, Tybalt hiring hall');
  await expect(finder.getByRole('button', { name: 'Close' })).toBeInViewport();
  await expect(finder.locator('#contract-offers .contract-offer').nth(1)).toHaveAttribute('data-offer', 'achernar');
  const leBlanc = finder.locator('.contract-offer[data-offer="le_blanc"]');
  await expect(leBlanc.locator('h3')).toHaveText('Le Blanc');
  await expect(leBlanc.locator('.contract-offer-side')).toHaveCount(2);
  await expect(leBlanc).toContainText('Base Pay 100% · Command Liaison · Salvage Exchange · Support Battle/10% · Transportation 50%');
  await expect(finder.locator('.contract-offer[data-offer="alyina"]')).toHaveCount(0);
  // Dahar Garrison's Command isn't negotiable: its slider is fixed. Negotiate swaps the list for the Sign dialog.
  await finder.locator('[data-contract="105112A"]').click();
  await expect(finder).toHaveCount(0);
  let dlg = page.locator('dialog.contract-sign');
  await expect(dlg.locator('#agreed-command')).toBeDisabled();
  // Back returns to the list with Dahar picked.
  await dlg.getByRole('button', { name: 'Back' }).click();
  await expect(finder.locator('.contract-offer[data-offer="dahar"]')).toHaveClass(/picked/);

  await leBlanc.locator('[data-contract="124704A"]').click();
  dlg = page.locator('dialog.contract-sign');
  await expect(dlg.locator('h2')).toHaveText('Sign Operation Sundown');
  await expect(dlg.locator('#contract-trip')).toHaveText('The command moves to Le Blanc.'); // no Tracking Jumps: the generic transport
  await expect(dlg.locator('#offered-salvage')).toHaveText('Exchange');
  const sign = dlg.getByRole('button', { name: 'Sign contract' });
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
  // At Scale 2: Support down 2 steps (Battle/10% to Straight/90%) pays for Salvage up 1; Salvage can't go further, out of power.
  await dlg.locator('#contract-scale').selectOption('2');
  await expect(power).toHaveText('0 of 1 step to raise left'); // Reputation 1 is all there is (the cap, 2 × Scale, is 4), spent on Base Pay
  await slide(dlg.locator('#agreed-salvage'), 6);
  await expect(dlg.locator('#agreed-salvage')).toHaveValue('3'); // nothing left after Base Pay
  // The yellow tail stays at the knob, not where the drag went.
  expect(await dlg.locator('#agreed-salvage').evaluate((e) => e.style.getPropertyValue('--val'))).toBe(await dlg.locator('#agreed-salvage').evaluate((e) => String((e.value - e.min) / (e.max - e.min))));
  await slide(dlg.locator('#agreed-support'), 7);
  await expect(power).toHaveText('1 of 2 steps to raise left');
  await slide(dlg.locator('#agreed-salvage'), 6);
  await expect(dlg.locator('#agreed-salvage')).toHaveValue('4'); // stopped where the power ran out
  await expect(power).toHaveText('0 of 2 steps to raise left');
  // Dragged down with the mouse from Liaison across Command's dashes, the step only ever comes down (it once bounced between steps).
  const command = dlg.locator('#agreed-command');
  await command.scrollIntoViewIfNeeded();
  const cb = await command.boundingBox();
  const from = cb.x + 8 + (cb.width - 16) * (8 - 3) / (11 - 3);
  await page.mouse.move(from, cb.y + cb.height / 2);
  await page.mouse.down();
  const seen = [];
  for (let i = 1; i <= 30; i++) {
    await page.mouse.move(from - i * (from - cb.x) / 30, cb.y + cb.height / 2);
    seen.push(+(await command.inputValue()));
  }
  await page.mouse.up();
  expect(seen.every((v, i) => i === 0 || v <= seen[i - 1])).toBeTruthy();
  expect(seen[seen.length - 1]).toBe(3); // Integrated
  await expect(dlg.locator('.contract-term', { hasText: 'Command' })).toContainText('Integrated−5');
  await expect(power).toHaveText('1 of 3 steps to raise left'); // a second sacrifice
  await slide(command, 8); // back to its offer
  await expect(power).toHaveText('0 of 2 steps to raise left');
  // Half the transport (300) and April's Base Pay (1,100); April's maintenance was paid as the command began.
  await expect(dlg.locator('#contract-money')).toContainText('5,503 → 6,303 SP');
  await sign.click();

  await expect(box.locator('#contract-active .contract-name')).toHaveText('Operation Sundown');
  await expect(box.locator('#contract-active')).toContainText('Month 1 of 3');
  await expect(box.locator('#contract-active .contract-idle-stamp b')).toHaveText('Under contract');
  await expect(box.locator('#contract-schedule li')).toHaveCount(2); // a hot spot's: its brief's schedule
  await expect(box.locator('#contract-schedule li').first()).toContainText('Objective Raid');
  await expect(box.locator('#contract-active .contract-terms')).toContainText('110% (offered 100%)');
  await expect(box.locator('#contract-active .contract-trip')).toHaveText('On Le Blanc (from Tybalt)');
  await expect(page.locator('#starmap-inline-title')).toHaveText('Location: Le Blanc');
  await expect(page.locator('.overview-warchest').last()).toContainText('6,303 SP');
  await expect(box.locator('#contract-find')).toHaveCount(0); // no offers while under contract

  await box.locator('#contract-next').click();
  const confirm = page.locator('dialog.confirm-dialog');
  await expect(confirm.locator('#confirm-title')).toHaveText('Move on to May 3151?');
  await expect(confirm).toContainText('6,303 → 6,403 SP');
  await confirm.getByRole('button', { name: 'Next month' }).click();
  await expect(box.locator('#contract-active')).toContainText('Month 2 of 3');
  await expect(page.locator('#starmap-date')).toHaveText('Date May 3151');

  // Guided: no End contract by hand. Month 3 holds its first track, so Next month is only offered while none is due, and the last track fought completes it.
  await expect(box.locator('#contract-end')).toHaveCount(0);
  await expect(box.locator('#contract-next')).toHaveAttribute('title', /Track 1, Objective Raid, is in month 3 of the contract/);
  await box.locator('#contract-next').click();
  await page.locator('dialog.confirm-dialog').getByRole('button', { name: 'Next month' }).click();
  await expect(box.locator('#contract-active')).toContainText('Month 3 of 3');
  await expect(box.locator('#contract-next')).toHaveCount(0); // a track is to be fought this month
  await expect(box.locator('#track-prepare')).toBeVisible();
  // Both tracks fought (recorded here), the tracks are over: Complete contract is the one step, and the brief gives the victory.
  expect((await page.request.post('/__test/fought', { data: { results: ['successful', 'successful'] } })).ok()).toBeTruthy();
  await page.goto('/classic/hotspots/1/');
  await expect(box.locator('#track-prepare')).toHaveCount(0);
  await box.locator('#contract-complete').click();
  const end = page.locator('dialog.contract-dialog');
  await expect(end).toContainText('the contract is a victory');
  await expect(end.locator('#contract-return')).toHaveCount(0); // a hot spot's contract: no trip back (only a hall's random contract has one)
  await end.getByRole('button', { name: 'Complete contract' }).click();
  await expect(box.locator('#contract-idle')).toContainText('Not under contract');
  await expect(page.locator('#starmap-inline-title')).toHaveText('Location: Le Blanc'); // it stays where the contract was
  await expect(box.locator('#contract-past li')).toHaveCount(1);
  await expect(box.locator('#contract-past li')).toContainText('Operation Sundown');
  await expect(box.locator('#contract-past .outcome-victory')).toHaveText('Victory');
  await expect(page.locator('#overview-standing')).toContainText('Reputation 2');
  // Le Blanc is done: greyed, with what came of it, and no Negotiate.
  await box.locator('#contract-find').click();
  await expect(leBlanc).toHaveClass(/done/);
  await expect(leBlanc.locator('.contract-offer-done')).toHaveText('Taken: Operation Sundown, a victory, June 3151');
  await expect(leBlanc.getByRole('button', { name: 'Negotiate' })).toHaveCount(0);
});

// With Tracking Jumps, the cards say how far each hot spot is, and Sign contract plots the route to the contract's system (on a star map beside the terms) and
// charges it: (50 SP + 50 SP per
// jump) × Scale, less what the transportation term covers.
test('charges the jumps to the contract\'s system for a command that tracks jumps', async ({ page }) => {
  await newAccount(page, 'Arthur');
  const start = await page.request.post('/api/campaign/start', { form: {
    campaign: 'hotspots', force_name: 'Henshin Tigers', command: 'standard', region: 'Draconis Reach', system: 'Tybalt', jumps: '1', faction: 'Mercenary', unit: 'BMKoshi_E', players: '1',
    pilot0_name: 'Aiko', pilot0_gunnery: '90', pilot0_edge_tokens: '60', pilot1_name: 'Damon', pilot1_gunnery: '90', pilot1_edge_tokens: '60',
  } });
  expect(start.ok()).toBeTruthy();
  await page.goto('/classic/hotspots/1/');
  const box = page.locator('#hotspots-contract');
  await box.locator('#contract-find').click();
  const leBlanc = page.locator('dialog.contract-offers-dialog .contract-offer[data-offer="le_blanc"]');
  await expect(leBlanc.locator('.contract-offer-where')).toContainText(/\d+ jumps away/);
  // Beside the list, a map of the picked contract's jump route: the month's offer's at first, then the card clicked.
  const offersMap = page.locator('dialog.contract-offers-dialog .contract-offers-map');
  await expect(offersMap).toHaveAttribute('data-ready', '1');
  await expect(page.locator('dialog.contract-offers-dialog .contract-offer').first()).toHaveClass(/picked/);
  await leBlanc.locator('h3').click();
  await expect(leBlanc).toHaveClass(/picked/);
  await expect(offersMap).toHaveAttribute('data-to', 'Le Blanc');
  await expect(offersMap.locator('canvas')).toHaveAttribute('aria-label', 'The jump route from Tybalt to Le Blanc');
  const n0 = +(await leBlanc.locator('.contract-offer-where').textContent()).match(/(\d+) jumps away/)[1];
  await expect(offersMap).toHaveAttribute('data-jumps', String(n0));
  await leBlanc.locator('[data-contract="124704B"]').click(); // Le Blanc Garrison: Transportation 50%
  const dlg = page.locator('dialog.contract-sign');
  const trip = dlg.locator('#contract-trip');
  await expect(trip).toContainText(/^\d+ jumps from Tybalt · [\d.]+ LY · /);
  const n = +(await trip.textContent()).match(/^(\d+) jumps/)[1];
  const share = Math.ceil((50 + 50 * n) / 2);
  // Beside the terms, a star map of the same route, framed to fit.
  const map = dlg.locator('.contract-sign-map');
  await expect(map).toHaveAttribute('data-ready', '1');
  await expect(map).toHaveAttribute('data-jumps', String(n));
  await expect(map.locator('canvas')).toHaveAttribute('aria-label', 'The jump route from Tybalt to Le Blanc');
  await expect(dlg.locator('#contract-money')).toContainText('Transport, your share (' + n + ' jumps)');
  await expect(dlg.locator('#contract-money')).toContainText('−' + share + ' SP');
  // 4 jumps or more take months of travel: April pays Base Pay at the 50% transportation term (250 SP), for a third of the 3 months at most.
  const travel = Math.floor(n / 4), first = travel ? 250 : 500;
  if (travel) await expect(dlg.locator('#contract-money')).toContainText(travel + (travel === 1 ? ' month' : ' months') + ' of travel');
  await expect(dlg.locator('#contract-money')).toContainText('5,503 → ' + (5503 - share + first).toLocaleString('en-US') + ' SP');
  await dlg.getByRole('button', { name: 'Sign contract' }).click();
  await expect(page.locator('.overview-warchest').last()).toContainText((5503 - share + first).toLocaleString('en-US') + ' SP');
  expect(travel).toBeGreaterThan(0);
  // Signing sets out: the command is still at Tybalt, the map drawing its route on, and the month's button is Travel.
  await expect(box.locator('#contract-active .contract-trip')).toHaveText('En route to Le Blanc (from Tybalt, ' + n + ' jumps)');
  await expect(box.locator('#contract-active .contract-travelling')).toContainText('Travelling: ' + travel + (Number(travel) === 1 ? ' month' : ' months') + ' · then ');
  await expect(page.locator('#starmap-inline-title')).toHaveText('En route to Le Blanc');
  await expect(page.locator('#starmap')).toHaveAttribute('data-jumps', String(n));
  // Travel is the whole trip at once: each month's pay and maintenance listed, then the totals.
  await box.locator('#contract-next').filter({ hasText: 'Travel' }).click();
  const confirm = page.locator('dialog.confirm-dialog');
  await expect(confirm.locator('#confirm-title')).toHaveText('Travel to Le Blanc?');
  await expect(confirm).toContainText('May 3151: arrives at Le Blanc');
  await expect(confirm).toContainText('−500 SP');
  await confirm.getByRole('button', { name: 'Travel' }).click();
  await expect(confirm).toHaveCount(0);
  await expect(page.locator('#starmap-inline-title')).toHaveText('Location: Le Blanc');
  await expect(box.locator('#contract-active .contract-trip')).toHaveText('On Le Blanc (from Tybalt, ' + n + ' jumps)');
  await expect(box.locator('#contract-next')).toHaveText('Next month');
});

// Signing a hiring hall's random contract rolls its tracks: the contract card lists them month by month, each with the command's role (or none at all).
test('rolls a random contract\'s tracks when it is signed', async ({ page }) => {
  await newAccount(page, 'Arthur');
  const start = await page.request.post('/api/campaign/start', { form: {
    campaign: 'hotspots', force_name: 'Henshin Tigers', command: 'standard', region: 'Draconis Reach', system: 'Tybalt', faction: 'Mercenary', unit: 'BMKoshi_E', players: '1',
    pilot0_name: 'Aiko', pilot0_gunnery: '90', pilot0_edge_tokens: '60', pilot1_name: 'Damon', pilot1_gunnery: '90', pilot1_edge_tokens: '60',
  } });
  expect(start.ok()).toBeTruthy();
  await page.goto('/classic/hotspots/1/');
  const box = page.locator('#hotspots-contract');
  await box.locator('#contract-find').click();
  await page.locator('dialog.contract-offers-dialog .contract-offer-random').getByRole('button', { name: 'Negotiate' }).click();
  await page.locator('dialog.contract-sign').getByRole('button', { name: 'Sign contract' }).click();
  const tracks = box.locator('#contract-tracks');
  await expect(tracks.locator('h4')).toHaveText('Tracks');
  const rows = tracks.locator('.contract-track-list li');
  if (await rows.count()) {
    await expect(rows.first().locator('.contract-track-role')).toHaveText(/^(Attacker|Defender)$/);
    await expect(rows.first().locator('.contract-track-month')).toHaveText(/^(April|May|June|July|August|September) 3151$/);
  } else {
    await expect(tracks).toContainText('None: the contract passes without a fight.');
  }
});

// Between contracts the command waits at a hiring hall on its reduced maintenance, or travels: the Travel dialog lists the region's other halls and Sea Fox
// ports (the route on the map beside them) and, from a port, Clan Sea Fox's passages to the other region; a journey of months makes the panel En route, and
// Travel takes it there at once.
test('travels between contracts', async ({ page }) => {
  await newAccount(page, 'Arthur');
  const start = await page.request.post('/api/campaign/start', { form: {
    campaign: 'hotspots', force_name: 'Henshin Tigers', command: 'standard', region: 'Draconis Reach', system: 'Tybalt', jumps: '1', faction: 'Mercenary', unit: 'BMKoshi_E', players: '1',
    pilot0_name: 'Aiko', pilot0_gunnery: '90', pilot0_edge_tokens: '60', pilot1_name: 'Damon', pilot1_gunnery: '90', pilot1_edge_tokens: '60',
  } });
  expect(start.ok()).toBeTruthy();
  await page.goto('/classic/hotspots/1/');
  const box = page.locator('#hotspots-contract');
  await expect(box.locator('#contract-idle .contract-idle-cost')).toContainText('maintenance 100 SP a month (the hiring hall’s reduced rate: 6 months of it left)');
  await box.locator('#contract-travel').click();
  const dlg = page.locator('dialog.contract-travel-dialog');
  const map = dlg.locator('.contract-offers-map');
  await expect(map).toHaveAttribute('data-ready', '1');
  const proserpina = dlg.locator('.contract-travel-option[data-to="Proserpina"]');
  await expect(proserpina.locator('.contract-offer-tag')).toHaveText('Hiring hall');
  await expect(proserpina.locator('.contract-offer-where')).toContainText(/^\d+ jumps · /);
  const express = dlg.locator('.contract-travel-option[data-to="Stonarboi:express"]');
  await expect(express.locator('h3')).toHaveText('Almotacen (Stonarboi)');
  await expect(express.locator('.contract-travel-cost')).toHaveText('Passage 2,500 SP · Scale 1, the largest the force fills');
  await expect(proserpina.locator('.contract-travel-cost')).toContainText(/^Transport [\d,]+ SP · 50 SP \+ 50 SP a jump, × Scale 1$/);
  await proserpina.locator('h3').click();
  await expect(map).toHaveAttribute('data-to', 'Proserpina');
  await express.locator('h3').click();
  await expect(map).toHaveAttribute('data-to', 'Tybalt'); // a passage to the other region: no jump route
  await express.getByRole('button', { name: 'Travel' }).click();
  const confirm = page.locator('dialog.confirm-dialog');
  await expect(confirm.locator('#confirm-title')).toHaveText('Book the express passage to Almotacen (Stonarboi)?');
  await expect(confirm).toContainText('5,503 → 3,003 SP');
  await confirm.getByRole('button', { name: 'Travel' }).click();
  await expect(box.locator('#contract-idle')).toContainText('En route');
  await expect(box.locator('#contract-idle .contract-idle-cost')).toHaveText('Clan Sea Fox express passage to Almotacen (Stonarboi), in the Hinterlands · month 1 of 3');
  await expect(page.locator('#starmap-inline-title')).toHaveText('En route to Almotacen (Stonarboi)');
  await expect(box.locator('#contract-find')).toHaveCount(0);
  await box.locator('#contract-next').filter({ hasText: 'Travel' }).click();
  await expect(confirm.locator('#confirm-title')).toHaveText('Travel to Almotacen (Stonarboi)?');
  await expect(confirm).toContainText('arrives at Almotacen (Stonarboi)');
  await expect(confirm).toContainText('Maintenance, 3 months');
  await confirm.getByRole('button', { name: 'Travel' }).click();
  await expect(page.locator('#starmap-inline-title')).toHaveText('Location: Almotacen (Stonarboi)');
  await expect(page.locator('h1')).toContainText('Hinterlands'); // now in the other region
});

// A Hot Spots command buys from its market: View market beside its star map (and Manage's Purchase New Units) lists what is for sale where it is this month;
// buying one asks first, and it is then marked Bought.
test('buys from the month\'s market', async ({ page }) => {
  await newAccount(page, 'Arthur');
  const start = await page.request.post('/api/campaign/start', { form: {
    campaign: 'hotspots', force_name: 'Henshin Tigers', command: 'veteran', region: 'Draconis Reach', system: 'Tybalt', faction: 'Mercenary', unit: 'BMKoshi_E', players: '1',
    pilot0_name: 'Aiko', pilot0_gunnery: '1000', pilot1_name: 'Damon', pilot1_gunnery: '1000', pilot2_name: 'Kenji', pilot2_gunnery: '1000', pilot3_name: 'Mira', pilot3_gunnery: '1000',
  } });
  expect(start.ok()).toBeTruthy();
  await page.goto('/classic/hotspots/1/');
  await expect(page.locator('#starmap-link')).toHaveCount(0); // View market takes Open star map's place
  await page.locator('#market-open').click();
  const dlg = page.locator('dialog.market-dialog');
  await expect(dlg.locator('#market-title')).toHaveText('Market');
  await expect(dlg.locator('.market-month')).toHaveText('April 3151');
  await expect(dlg.locator('.market-where')).toHaveText('Tybalt hiring hall · Clan Sea Fox Purchase Options');
  await expect(dlg.locator('.market-roll')).toContainText(/^Rolled \d+ on 2D6 \(2\+ one, 7\+ two, 10\+ three\)\. Hot Spots: Draconis Reach, p\. 176\.$/);
  const first = dlg.locator('#market-list .mech-row').first();
  await expect(first).toBeVisible();
  await first.getByRole('button', { name: 'Buy' }).click();
  const confirm = page.locator('dialog.confirm-dialog');
  await expect(confirm.locator('#confirm-title')).toHaveText(/^Buy the .+\?$/);
  await confirm.getByRole('button', { name: 'Buy' }).click();
  await page.waitForLoadState('load');
  await page.locator('#market-open').click();
  await expect(page.locator('dialog.market-dialog #market-list .mech-row').first()).toContainText('Bought');
  await expect(page.locator('dialog.market-dialog #market-list .mech-row').first().getByRole('button', { name: 'Buy' })).toHaveCount(0);
  await page.locator('dialog.market-dialog').getByRole('button', { name: 'Close' }).click();
  // Manage's Purchase New Units opens the same market.
  await page.goto('/classic/hotspots/1/manage/');
  await page.locator('#market-open').click();
  await expect(page.locator('dialog.market-dialog .market-where')).toHaveText('Tybalt hiring hall · Clan Sea Fox Purchase Options');
  await expect(page.locator('#purchase-dialog')).toBeHidden(); // the free search isn't a Hot Spots command's
});

// Below the market, the Scrapyard's wreck of the month, anywhere: its rolls, its condition and its price (half its BV); bought once a month.
test('buys the month\'s Scrapyard wreck', async ({ page }) => {
  await newAccount(page, 'Arthur');
  const start = await page.request.post('/api/campaign/start', { form: {
    campaign: 'hotspots', force_name: 'Henshin Tigers', command: 'veteran', region: 'Draconis Reach', system: 'Tybalt', faction: 'Mercenary', unit: 'BMKoshi_E', players: '1',
    pilot0_name: 'Aiko', pilot0_gunnery: '1000', pilot1_name: 'Damon', pilot1_gunnery: '1000', pilot2_name: 'Kenji', pilot2_gunnery: '1000', pilot3_name: 'Mira', pilot3_gunnery: '1000',
  } });
  expect(start.ok()).toBeTruthy();
  await page.goto('/classic/hotspots/1/');
  await page.locator('#market-open').click();
  const scrap = page.locator('dialog.market-dialog #market-scrap');
  await expect(scrap.locator('.scrap-where')).toHaveText('Scrapyard · one wreck a month, anywhere, at half its BV');
  await expect(scrap.locator('.scrap-roll')).toContainText(/^Rolled \d+ \((Light|Medium|Heavy|Assault)\), \d+ on its table and \d+ for its condition on 2D6\. Hot Spots: Draconis Reach, pp\. 32 and 177\.$/);
  const row = scrap.locator('.mech-row');
  await expect(row.locator('.mr-badge')).toHaveText(/^[\d,]+ SP$/);
  await row.getByRole('button', { name: 'Buy' }).click();
  const confirm = page.locator('dialog.confirm-dialog');
  await expect(confirm.locator('#confirm-title')).toHaveText(/^Buy the .+ wreck\?$/);
  await confirm.getByRole('button', { name: 'Buy' }).click();
  await page.waitForLoadState('load');
  await page.locator('#market-open').click();
  await expect(page.locator('dialog.market-dialog #market-scrap .mr-badge')).toHaveText('Bought');
  await expect(page.locator('dialog.market-dialog #market-scrap').getByRole('button', { name: 'Buy' })).toHaveCount(0);
});

test('prepares, fights and completes a track', async ({ page }) => {
  await newAccount(page, 'Arthur');
  const start = await page.request.post('/api/campaign/start', { form: {
    campaign: 'hotspots', force_name: 'Henshin Tigers', command: 'standard', region: 'Draconis Reach', system: 'Tybalt', faction: 'Mercenary', unit: 'BMKoshi_E', players: '1',
    pilot0_name: 'Aiko', pilot0_gunnery: '90', pilot0_edge_tokens: '60', pilot1_name: 'Damon', pilot1_gunnery: '90', pilot1_edge_tokens: '60',
  } });
  expect(start.ok()).toBeTruthy();
  await setHangar(page, [unit('k1', 'BMKoshi_E'), unit('k2', 'BMLoki_Prime')], 'hotspots');
  // Le Blanc's Operation Sundown, as offered: Exchange salvage, Battle/10% support.
  const sign = await page.request.post('/api/hotspots/contract/sign', { form: {
    campaign: 'hotspots', contract: '124704A', scale: '1', agreed_base_pay: '7', agreed_command: '8', agreed_salvage: '3', agreed_support: '9', agreed_transport: '7',
  } });
  expect(sign.ok()).toBeTruthy();
  for (let i = 0; i < 2; i++) { // its brief's tracks are both in its third month
    expect((await page.request.post('/api/hotspots/month/next', { form: { campaign: 'hotspots' } })).ok()).toBeTruthy();
  }
  // The OpFor's MekBay link answers this force (the fake answers every link with the hangar it was given).
  await setHangar(page, [unit('o1', 'BMGrizzly', { Destroyed: true }), unit('o2', 'BMLoki_Prime')]);

  await page.goto('/classic/hotspots/1/');
  const box = page.locator('#hotspots-contract');
  await box.locator('#track-prepare').click();
  const prep = page.locator('dialog.track-prepare-dialog');
  // The brief says which track this is: the OpFor's link is the only thing asked.
  await expect(prep.locator('.track-guided')).toContainText('Track 1: Objective Raid');
  await expect(prep.locator('#track-kind')).toHaveCount(0);
  await expect(prep.locator('#track-name')).toHaveCount(0);
  await prep.locator('[data-mode=link]').click();
  await prep.locator('#track-opfor').fill('https://mekbay.com/?instance=0b7c1f3e-6d2a-4c11-9a3e-5f1d2c3b4a59');
  await walkPrepare(prep);

  // The track's page: its limits, the complications roll, the OpFor as rows.
  await expect(page).toHaveURL(/\/classic\/hotspots\/1\/track-1-1\/$/);
  await expect(page.locator('h1')).toHaveText('Objective Raid');
  await expect(page.locator('.track-stats')).toContainText('3,500');
  await expect(page.locator('#track-complications .track-roll, #track-rolled')).toBeVisible();
  await expect(page.locator('#track-opfor .mech-row')).toHaveCount(2);

  // Start track: the Deploy wizard, with the track's limits.
  await page.locator('#deploy-open').click();
  const dlg = page.locator('#deploy-dialog');
  await expect(dlg.locator('#deploy-rules')).toContainText('at most 4 named pilots');
  const rows = dlg.locator('#deploy-list .deploy-unit');
  await dlg.locator('.deploy-pilot', { hasText: 'Aiko' }).click();
  await rows.filter({ hasText: 'Mist Lynx' }).locator('.deploy-slot').click();
  await dlg.locator('#deploy-next').click();
  await expect(dlg.locator('#deploy-go')).toBeEnabled();
  await dlg.locator('#deploy-go').click();
  await expect(dlg.locator('#deploy-title')).toHaveText('Track in progress');
  const ids = await (await page.request.get('/__test/battle-ids')).json();
  await setBattle(page, { Forces: [{ InstanceID: 'p1', Alignment: 'friendly', Force: { Name: 'Player 1', Units: [unit(ids[0][0], 'BMKoshi_E', { Pilot: 'Aiko', CrewHits: 1 })] } }] });

  // Complete track: the outcome, the pilots, Exchange salvage, the review.
  await dlg.locator('#outcome-open').click();
  const done = page.locator('#track-complete');
  await expect(done.locator('#track-complete-step')).toContainText('Outcome');
  await done.locator('input[name=track-result][value=successful]').check();
  await done.locator('#track-complete-next').click();
  await expect(done.locator('.aces-pilot-line')).toContainText('Aiko');
  await done.locator('#track-complete-next').click();
  await expect(done.locator('#track-complete-step')).toContainText('Salvage');
  await expect(done).toContainText('Exchange rights');
  await expect(done.locator('.track-unit input[type=checkbox]')).toHaveCount(0);
  await done.locator('#track-complete-next').click();
  await expect(done.locator('.track-review')).toContainText('Exchange salvage');
  await done.locator('#track-complete-go').click();
  await page.locator('dialog.confirm-dialog').getByRole('button', { name: 'Complete' }).click();
  await expect(page.locator('#track-result')).toContainText('Successful');
  await expect(page.locator('#back-to-contract')).toHaveAttribute('href', /#hotspots-contract$/);
  await expect(page.locator('#deploy-open')).toHaveCount(0);

  // The contract card lists it as fought.
  await page.goto('/classic/hotspots/1/');
  await expect(box.locator('#contract-played li')).toContainText('Successful');
  await expect(box.locator('#track-prepare')).toBeVisible();
});

// Mississauga's Rail Hub and Aeroplex may be left alone: Pass over goes on to the track after, and the schedule says so.
test('passes over a track the brief lets the attacker leave alone', async ({ page }) => {
  await newAccount(page, 'Arthur');
  const start = await page.request.post('/api/campaign/start', { form: {
    campaign: 'hotspots', force_name: 'Henshin Tigers', command: 'standard', region: 'Hinterlands', system: 'Matahari', faction: 'Mercenary', unit: 'BMKoshi_E', players: '1',
    pilot0_name: 'Aiko', pilot0_gunnery: '90', pilot0_edge_tokens: '60', pilot1_name: 'Damon', pilot1_gunnery: '90', pilot1_edge_tokens: '60',
  } });
  expect(start.ok()).toBeTruthy();
  const sign = await page.request.post('/api/hotspots/contract/sign', { form: {
    campaign: 'hotspots', contract: '12099834A', scale: '1', agreed_base_pay: '7', agreed_command: '8', agreed_salvage: '5', agreed_support: '8', agreed_transport: '8',
  } });
  expect(sign.ok()).toBeTruthy();
  const month = async () => expect((await page.request.post('/api/hotspots/month/next', { form: { campaign: 'hotspots' } })).ok()).toBeTruthy();
  for (let i = 0; i < 2; i++) { // the Landing Zone in month 2, the Combat Depot in month 3, both won
    await month();
    expect((await page.request.post('/__test/fought', { data: { results: ['successful'] } })).ok()).toBeTruthy();
  }
  await month();

  await page.goto('/classic/hotspots/1/');
  const box = page.locator('#hotspots-contract');
  const railHub = box.locator('#contract-schedule li').nth(2);
  await expect(railHub).toContainText('Objective Raid');
  await expect(railHub).toContainText('May be passed over');
  await expect(box.locator('#track-prepare')).toBeVisible();
  await box.locator('#track-pass').click();
  const confirm = page.locator('dialog.confirm-dialog');
  await expect(confirm.locator('#confirm-title')).toHaveText('Pass over Objective Raid?');
  await confirm.getByRole('button', { name: 'Pass over' }).click();
  await expect(railHub).toContainText('Passed over');
  await expect(box.locator('#contract-schedule li.now')).toContainText('Meeting Engagement'); // the Aeroplex, passed over too
  await box.locator('#track-pass').click();
  await confirm.getByRole('button', { name: 'Pass over' }).click();
  await expect(box.locator('#track-pass')).toHaveCount(0);
  await expect(box.locator('#contract-next')).toBeVisible(); // the Palace Gardens are next month's
});

// A track's OpFor is rolled for it by default, shown as unit rows that Reroll changes; the plan takes the rolled force (its Share link), commander and all.
test('prepares a track against a random OpFor', async ({ page }) => {
  await newAccount(page, 'Arthur');
  const start = await page.request.post('/api/campaign/start', { form: {
    campaign: 'hotspots', force_name: 'Henshin Tigers', command: 'standard', region: 'Draconis Reach', system: 'Tybalt', faction: 'Mercenary', unit: 'BMKoshi_E', players: '1',
    pilot0_name: 'Aiko', pilot0_gunnery: '90', pilot0_edge_tokens: '60', pilot1_name: 'Damon', pilot1_gunnery: '90', pilot1_edge_tokens: '60',
  } });
  expect(start.ok()).toBeTruthy();
  await setHangar(page, [unit('k1', 'BMKoshi_E'), unit('k2', 'BMLoki_Prime')], 'hotspots');
  // Le Blanc's Operation Sundown, as offered: Exchange salvage, Battle/10% support.
  const sign = await page.request.post('/api/hotspots/contract/sign', { form: {
    campaign: 'hotspots', contract: '124704A', scale: '1', agreed_base_pay: '7', agreed_command: '8', agreed_salvage: '3', agreed_support: '9', agreed_transport: '7',
  } });
  expect(sign.ok()).toBeTruthy();
  for (let i = 0; i < 2; i++) { // its brief's tracks are both in its third month
    expect((await page.request.post('/api/hotspots/month/next', { form: { campaign: 'hotspots' } })).ok()).toBeTruthy();
  }
  // The OpFor's MekBay link answers this force (the fake answers every link with the hangar it was given).
  await setHangar(page, [unit('o1', 'BMGrizzly', { Destroyed: true }), unit('o2', 'BMLoki_Prime')]);

  await page.goto('/classic/hotspots/1/');
  const box = page.locator('#hotspots-contract');
  await box.locator('#track-prepare').click();
  const prep = page.locator('dialog.track-prepare-dialog');
  // The brief says which track this is: the OpFor's link is the only thing asked.
  await expect(prep.locator('.track-guided')).toContainText('Track 1: Objective Raid');
  await expect(prep.locator('#track-kind')).toHaveCount(0);
  await expect(prep.locator('#track-name')).toHaveCount(0);
  await expect(prep.locator('.force-unit').first()).toBeVisible();
  await expect(prep.locator('.track-opfor-sum b')).not.toBeEmpty();
  await expect(prep.locator('.track-opfor-sum')).not.toContainText('Mercenary OpFor');
  await expect(prep.locator('.commander-mark')).toHaveCount(1);
  await expect(prep.locator('#track-next')).toBeEnabled();
  const first = await prep.locator('.force-unit').allTextContents();
  let changed = false;
  for (let i = 0; i < 6 && !changed; i++) { // a reroll almost always differs
    await prep.locator('#track-opfor-reroll').click();
    await expect(prep.locator('#track-opfor-reroll')).toBeEnabled();
    changed = JSON.stringify(await prep.locator('.force-unit').allTextContents()) !== JSON.stringify(first);
  }
  expect(changed).toBeTruthy();
  const shown = await prep.locator('.force-unit').count();
  // A reload keeps the wizard as it was: the same rolled OpFor, on the step the players were on.
  const rolled = await prep.locator('.force-unit').allTextContents();
  await prep.locator('#track-next').click();
  await expect(prep.locator('h2')).toHaveText('Prepare track · Special rules');
  await page.reload();
  await expect(prep.locator('h2')).toHaveText('Prepare track · Special rules');
  await prep.getByRole('button', { name: 'Back' }).click();
  expect(await prep.locator('.force-unit').allTextContents()).toEqual(rolled);
  // Cancel forgets it: a reload then opens nothing.
  await prep.getByRole('button', { name: 'Cancel' }).click();
  await page.reload();
  await expect(prep).toHaveCount(0);
  // The rolled force is still there when Prepare track is opened again: only Reroll rolls another.
  await box.locator('#track-prepare').click();
  await expect(prep.locator('.force-unit').first()).toBeVisible();
  expect(await prep.locator('.force-unit').allTextContents()).toEqual(rolled);
  await walkPrepare(prep);
  await expect(page).toHaveURL(/\/classic\/hotspots\/1\/track-1-1\/$/);
  await expect(page.locator('#track-opfor .mech-row')).not.toHaveCount(0);
  expect(shown).toBeGreaterThan(0);
});

// Prepare track's OpFor step is redrawn when its roll arrives: the progress stays under it, and a roll that arrives once the players have gone on with a
// pasted link leaves the step they are on alone.
test('a late OpFor roll keeps the wizard as it is', async ({ page }) => {
  await newAccount(page, 'Arthur');
  const start = await page.request.post('/api/campaign/start', { form: {
    campaign: 'hotspots', force_name: 'Jewel Thieves', command: 'standard', region: 'Draconis Reach', system: 'Tybalt', faction: 'Mercenary', unit: 'BMKoshi_E', players: '1',
    pilot0_name: 'Aiko', pilot0_gunnery: '90', pilot0_edge_tokens: '60', pilot1_name: 'Damon', pilot1_gunnery: '90', pilot1_edge_tokens: '60',
  } });
  expect(start.ok()).toBeTruthy();
  const sign = await page.request.post('/api/hotspots/contract/sign', { form: {
    campaign: 'hotspots', contract: '145202A', scale: '1', agreed_base_pay: '7', agreed_command: '11', agreed_salvage: '13', agreed_support: '1', agreed_transport: '5',
  } });
  expect(sign.ok()).toBeTruthy();
  expect((await page.request.post('/api/hotspots/month/next', { form: { campaign: 'hotspots' } })).ok()).toBeTruthy();
  // Each roll is held until the test lets it through.
  let release;
  await page.route('**/api/hotspots/track/opfor', async (route) => {
    await new Promise((resolve) => { release = resolve; });
    await route.continue();
  });
  await page.goto('/classic/hotspots/1/');
  await page.locator('#track-prepare').click();
  const prep = page.locator('dialog.track-prepare-dialog');
  const step = prep.locator('#track-step');
  await expect(prep).toContainText('Rolling');
  await expect(step).toHaveText('Step 1 of 5');
  await expect.poll(() => typeof release).toBe('function');
  release();
  await expect(prep.locator('.track-opfor-sum')).toBeVisible();
  await expect(step).toHaveText('Step 1 of 5');

  release = undefined;
  await prep.locator('#track-opfor-reroll').click();
  await expect.poll(() => typeof release).toBe('function');
  await prep.locator('[data-mode=link]').click();
  await expect(step).toHaveText('Step 1 of 5');
  await prep.locator('#track-opfor').fill('https://mekbay.com/?instance=0b7c1f3e-6d2a-4c11-9a3e-5f1d2c3b4a59');
  await prep.locator('#track-next').click();
  await expect(step).toHaveText('Step 2 of 5');
  const arrived = page.waitForResponse('**/api/hotspots/track/opfor');
  release();
  await (await arrived).finished();
  await page.evaluate(() => new Promise((resolve) => setTimeout(resolve, 100))); // the reply's handlers have run
  await expect(prep.locator('h2')).toHaveText('Prepare track · Special rules');
  await expect(prep.locator('[data-mode=link]')).toHaveCount(0);
  await expect(step).toHaveText('Step 2 of 5');
});

// A hot spot's brief: the contract card lists its tracks as they stand (one decided by the first), Prepare track takes the next one, and Complete track asks
// for the brief's counts.
test('follows a hot spot\'s brief', async ({ page }) => {
  await newAccount(page, 'Arthur');
  const start = await page.request.post('/api/campaign/start', { form: {
    campaign: 'hotspots', force_name: 'Jewel Thieves', command: 'standard', region: 'Draconis Reach', system: 'Tybalt', faction: 'Mercenary', unit: 'BMKoshi_E', players: '1',
    pilot0_name: 'Aiko', pilot0_gunnery: '90', pilot0_edge_tokens: '60', pilot1_name: 'Damon', pilot1_gunnery: '90', pilot1_edge_tokens: '60',
  } });
  expect(start.ok()).toBeTruthy();
  await setHangar(page, [unit('k1', 'BMKoshi_E')], 'hotspots');
  const sign = await page.request.post('/api/hotspots/contract/sign', { form: {
    campaign: 'hotspots', contract: '145202A', scale: '1', agreed_base_pay: '7', agreed_command: '11', agreed_salvage: '13', agreed_support: '1', agreed_transport: '5',
  } });
  expect(sign.ok()).toBeTruthy();
  await page.goto('/classic/hotspots/1/');
  const box = page.locator('#hotspots-contract');
  const sched = box.locator('#contract-schedule li');
  await expect(sched).toHaveCount(2);
  await expect(sched.nth(0)).toContainText('Objective Raid');
  await expect(sched.nth(0)).toContainText('Defender');
  await expect(sched.nth(1)).toContainText('Track 2: decided by the tracks before it');
  await expect(box.locator('.contract-victory-rule')).toContainText('Completing both tracks wins.');

  expect((await page.request.post('/api/hotspots/month/next', { form: { campaign: 'hotspots' } })).ok()).toBeTruthy();
  await setHangar(page, [unit('o1', 'BMLoki_Prime')]);
  await page.goto('/classic/hotspots/1/');
  await expect(sched.nth(0)).toContainText('Next');
  await box.locator('#track-prepare').click();
  const prep = page.locator('dialog.track-prepare-dialog');
  await expect(prep.locator('.track-guided')).toContainText('Track 1: Objective Raid · Defender');
  // A wizard: the OpFor first (Next waits for its link), then the track's special rules, the Command Complications and a review.
  await expect(prep.locator('#track-step')).toHaveText('Step 1 of 5');
  await prep.locator('[data-mode=link]').click();
  await expect(prep.locator('#track-next')).toBeDisabled();
  await prep.locator('#track-opfor').fill('https://mekbay.com/?instance=0b7c1f3e-6d2a-4c11-9a3e-5f1d2c3b4a59');
  await prep.locator('#track-next').click();
  await expect(prep.locator('h2')).toHaveText('Prepare track · Special rules');
  await expect(prep).toContainText('Fifth Ghost escorts');
  await prep.getByRole('button', { name: 'Back' }).click();
  await expect(prep.locator('#track-opfor')).toHaveValue('https://mekbay.com/?instance=0b7c1f3e-6d2a-4c11-9a3e-5f1d2c3b4a59');
  await prep.locator('#track-next').click();
  await prep.locator('#track-next').click();
  // The complications: the OpFor's roll is made by the site and sealed; Next waits for the command's own.
  await expect(prep.locator('h2')).toHaveText('Prepare track · Complications');
  await expect(prep.locator('.complication-roll')).toHaveCount(2);
  await expect(prep.locator('.complication-roll').nth(1).locator('.dice-check')).toHaveClass(/sealed/);
  await expect(prep.locator('.complication-roll').nth(1)).toContainText('rolled by the site');
  await expect(prep.locator('#track-next')).toBeDisabled();
  await prep.locator('.complication-roll').first().locator('.dice-roll').click();
  await expect(prep.locator('.complication-roll').first().locator('.dice-check')).toHaveClass(/sealed/);
  await expect(prep.locator('#track-next')).toBeEnabled();
  await walkPrepare(prep);
  await expect(page).toHaveURL(/\/classic\/hotspots\/1\/track-1-1\/$/);
  await expect(page.locator('#track-note')).toContainText('Fifth Ghost escorts');
  await expect(page.locator('#track-allies li')).toHaveText('Fifth Ghost escorts: Chimera CMA-2K (3/4)');
  await expect(page.locator('#track-rolled')).toContainText('You (');
  await expect(page.locator('#track-terrain li')).not.toHaveCount(0);
  await expect(page.locator('#track-rules .briefing-tag')).toContainText('Track rules: Objective Raid');
  await expect(page.locator('#track-rules')).toContainText('Grab the stuff');

  // The escorts fight: the Deploy wizard offers them, not the hangar.
  await page.locator('#deploy-open').click();
  const dlg = page.locator('#deploy-dialog');
  await expect(dlg.locator('#deploy-list .deploy-unit')).toHaveCount(1);
  await expect(dlg.locator('#deploy-list .deploy-unit')).toContainText('Chimera');
  await dlg.locator('.deploy-pilot', { hasText: 'Aiko' }).click();
  await dlg.locator('#deploy-list .deploy-unit .deploy-slot').click();
  await dlg.locator('#deploy-next').click();
  await dlg.locator('#deploy-go').click();
  await expect(dlg.locator('#deploy-title')).toHaveText('Track in progress');
  const ids = await (await page.request.get('/__test/battle-ids')).json();
  await setBattle(page, { Forces: [{ InstanceID: 'p1', Alignment: 'friendly', Force: { Name: 'Player 1', Units: [unit(ids[0][0], 'BMChimera_CMA2K', { Pilot: 'Aiko' })] } }] });
  await dlg.locator('#outcome-open').click();
  const done = page.locator('#track-complete');
  await done.locator('input[name=track-result][value=successful]').check();
  await expect(done.locator('#track-complete-next')).toBeDisabled(); // the count is still to give
  await done.locator('input[name=counter_escorts_lost]').fill('0');
  await expect(done.locator('#track-complete-next')).toBeEnabled();
  await done.locator('#track-complete-next').click();
  await done.locator('#track-complete-next').click();
  await done.locator('#track-complete-go').click();
  await page.locator('dialog.confirm-dialog').getByRole('button', { name: 'Complete' }).click();
  await expect(page.locator('#track-result')).toContainText('Successful');

  // Track 2 is now the Thieves' Pursuit.
  await page.goto('/classic/hotspots/1/');
  await expect(sched.nth(1)).toContainText('Pursuit');
  await expect(sched.nth(1)).toContainText('Attacker');
  await expect(sched.nth(1)).toContainText('No repairs before it');
});

// Markets after tracks: each completed track of Achernar's contract offers a Harvester (and rolls its recovery table), listed under After the tracks.
test('buys from a market rolled after a track', async ({ page }) => {
  await newAccount(page, 'Arthur');
  const start = await page.request.post('/api/campaign/start', { form: {
    campaign: 'hotspots', force_name: 'Recovery Crew', command: 'standard', region: 'Draconis Reach', system: 'Tybalt', faction: 'Mercenary', unit: 'BMKoshi_E', players: '1',
    pilot0_name: 'Aiko', pilot0_gunnery: '90', pilot0_edge_tokens: '60', pilot1_name: 'Damon', pilot1_gunnery: '90', pilot1_edge_tokens: '60',
  } });
  expect(start.ok()).toBeTruthy();
  const sign = await page.request.post('/api/hotspots/contract/sign', { form: {
    campaign: 'hotspots', contract: '181999A', scale: '1', agreed_base_pay: '8', agreed_command: '11', agreed_salvage: '7', agreed_support: '6', agreed_transport: '9',
  } });
  expect(sign.ok()).toBeTruthy();
  expect((await page.request.post('/__test/fought', { data: { results: ['successful'] } })).ok()).toBeTruthy();
  await page.goto('/classic/hotspots/1/');
  await page.locator('[data-market-open]').first().click();
  const dlg = page.locator('dialog.market-dialog');
  const after = dlg.locator('#market-tracks');
  await expect(after).toContainText('After the tracks');
  const harvester = after.locator('.market-track').filter({ hasText: 'Achernar Harvester' });
  await expect(harvester).toContainText('After track 1');
  await expect(harvester).toContainText('until the contract ends');
  await harvester.getByRole('button', { name: 'Buy' }).click();
  await page.locator('dialog.confirm-dialog').getByRole('button', { name: 'Buy' }).click();
  await page.waitForLoadState('load');
  await page.locator('[data-market-open]').first().click();
  await expect(page.locator('dialog.market-dialog #market-tracks .market-track').filter({ hasText: 'Achernar Harvester' }).locator('.market-bought')).toHaveCount(1);
});

// Act of Piracy: the pirates' maintenance waits for the contract's end, on the card and in Next month.
test('defers a pirate\'s maintenance', async ({ page }) => {
  await newAccount(page, 'Arthur');
  const start = await page.request.post('/api/campaign/start', { form: {
    campaign: 'hotspots', force_name: 'Black Flags', command: 'standard', region: 'Draconis Reach', system: 'Tybalt', faction: 'Mercenary', unit: 'BMKoshi_E', players: '1',
    pilot0_name: 'Aiko', pilot0_gunnery: '90', pilot0_edge_tokens: '60', pilot1_name: 'Damon', pilot1_gunnery: '90', pilot1_edge_tokens: '60',
  } });
  expect(start.ok()).toBeTruthy();
  const sign = await page.request.post('/api/hotspots/contract/sign', { form: {
    campaign: 'hotspots', contract: '0000015A', scale: '1', agreed_base_pay: '0', agreed_command: '11', agreed_salvage: '13', agreed_support: '1', agreed_transport: '5',
  } });
  expect(sign.ok()).toBeTruthy();
  await page.goto('/classic/hotspots/1/');
  const box = page.locator('#hotspots-contract');
  await expect(box.locator('#contract-active .contract-deferred')).toContainText('0 SP so far');
  await box.locator('#contract-next').click();
  const confirm = page.locator('dialog.confirm-dialog');
  await expect(confirm).toContainText('deferred (500 SP owed at the end)');
  await confirm.getByRole('button', { name: 'Next month' }).click();
  await expect(box.locator('#contract-active .contract-deferred')).toContainText('500 SP so far');
});

// A temporary hire: Prepare track offers Achernar's Nondy Pritchard, the track page lists her with the limit less her BV and 3 pilots of your own, Complete
// track's Temporary hires step bills her pay, repairs and healing, and once the contract ends she can be hired permanently.
test('fields and keeps a temporary hire', async ({ page }) => {
  await newAccount(page, 'Arthur');
  const start = await page.request.post('/api/campaign/start', { form: {
    campaign: 'hotspots', force_name: 'Cougar Club', command: 'standard', region: 'Draconis Reach', system: 'Tybalt', faction: 'Mercenary', unit: 'BMKoshi_E', players: '1',
    pilot0_name: 'Aiko', pilot0_gunnery: '90', pilot0_edge_tokens: '60', pilot1_name: 'Damon', pilot1_gunnery: '90', pilot1_edge_tokens: '60',
  } });
  expect(start.ok()).toBeTruthy();
  await setHangar(page, [unit('k1', 'BMKoshi_E')], 'hotspots');
  const sign = await page.request.post('/api/hotspots/contract/sign', { form: {
    campaign: 'hotspots', contract: '181999A', scale: '1', agreed_base_pay: '8', agreed_command: '11', agreed_salvage: '7', agreed_support: '6', agreed_transport: '9',
  } });
  expect(sign.ok()).toBeTruthy();
  expect((await page.request.post('/api/hotspots/month/next', { form: { campaign: 'hotspots' } })).ok()).toBeTruthy(); // its first track is in month 2
  await setHangar(page, [unit('o1', 'BMLoki_Prime')]);
  await page.goto('/classic/hotspots/1/');
  const box = page.locator('#hotspots-contract');
  await box.locator('#track-prepare').click();
  const prep = page.locator('dialog.track-prepare-dialog');
  const hire = prep.locator('#track-hires-pick .track-hire');
  await prep.locator('[data-mode=link]').click();
  await prep.locator('#track-opfor').fill('https://mekbay.com/?instance=0b7c1f3e-6d2a-4c11-9a3e-5f1d2c3b4a59');
  await walkPrepare(prep, { 'Special rules': async () => { // the hot spot's hires are chosen with the track's other special rules
    await expect(hire).toHaveCount(1);
    await expect(hire).toContainText('Nondy Pritchard');
    await expect(hire).toContainText('100 SP a track');
    await hire.locator('input').check();
  } });
  await expect(page).toHaveURL(/\/classic\/hotspots\/1\/track-1-1\/$/);
  await expect(page.locator('#track-hires li')).toContainText('Nondy Pritchard, Cougar Prime (4/4)');
  await expect(page.locator('.track-stats')).toContainText('2,015');
  await expect(page.locator('.track-stats')).toContainText('Up to 3');

  await page.locator('#deploy-open').click();
  const dlg = page.locator('#deploy-dialog');
  await dlg.locator('.deploy-pilot', { hasText: 'Aiko' }).click();
  await dlg.locator('#deploy-list .deploy-unit .deploy-slot').click();
  await dlg.locator('#deploy-next').click();
  await dlg.locator('#deploy-go').click();
  await expect(dlg.locator('#deploy-title')).toHaveText('Track in progress');
  const ids = await (await page.request.get('/__test/battle-ids')).json();
  const allies = await (await page.request.get('/__test/allies')).json();
  await setBattle(page, { Forces: [
    { InstanceID: 'p1', Alignment: 'friendly', Force: { Name: 'Player 1', Units: [unit(ids[0][0], 'BMKoshi_E', { Pilot: 'Aiko' })] } },
    { InstanceID: allies, Alignment: 'friendly', Force: { Name: 'Allies', Units: [unit('a1', 'BMCougar_Prime', { Pilot: 'Nondy Pritchard', CrewHits: 1 })] } },
  ] });
  await dlg.locator('#outcome-open').click();
  const done = page.locator('#track-complete');
  await done.locator('input[name=track-result][value=successful]').check();
  for (const n of await done.locator('input[name^=counter_]').all()) await n.fill('0');
  await done.locator('#track-complete-next').click(); // the pilots
  await done.locator('#track-complete-next').click(); // the hires
  const row = done.locator('.track-hire-row[data-hire=nondy]');
  await expect(row).toContainText('1 wound');
  await expect(row.locator('.track-hire-cost')).toHaveText('130 SP');
  await done.locator('#track-complete-next').click();
  await expect(done.locator('.track-review')).toContainText('Temporary hires');
  await done.locator('#track-complete-go').click();
  await page.locator('dialog.confirm-dialog').getByRole('button', { name: 'Complete' }).click();
  await expect(page.locator('#track-result')).toContainText('Successful');

  // The contract ends: Nondy may join for good, at half her Cougar's 1,485 BV.
  // (The contract's other rolled tracks recorded as fought, so Complete contract is the step.)
  expect((await page.request.post('/__test/fought', { data: { results: ['unsuccessful', 'unsuccessful', 'unsuccessful', 'unsuccessful', 'unsuccessful', 'unsuccessful'] } })).ok()).toBeTruthy();
  const completed = await page.request.post('/api/hotspots/contract/complete', { form: { campaign: 'hotspots' } });
  expect(completed.ok(), await completed.text()).toBeTruthy();
  await page.goto('/classic/hotspots/1/');
  const keep = box.locator('#contract-keep .contract-keep-row[data-hire=nondy]');
  await expect(keep).toContainText('742 SP');
  await keep.getByRole('button', { name: 'Hire permanently' }).click();
  await page.locator('dialog.confirm-dialog').getByRole('button', { name: 'Hire' }).click();
  await expect(box.locator('#contract-keep')).toHaveCount(0);
});

// Ransom: a unit the other side salvaged is listed in the contract's last dialog at half its BV, and ticked it comes back to the hangar as the contract ends.
test('ransoms a salvaged unit as the contract ends', async ({ page }) => {
  await newAccount(page, 'Arthur');
  const send = async (path, form) => {
    const res = await page.request.post(path, { form: Object.assign({ campaign: 'hotspots' }, form) });
    expect(res.ok(), path + ': ' + (await res.text())).toBeTruthy();
    return res;
  };
  await send('/api/campaign/start', {
    force_name: 'Henshin Tigers', command: 'standard', region: 'Draconis Reach', system: 'Tybalt', faction: 'Mercenary', unit: 'BMKoshi_E', players: '1',
    pilot0_name: 'Aiko', pilot0_gunnery: '90', pilot0_edge_tokens: '60', pilot1_name: 'Damon', pilot1_gunnery: '90', pilot1_edge_tokens: '60',
  });
  await setHangar(page, [unit('k1', 'BMKoshi_E'), unit('k2', 'BMLoki_Prime')], 'hotspots');
  await send('/api/hotspots/contract/sign', { contract: '124704A', scale: '1', agreed_base_pay: '7', agreed_command: '8', agreed_salvage: '3', agreed_support: '9', agreed_transport: '7' });
  for (let i = 0; i < 2; i++) await send('/api/hotspots/month/next', {});
  // Its first track is lost, the Mist Lynx destroyed on the field.
  await setHangar(page, [unit('o1', 'BMGrizzly')]);
  await send('/api/hotspots/track/plan', { kind: 'Objective Raid', scale: '1', roll_you: '4', opfor: 'https://mekbay.com/?instance=0b7c1f3e-6d2a-4c11-9a3e-5f1d2c3b4a59' });
  await send('/api/battle/start', { scenario: 'track-1-1', players: '1', p1_units: 'k1', p1_assign_unit: 'k1', p1_assign_pilot: 'Aiko' });
  await setBattle(page, { Forces: [{ InstanceID: 'p1', Alignment: 'friendly', Force: { Name: 'Player 1', Units: [unit('k1', 'BMKoshi_E', { Pilot: 'Aiko', Destroyed: true })] } }] });
  const rep = await (await send('/api/hotspots/track/report', { track: 'track-1-1' })).json();
  const counters = {};
  (rep.counters || []).forEach((c) => { counters['counter_' + c.id] = '0'; });
  await send('/api/hotspots/track/complete', Object.assign({ track: 'track-1-1', result: 'unsuccessful', opfor_won: '1', mvp: rep.pilots[0].id }, counters));
  expect((await page.request.post('/__test/fought', { data: { results: ['unsuccessful', 'unsuccessful'] } })).ok()).toBeTruthy();

  await page.goto('/classic/hotspots/1/');
  await expect(page.locator('#force .mech-row, .hangar-list .mech-row').filter({ hasText: 'Mist Lynx' })).toHaveCount(0);
  await page.locator('#contract-complete').click();
  const ransom = page.locator('#contract-ransom');
  await expect(ransom.locator('.mech-row')).toHaveCount(1);
  await expect(ransom.locator('.mech-row')).toContainText('Mist Lynx');
  await expect(ransom.locator('.mech-row')).toContainText('Destroyed');
  const price = Math.floor(rep.ours[0].bv / 2).toLocaleString('en-US') + ' SP';
  await expect(ransom.locator('.track-unit-value')).toHaveText(price);
  await expect(ransom.locator('.contract-ransom-total')).toContainText('Ransom: 0 SP');
  await ransom.locator('input[data-ransom]').check();
  await expect(ransom.locator('.contract-ransom-total')).toContainText('Ransom: ' + price);
  await page.locator('#contract-complete-go').click();
  await expect(page.locator('#contract-active')).toHaveCount(0);
  const force = await (await page.request.get('/api/campaign/force?campaign=hotspots')).text();
  expect(force).toContain('Mist Lynx');
});
