// The New force wizards' portraits (portraitpicker.js: deal, openFor), in all three kinds of campaign: a pilot is dealt one at their own step, so the first
// pilot may choose any, and a pilot takes theirs out of the others' choice only once they are named.
const { test, expect, newAccount } = require('./helpers');

// From the first pilot's step, with at least two pilots; allocate gives the pilot shown all their SP.
async function checkPortraits(page, allocate) {
  const wiz = page.locator('#start-wizard');
  const face = wiz.locator('.portrait-btn img');
  const picker = page.locator('.portrait-dialog');
  const taken = picker.locator('.portrait-choice.taken');
  const openPicker = async () => {
    await wiz.locator('.portrait-btn').click();
    await expect(picker).toBeVisible();
  };
  const cancel = () => picker.getByRole('button', { name: 'Cancel' }).click();

  await expect(wiz.locator('#wiz-title')).toContainText('Named pilot 1 of');
  await expect(face).toHaveAttribute('src', /^\/portraits\/.+\.png$/);
  await openPicker();
  await expect(taken).toHaveCount(0); // nobody else has one yet
  await cancel();
  await wiz.locator('#wiz-name').fill('Alrek');
  await allocate(wiz);
  const first = await face.getAttribute('src');
  await wiz.locator('#wiz-next').click();

  // The second pilot is dealt another, and only the first's is taken.
  await expect(wiz.locator('#wiz-title')).toContainText('Named pilot 2 of');
  const second = await face.getAttribute('src');
  expect(second).not.toBe(first);
  await openPicker();
  await expect(taken).toHaveCount(1);
  await expect(taken.locator('img')).toHaveAttribute('src', first);
  await cancel();

  // Back before the second is named: theirs is still free for the first to choose, and the second is dealt another.
  await wiz.locator('#wiz-back').click();
  await expect(wiz.locator('#wiz-title')).toContainText('Named pilot 1 of');
  await openPicker();
  await expect(taken).toHaveCount(0);
  await picker.locator('.portrait-choice').filter({ has: page.locator(`img[src="${second}"]`) }).click();
  await expect(face).toHaveAttribute('src', second);
  await wiz.locator('#wiz-next').click();
  await expect(wiz.locator('#wiz-title')).toContainText('Named pilot 2 of');
  await expect(face).toHaveAttribute('src', /^\/portraits\/.+\.png$/);
  expect(await face.getAttribute('src')).not.toBe(second);

  // Named, the second keeps theirs: it is taken when the first goes back to choose.
  const kept = await face.getAttribute('src');
  await wiz.locator('#wiz-name').fill('Katarina');
  await wiz.locator('#wiz-back').click();
  await openPicker();
  await expect(taken).toHaveCount(1);
  await expect(taken.locator('img')).toHaveAttribute('src', kept);
}

test('Classic: portraits are dealt pilot by pilot', async ({ page }) => {
  await newAccount(page);
  await page.goto('/classic/refusalwar/');
  await page.locator('#wizard-open').click();
  const wiz = page.locator('#start-wizard');
  await wiz.locator('#wiz-force').fill('Wolf Spiders');
  await wiz.locator('#wiz-next').click();
  await expect(wiz.locator('#wiz-title')).toHaveText('How many players?');
  await wiz.locator('#wiz-next').click();
  await checkPortraits(page, (w) => w.getByRole('spinbutton', { name: 'Gunnery' }).fill('150'));
});

test('Hot Spots: portraits are dealt pilot by pilot', async ({ page }) => {
  await newAccount(page);
  await page.goto('/classic/hotspots/');
  await page.locator('#wizard-open').click();
  const wiz = page.locator('#start-wizard');
  const next = wiz.locator('#wiz-next');
  await wiz.locator('#wiz-force').fill('Henshin Tigers');
  await next.click();
  await wiz.getByRole('radio', { name: /Hinterlands/ }).click();
  await wiz.getByRole('radio', { name: /Kandersteg/ }).click();
  await next.click();
  await wiz.locator('#wiz-faction .option-row', { hasText: 'Mercenary' }).click();
  await next.click();
  await wiz.getByRole('radio', { name: /Veteran Command/ }).click(); // four pilots
  await next.click();
  await expect(wiz.locator('#wiz-title')).toHaveText('How many players?');
  await next.click();
  await checkPortraits(page, (w) => w.getByRole('spinbutton', { name: 'Gunnery' }).fill('1000'));
});

test('Aces: portraits are dealt pilot by pilot', async ({ page }) => {
  await newAccount(page);
  await page.goto('/aces/custom/');
  await page.locator('#aces-new').click();
  const wiz = page.locator('#start-wizard');
  await wiz.locator('#wiz-force').fill('Desert Rats');
  await wiz.getByRole('button', { name: '4 named pilots' }).click();
  await wiz.locator('#wiz-next').click();
  await checkPortraits(page, (w) => w.getByRole('spinbutton', { name: 'Skill' }).fill('150'));
});
