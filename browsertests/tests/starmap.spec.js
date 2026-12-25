// The star map (starmap.js): systems and territories drawn on a canvas from starmap.json, searched, selected and routed in the browser.
const { test, expect } = require('./helpers');

test('finds systems, follows the year and plots jump routes', async ({ page }) => {
  await page.goto('/starmap/');
  const map = page.locator('#starmap');
  await expect(map).toHaveAttribute('data-ready', '1');
  await expect(page.locator('#seed-dialog')).not.toHaveAttribute('open', ''); // the map needs no account
  await expect(page.locator('#starmap-era')).toHaveValue('3152');

  // Search: Terra is Sol's other name, and an exact match comes before Terra Firma.
  const search = page.locator('#starmap-search');
  await search.fill('Terra');
  const results = page.locator('#starmap-results .starmap-result');
  await expect(results.first()).toContainText('Sol');
  await expect(results.first()).toContainText('Terra');
  await expect(results.nth(1)).toContainText('Terra Firma');
  await search.press('Enter');
  const panel = page.locator('#starmap-system');
  await expect(panel.locator('h2')).toHaveText('Sol');
  await expect(panel).toContainText('Third Star League');
  await expect(panel).toContainText('National Capital');

  // Galatea: the Isle of Skye's region capital in 3152, the Lyran Commonwealth's in 3025.
  await search.fill('galat');
  await page.keyboard.press('ArrowDown'); // the second suggestion: Galatia, then back up to Galatea
  await page.keyboard.press('ArrowUp');
  await page.keyboard.press('Enter');
  await expect(panel.locator('h2')).toHaveText('Galatea');
  await expect(panel.locator('.starmap-owner')).toHaveText('Isle of Skye');
  await expect(panel.locator('.starmap-region')).toHaveText('Region Capital');
  await page.locator('#starmap-era').selectOption('3025');
  await expect(panel.locator('.starmap-owner')).toHaveText('Lyran Commonwealth');
  await expect(panel.locator('.starmap-region')).toHaveText('Federation of Skye · Isle of Skye');
  await expect(page).toHaveURL(/era=3025/);

  // A route: the fewest jumps of 30 LY at most, then the shortest.
  await panel.getByRole('button', { name: 'Route from here' }).click();
  await expect(page.locator('#starmap-from')).toHaveValue('Galatea');
  await expect(page.locator('#starmap-route-result')).toHaveText('Pick the other end.');
  await page.locator('#starmap-to').fill('Terra');
  await page.locator('#starmap-to').press('Enter');
  const result = page.locator('#starmap-route-result');
  await expect(result.locator('.starmap-route-sum')).toHaveText('3 jumps · 64.8 LY');
  await expect(result.locator('.starmap-stop')).toHaveText(['Galatea', 'Summer', 'Thorin', 'Sol']);
  // A stop opens its system.
  await result.locator('.starmap-stop', { hasText: 'Thorin' }).click();
  await expect(panel.locator('h2')).toHaveText('Thorin');

  // The URL keeps it all: a reload shows the same.
  await page.reload();
  await expect(map).toHaveAttribute('data-ready', '1');
  await expect(page.locator('#starmap-era')).toHaveValue('3025');
  await expect(panel.locator('h2')).toHaveText('Thorin');
  await expect(result.locator('.starmap-route-sum')).toHaveText('3 jumps · 64.8 LY');

  // The Clan homeworlds are out of reach of the Inner Sphere in jumps of 30 LY.
  await page.locator('#starmap-to').fill('Strana Mechty');
  await page.locator('#starmap-to').press('Enter');
  await expect(result).toContainText('Strana Mechty can’t be reached from Galatea in jumps of 30 LY or less.');

  // Clicking a star on the canvas selects it: the selected system is flown to the middle of the map.
  await page.locator('#starmap-search').fill('Luthien');
  await page.locator('#starmap-search').press('Enter');
  await expect(panel.locator('h2')).toHaveText('Luthien');
  await page.waitForTimeout(600); // the flight
  await panel.locator('.starmap-close').click();
  await expect(panel).toBeHidden();
  const box = await page.locator('#starmap-canvas').boundingBox();
  await page.mouse.click(box.x + box.width / 2, box.y + box.height / 2);
  await expect(panel.locator('h2')).toHaveText('Luthien');
  // Territory is drawn around it: a pixel beside the star is the Draconis Combine's fill, not the empty background.
  const pixel = await page.evaluate(() => {
    const c = document.getElementById('starmap-canvas'), d = window.devicePixelRatio || 1;
    return Array.from(c.getContext('2d').getImageData(Math.round(c.width / 2 + 40 * d), Math.round(c.height / 2 + 25 * d), 1, 1).data);
  });
  expect(pixel[0]).toBeGreaterThan(pixel[2] + 20); // reddish
});

test('draws a faction\'s emblem in its territory', async ({ page }) => {
  const falcon = page.waitForRequest(r => new URL(r.url()).pathname === '/static/faction-clan-jade-falcon.png');
  await page.goto('/starmap/?era=3151&sys=Sudeten');
  await expect(page.locator('#starmap')).toHaveAttribute('data-ready', '1');
  await falcon;
});

test('keeps the last known owner of a system the kit stops charting', async ({ page }) => {
  // The kit has nothing on the Clan homeworlds after 3085: in 3151 Strana Mechty is still the Clans', marked as last charted in 3085.
  await page.goto('/starmap/?era=3151&sys=Strana%20Mechty');
  await expect(page.locator('#starmap')).toHaveAttribute('data-ready', '1');
  const panel = page.locator('#starmap-system');
  await expect(panel.locator('.starmap-owner')).toHaveText('Clans');
  await expect(panel.locator('.starmap-charted')).toHaveText('Last charted in 3085: no later record, so the last known owner stands.');
  await page.locator('#starmap-search').fill('Strana');
  await expect(page.locator('#starmap-results .starmap-result').first()).toContainText('Clans (3085)');
  // In 3025 the kit charts it: no such note.
  await page.locator('#starmap-era').selectOption('3025');
  await expect(panel.locator('.starmap-owner')).toHaveText('Clans');
  await expect(panel.locator('.starmap-charted')).toHaveCount(0);
});

test('opens at the year a link asks for', async ({ page }) => {
  await page.goto('/starmap/?era=2765&sys=Sol');
  await expect(page.locator('#starmap')).toHaveAttribute('data-ready', '1');
  await expect(page.locator('#starmap-era')).toHaveValue('2765');
  await expect(page.locator('#starmap-system')).toContainText('Terran Hegemony');
});
