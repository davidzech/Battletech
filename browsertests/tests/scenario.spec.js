// A Classic scenario's page (scenario.html): its Setup's unit lists (the allies, each OpFor) drawn as unit rows (forcelist.js), as an Aces sortie lists its
// opposing force.
const { test, expect, newAccount } = require('./helpers');

test('lists the OpFors and allies as unit rows', async ({ page }) => {
  // A card goes away when the page scrolls, as hovering a row out of view would make it: a tall window keeps the rows in view.
  await page.setViewportSize({ width: 1280, height: 3000 });
  await newAccount(page);
  await page.goto('/classic/refusalwar/preview/scenario_004/');
  const lists = page.locator('.listed-units .force-list');
  await expect(lists).toHaveCount(3);
  // The Markdown lists are replaced by the rows.
  await expect(page.locator('.listed-units > ul:not(.force-list)')).toHaveCount(0);
  const allies = lists.nth(0).locator('.force-unit');
  await expect(allies).toHaveCount(2);
  await expect(allies.nth(1).locator('.mech-row')).toContainText('Savior');
  await expect(allies.nth(1).locator('.mr-chip.crew')).toHaveText('4/5');
  await expect(allies.nth(1).locator('.force-meta')).toHaveText('Savior crew · the easternmost road hex');
  // OpFor 1's commander: the chevron after the name, and "Commander" before the pilot and where it deploys.
  const hesta = lists.nth(1).locator('.force-unit').first();
  await expect(hesta.locator('.mr-name')).toContainText('Timber Wolf');
  await expect(hesta.locator('.mr-name .commander-mark')).toBeVisible();
  await expect(hesta.locator('.force-meta')).toHaveText('Commander · Star Commander Hesta · hex 0414, facing north');
  await expect(hesta.locator('.mr-chip.crew')).toHaveText('3/2');
  await expect(lists.nth(2).locator('.commander-mark')).toHaveCount(0);
  // Its unit card on hover.
  await hesta.locator('.mr-name').hover();
  await expect(page.locator('#pill-tip .unit-card')).toBeVisible();
  await expect(page.locator('#pill-tip')).toContainText('Timber Wolf');
});
