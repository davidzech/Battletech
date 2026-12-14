// Hot Spots (campaign.js): one open-ended campaign in a section of its own, whose New force wizard asks where the command starts, its faction (whose units
// the unit search offers) and its kind: the book's new command, or a Veteran Command, whose four pilots share their SP and whose units the server checks.
const { test, expect, newAccount } = require('./helpers');

test('starts a Hot Spots Veteran Command in a region', async ({ page }) => {
  await newAccount(page, 'Arthur');
  await page.goto('/');
  const section = page.locator('#hotspots-campaigns');
  await expect(page.locator('h2.section-title').last()).toHaveText('Hot Spots');
  await expect(section.locator('.card')).toHaveCount(1);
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
  await wiz.getByRole('radio', { name: /Hinterlands/ }).click();
  await expect(wiz.getByRole('radio', { name: /Hinterlands/ })).toHaveAttribute('aria-checked', 'true');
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
  await expect(page.locator('#overview-standing')).toHaveText('Scale 3 · Reputation 5 · April 3151'); // the region is the title's and the banner's
  await expect(page.locator('.page-head .page-banner')).toHaveAttribute('src', '/classic/hotspots/images/hinterlands-banner.jpg');
  await expect(page.locator('.overview-warchest').last()).toContainText('6,000 SP');
  await expect(page.locator('h2', { hasText: 'Scenarios' })).toHaveCount(0);

  // With the handicap rule, Manage shows the pilots' handicaps (Gunnery 1: 48; Gunnery 2: 28; Gunnery 3: 12) and their average, rounded up.
  await page.goto('/classic/hotspots/1/manage/');
  await expect(page.locator('#overview-handicap .aces-stat-value')).toHaveText('29');
  await expect(page.locator('.pilot-handicap .pilot-mvp-value')).toHaveText(['48', '28', '28', '12']);
});
