// Hot Spots (campaign.js): one open-ended campaign in a section of its own, whose New force wizard asks where the command starts, its faction (whose units
// the unit search offers) and its Scale, which sets how many 'Mechs and how much BV it may start with.
const { test, expect, newAccount } = require('./helpers');

test('starts a Hot Spots command in a region, at a Scale', async ({ page }) => {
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

  // The Scale, 1 to 3, and what it starts with.
  await expect(wiz.locator('#wiz-title')).toHaveText('Choose your Scale');
  await expect(wiz.locator('.deploy-count')).toHaveCount(3);
  await expect(wiz.locator('.scale-summary')).toContainText('3,000 BV');
  await wiz.getByRole('button', { name: '2 Scale' }).click();
  await expect(wiz.locator('.scale-summary')).toContainText('6,000 BV');
  await expect(wiz.locator('.scale-summary')).toContainText('1–4 ’Mechs');
  await expect(wiz.locator('.scale-summary')).toContainText('6,000 SP warchest');
  // A reload keeps the region, the faction and the Scale.
  await page.reload();
  await expect(wiz.locator('#wiz-title')).toHaveText('Choose your Scale');
  await expect(wiz.getByRole('button', { name: '2 Scale' })).toHaveAttribute('aria-pressed', 'true');
  await wiz.locator('#wiz-back').click();
  await expect(wiz.getByRole('radio', { name: /Clan Jade Falcon/ })).toHaveAttribute('aria-checked', 'true');
  await next.click();
  await next.click();

  await expect(wiz.locator('#wiz-title')).toHaveText('How many players?');
  await next.click();
  for (const name of ['Aiko', 'Damon']) {
    await wiz.locator('#wiz-name').fill(name);
    await wiz.getByRole('spinbutton', { name: 'Gunnery' }).fill('150');
    await next.click();
  }

  // The hangar at Scale 2: one to four 'Mechs, up to 6,000 BV.
  await expect(wiz.locator('#wiz-title')).toHaveText('Build your force');
  await expect(wiz.locator('#wiz-body')).toContainText('1 to 4 mechs, up to 6,000 BV in all');
  const search = wiz.locator('#wiz-units-search');
  const found = (name) => wiz.locator('.purchase-found .mech-row', { hasText: name }).first();
  // The search offers the faction's units: Jade Falcon fields Hellbringers in the ilClan era, not Commandos.
  const filter = wiz.getByText('Only units Clan Jade Falcon fields in the ilClan era');
  await expect(filter).toBeVisible();
  await search.fill('Hellbringer');
  await expect(found('Hellbringer')).toBeVisible();
  await search.fill('Commando');
  await expect(wiz.getByText('No mechs match “Commando”. Untick the box above to search every unit.')).toBeVisible();
  await expect(wiz.locator('.purchase-found .mech-row')).toHaveCount(0);
  await filter.click(); // every unit
  await expect(found('Commando')).toBeVisible();
  await search.fill('Locust');
  await expect(found('Locust')).toBeVisible();
  for (let i = 0; i < 5; i++) await found('Locust').click();
  await expect(next).toBeDisabled();
  await expect(wiz.locator('.hc-summary')).toContainText('5 mechs (1 to 4)');
  await found('Locust').click({ button: 'right' });
  await expect(next).toBeEnabled();
  await next.click();

  await expect(page).toHaveURL(/\/classic\/hotspots\/1\/$/);
  await expect(page.locator('#force-overview h2')).toHaveText('Henshin Tigers');
  await expect(page.locator('#overview-standing')).toHaveText('Scale 2 · Reputation 1'); // the region is the title's and the banner's
  await expect(page.locator('.page-head .page-banner')).toHaveAttribute('src', '/classic/hotspots/images/hinterlands-banner.jpg');
  await expect(page.locator('.overview-warchest').last()).toContainText('6,000 SP');
  await expect(page.locator('h2', { hasText: 'Scenarios' })).toHaveCount(0);
});
