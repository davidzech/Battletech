// The start wizard (campaign.js): name the force, the player count, a step per starting pilot (name and SP allocation), then the hangar, built from the
// unit search (unitsearch.js) or copied from a MekBay link.
const { test, expect, newAccount, setHangar, STARTING, HANGAR_LINK } = require('./helpers');

async function pilotStep(page, name) {
  const wiz = page.locator('#start-wizard');
  await expect(wiz.locator('#wiz-title')).toContainText('Named pilot');
  const next = wiz.locator('#wiz-next');
  await expect(next).toBeDisabled();
  await wiz.locator('#wiz-name').fill(name);
  // Every point has to go somewhere: Next waits until all 150 SP are allocated.
  await wiz.getByRole('spinbutton', { name: 'Gunnery' }).fill('90');
  await expect(wiz.locator('.alloc-remaining')).toHaveText('60 of 150 SP left to allocate');
  await expect(next).toBeDisabled();
  await expect(wiz.locator('#wiz-hint')).toContainText('60 left');
  await wiz.getByRole('spinbutton', { name: 'Edge tokens' }).fill('60');
  await expect(wiz.locator('.alloc-remaining')).toHaveText('0 of 150 SP left to allocate');
  await expect(next).toBeEnabled();
  await next.click();
}

async function nameAndPilots(page) {
  await page.goto('/classic/refusalwar/');
  await page.locator('#wizard-open').click();
  const wiz = page.locator('#start-wizard');
  await expect(wiz).toBeVisible();
  await expect(wiz.locator('#wiz-count')).toHaveText('Step 1 of 5');
  await expect(wiz.locator('#wiz-next')).toBeDisabled();
  await wiz.locator('#wiz-force').fill('Wolf Spiders');
  await wiz.locator('#wiz-next').click();

  // Refusal War is for one or two players.
  await expect(wiz.locator('#wiz-title')).toHaveText('How many players?');
  await wiz.getByRole('button', { name: '2 players' }).click();
  await expect(wiz.getByRole('button', { name: '2 players' })).toHaveAttribute('aria-pressed', 'true');
  await expect(wiz.getByRole('button', { name: '1 player', exact: true })).toHaveAttribute('aria-pressed', 'false');
  await wiz.locator('#wiz-next').click();

  await pilotStep(page, 'Alrek');
  await pilotStep(page, 'Katarina');
  await expect(wiz.locator('#wiz-count')).toHaveText('Step 5 of 5');
  await expect(wiz.locator('#wiz-next')).toHaveText('Start campaign');
  return wiz;
}

test('builds a starting force from the unit search', async ({ page }) => {
  await newAccount(page);
  const wiz = await nameAndPilots(page);
  await expect(wiz.locator('#wiz-title')).toHaveText('Build your force');
  await expect(wiz.locator('.wiz-pilot-cards')).toContainText('Alrek');

  // Five mechs: each click on a result adds another of it, a right-click takes one back.
  const search = wiz.locator('#wiz-units-search');
  const found = (name) => wiz.locator('.purchase-found .mech-row', { hasText: name }).first();
  const pick = async (name, times) => {
    await search.fill(name);
    await expect(found(name)).toBeVisible();
    for (let i = 0; i < times; i++) await found(name).click();
  };
  await pick('Grizzly', 1);
  await expect(found('Grizzly')).toContainText('In force');
  await pick('Mist Lynx', 3);
  await expect(found('Mist Lynx')).toContainText('3 in force');
  await found('Mist Lynx').click({ button: 'right' });
  await expect(found('Mist Lynx')).toContainText('2 in force');
  await expect(wiz.locator('#wiz-next')).toBeDisabled();
  await expect(wiz.locator('.hc-summary')).toContainText('3 mechs (at least 5)');
  await pick('Kit Fox', 2);
  await expect(wiz.locator('.purchase-staged .mech-row')).toHaveCount(5);
  await expect(wiz.locator('#wiz-next')).toBeEnabled();

  // The remove button on a picked mech takes it off again.
  await wiz.locator('.purchase-staged .mech-row').first().getByRole('button', { name: 'Remove' }).click();
  await expect(wiz.locator('.purchase-staged .mech-row')).toHaveCount(4);
  await expect(wiz.locator('#wiz-next')).toBeDisabled();
  await pick('Grizzly', 1);
  await expect(wiz.locator('.purchase-staged .mech-row')).toHaveCount(5);
  // 6,055 of 10,000 BV: a second Grizzly (2,219 BV) fits, and then a third would go over, so it is greyed and can't be picked; taking one off frees it again.
  await pick('Grizzly', 1);
  const dear = wiz.locator('.purchase-found .mech-row', { hasText: 'Grizzly' }).first();
  await expect(dear).toHaveClass(/too-dear/);
  await expect(dear).toHaveAttribute('title', /over the 10,000 BV starting limit/);
  await expect(dear.locator('.mr-pick')).toBeDisabled();
  await dear.click({ button: 'right' });
  await expect(dear).not.toHaveClass(/too-dear/);
  await expect(wiz.locator('.purchase-staged .mech-row')).toHaveCount(5);

  await wiz.locator('#wiz-next').click();
  // The page goes to the new force: its name, its pilots and the mechs picked.
  await expect(page.locator('#force-overview h2')).toHaveText('Wolf Spiders');
  await expect(page.locator('.roster-pilot')).toHaveCount(2);
  await expect(page.locator('#force-units .force-summary')).toContainText('5 units');
  await expect(page.locator('#force-units img[alt^="Grizzly"]')).toHaveCount(1);
  await expect(page.locator('#force-units img[alt^="Mist Lynx"]')).toHaveCount(2);
  // The new force's page: nothing left in the URL to come back to, and a wizard fragment left over (a bookmark) is dropped there.
  await expect(page).toHaveURL(/\/classic\/refusalwar\/1\/$/);
  await expect(page.locator('#start-wizard')).toHaveCount(0);
  await page.goto('/classic/refusalwar/1/#start=' + Buffer.from(JSON.stringify({ v: 1, s: 1, f: 'Old' })).toString('base64url'));
  await page.reload(); // a fragment-only change doesn't load the page again
  await expect(page.locator('#force-overview h2')).toHaveText('Wolf Spiders');
  await expect(page).not.toHaveURL(/#start=/);
});

test('copies a starting force from a MekBay link', async ({ page }) => {
  await newAccount(page);
  await setHangar(page, STARTING);
  const wiz = await nameAndPilots(page);
  await wiz.getByRole('button', { name: 'Use a MekBay link' }).click();
  await expect(wiz.locator('#wiz-title')).toHaveText('Link your hangar');
  const link = wiz.locator('#wiz-hangar');
  await link.fill('not a link');
  await expect(wiz.locator('#wiz-hint')).toContainText('Paste a MekBay hangar link');
  // A pasted link is cut down to the hangar, and the hangar is read and checked against the starting conditions.
  await link.fill(HANGAR_LINK + '&sel=01a12f9d-a79b-717d-8c84-d5da73d2f9a5');
  await expect(link).toHaveValue(HANGAR_LINK);
  await expect(wiz.locator('.hangar-check .hc-summary')).toContainText('5 mechs');
  await expect(wiz.locator('.hangar-check .hc-units .mech-row')).toHaveCount(5);
  // A reload keeps the link, and reads the hangar again.
  await page.reload();
  await expect(wiz.locator('#wiz-title')).toHaveText('Link your hangar');
  await expect(link).toHaveValue(HANGAR_LINK);
  await expect(wiz.locator('.hangar-check .hc-summary')).toContainText('5 mechs');
  await wiz.locator('#wiz-next').click();
  await expect(page.locator('#force-overview h2')).toHaveText('Wolf Spiders');
  await expect(page.locator('#force-units .force-summary')).toContainText('5 units');
});

// The wizard is kept in the URL's fragment, so a reload brings the player back where they were: the step, the force, the player count, each pilot (name,
// portrait, SP, Edge abilities), the mechs picked and the unit search. Closing the wizard clears it.
test('a reload brings the start wizard back where it was', async ({ page }) => {
  await newAccount(page);
  await page.goto('/classic/refusalwar/');
  await page.locator('#wizard-open').click();
  const wiz = page.locator('#start-wizard');
  const next = wiz.locator('#wiz-next');
  await wiz.locator('#wiz-force').fill('Wolf Spiders');
  await next.click();
  await wiz.getByRole('button', { name: '2 players' }).click();
  await next.click();
  await pilotStep(page, 'Alrek');
  // Katarina: 60 SP to Edge abilities earns her one, chosen here.
  await wiz.locator('#wiz-name').fill('Katarina');
  const portrait = await wiz.locator('.portrait-btn img').getAttribute('src');
  await wiz.getByRole('spinbutton', { name: 'Gunnery' }).fill('90');
  await wiz.getByRole('spinbutton', { name: 'Edge abilities' }).fill('60');
  const ability = wiz.locator('#wiz-ability-0');
  await ability.selectOption({ index: 1 });
  const chosen = await ability.inputValue();
  expect(chosen).not.toBe('');
  await next.click();
  // The hangar: two Grizzlies picked, and the search left on the Kit Fox with the faction box unticked.
  await expect(wiz.locator('#wiz-title')).toHaveText('Build your force');
  const search = wiz.locator('#wiz-units-search');
  const found = (name) => wiz.locator('.purchase-found .mech-row', { hasText: name }).first();
  await search.fill('Grizzly');
  await found('Grizzly').click();
  await found('Grizzly').click();
  await expect(found('Grizzly')).toContainText('2 in force');
  await search.fill('Kit Fox');
  await wiz.locator('#wiz-units-available').uncheck();
  await expect(found('Kit Fox')).toBeVisible();
  await expect(page).toHaveURL(/#start=/);

  await page.reload();
  await expect(wiz).toBeVisible();
  await expect(wiz.locator('#wiz-count')).toHaveText('Step 5 of 5');
  await expect(wiz.locator('#wiz-title')).toHaveText('Build your force');
  await expect(wiz.locator('.wiz-pilot-cards')).toContainText('Alrek');
  await expect(wiz.locator('.wiz-pilot-cards')).toContainText('Katarina');
  await expect(wiz.locator('.purchase-staged .mech-row')).toHaveCount(2);
  await expect(wiz.locator('.purchase-staged')).toContainText('Grizzly');
  await expect(search).toHaveValue('Kit Fox');
  await expect(wiz.locator('#wiz-units-available')).not.toBeChecked();
  await expect(found('Kit Fox')).toBeVisible();
  await search.fill('Grizzly');
  await expect(found('Grizzly')).toContainText('2 in force');

  // Back through the steps: every value is still there.
  await wiz.locator('#wiz-back').click();
  await expect(wiz.locator('#wiz-name')).toHaveValue('Katarina');
  await expect(wiz.locator('.portrait-btn img')).toHaveAttribute('src', portrait);
  await expect(wiz.getByRole('spinbutton', { name: 'Edge abilities' })).toHaveValue('60');
  await expect(ability).toHaveValue(chosen);
  await expect(wiz.locator('.alloc-remaining')).toHaveText('0 of 150 SP left to allocate');
  await wiz.locator('#wiz-back').click();
  await expect(wiz.locator('#wiz-name')).toHaveValue('Alrek');
  await wiz.locator('#wiz-back').click();
  await expect(wiz.getByRole('button', { name: '2 players' })).toHaveAttribute('aria-pressed', 'true');
  await wiz.locator('#wiz-back').click();
  await expect(wiz.locator('#wiz-force')).toHaveValue('Wolf Spiders');

  // Closing the wizard takes it out of the URL.
  await wiz.locator('#wiz-cancel').click();
  await expect(page).not.toHaveURL(/#start=/);
  await page.reload();
  await expect(wiz).toBeHidden();
});

// A fragment is checked before it is put back: what no longer holds goes, and the wizard opens on the first step still missing something.
test('a restored start wizard keeps only what still holds', async ({ page }) => {
  await newAccount(page);
  const state = {
    v: 1, s: 4, f: 'Wolf Spiders', n: 9,
    p: [
      { n: 'Alrek', i: 'no-such-portrait.png', a: [90, 0, 60, 0], e: [] },
      { n: 'Katarina', i: '', a: [150, 150, 0, 0], e: ['no_such_ability'] }
    ],
    m: 'b', u: [['BMGrizzly', 1], ['BMNoSuchMech', 2]], q: 'Grizzly'
  };
  await page.goto('/classic/refusalwar/#start=' + Buffer.from(JSON.stringify(state)).toString('base64url'));
  const wiz = page.locator('#start-wizard');
  await expect(wiz).toBeVisible();
  // Katarina's 300 SP were more than her budget: she keeps the first 150 (in Gunnery), and her step is whole again, so the wizard opens on the hangar.
  await expect(wiz.locator('#wiz-count')).toHaveText('Step 5 of 5');
  // The unknown mech is left out; the search is back.
  await expect(wiz.locator('.purchase-staged .mech-row')).toHaveCount(1);
  await expect(wiz.locator('#wiz-units-search')).toHaveValue('Grizzly');
  await wiz.locator('#wiz-back').click();
  await expect(wiz.locator('#wiz-name')).toHaveValue('Katarina');
  await expect(wiz.getByRole('spinbutton', { name: 'Gunnery' })).toHaveValue('150');
  await expect(wiz.getByRole('spinbutton', { name: 'Piloting' })).toHaveValue('0');
  await wiz.locator('#wiz-back').click();
  await expect(wiz.locator('#wiz-name')).toHaveValue('Alrek');
  await expect(wiz.locator('.portrait-btn img')).toHaveAttribute('src', /^\/portraits\/.+/);
  await expect(wiz.locator('.portrait-btn img')).not.toHaveAttribute('src', /no-such-portrait/);
  await wiz.locator('#wiz-back').click();
  // 9 players is out of range: the campaign's most (as the Deploy wizard's restore does).
  await expect(wiz.getByRole('button', { name: '2 players' })).toHaveAttribute('aria-pressed', 'true');

  // A step that isn't finished stops the wizard there: Alrek's SP no longer all allocated.
  state.p[0].a = [90, 0, 0, 0];
  await page.goto('/classic/refusalwar/#start=' + Buffer.from(JSON.stringify(state)).toString('base64url'));
  await page.reload(); // a fragment-only change doesn't load the page again
  await expect(wiz.locator('#wiz-count')).toHaveText('Step 3 of 5');
  await expect(wiz.locator('.alloc-remaining')).toHaveText('60 of 150 SP left to allocate');

  // Something that isn't a wizard state is dropped.
  await page.goto('/classic/refusalwar/#start=garbage');
  await page.reload();
  await expect(wiz).toBeHidden();
  await expect(page).not.toHaveURL(/#start=/);
});

// The button inside the force name box fills it with a random name, a different one each time.
test('the force name box has a button for a random name', async ({ page }) => {
  await newAccount(page);
  await page.goto('/classic/refusalwar/');
  await page.locator('#wizard-open').click();
  const wiz = page.locator('#start-wizard');
  const force = wiz.locator('#wiz-force');
  await expect(wiz.locator('#wiz-next')).toBeDisabled();
  let last = '';
  for (let i = 0; i < 5; i++) {
    await wiz.getByRole('button', { name: 'Random name' }).click();
    await expect(force).not.toHaveValue(last);
    last = await force.inputValue();
    expect(last).toBeTruthy();
  }
  if (process.env.SHOT) await page.screenshot({ path: process.env.SHOT });
  await wiz.locator('#wiz-next').click();
  await wiz.locator('#wiz-back').click();
  await expect(force).toHaveValue(last);
});

// Tab in an empty box with a suggested name (its placeholder) takes the suggestion; in a box with text, or with Shift, Tab moves on as usual (dom.js).
test('Tab takes the suggested name in an empty box', async ({ page }) => {
  await newAccount(page);
  await page.goto('/classic/refusalwar/');
  await page.locator('#wizard-open').click();
  const wiz = page.locator('#start-wizard');
  const force = wiz.locator('#wiz-force');
  await expect(force).toBeFocused();
  const suggested = await force.getAttribute('placeholder');
  expect(suggested).toBeTruthy();
  // Shift+Tab never fills.
  await page.keyboard.press('Shift+Tab');
  await expect(force).toHaveValue('');
  await force.focus();
  // Tab in the empty box fills it, as if typed (Next comes on), and stays there.
  await page.keyboard.press('Tab');
  await expect(force).toHaveValue(suggested);
  await expect(force).toBeFocused();
  await expect(wiz.locator('#wiz-next')).toBeEnabled();
  // With text in it, Tab moves on and changes nothing.
  await page.keyboard.press('Tab');
  await expect(force).not.toBeFocused();
  await expect(force).toHaveValue(suggested);
  // The pilot's name box takes its suggestion the same way.
  await wiz.locator('#wiz-next').click();
  await wiz.getByRole('button', { name: '1 player', exact: true }).click();
  await wiz.locator('#wiz-next').click();
  const name = wiz.locator('#wiz-name');
  const pilot = await name.getAttribute('placeholder');
  await name.focus();
  await page.keyboard.press('Tab');
  await expect(name).toHaveValue(pilot);
});

// The home page has a Narrative Campaigns section (Classic BattleTech), a BattleTech: Aces one (a row per Aces campaign) and a Hot Spots one; a campaign's page lists
// the player's forces of it, starts new ones, and previews the campaign.
test('lists a campaign\'s forces, starts another, and previews the campaign', async ({ page }) => {
  await newAccount(page);
  await page.goto('/');
  await expect(page.locator('h2.section-title')).toHaveText(['Narrative Campaigns', 'BattleTech: Aces', 'Hot Spots']);
  await expect(page.locator('#classic-campaigns .card', { hasText: 'Hot Spots' })).toHaveCount(0); // listed in its own section
  await expect(page.locator('#aces-campaigns .card')).toHaveCount(3); // Scouring Sands, Snowblind, Custom
  await expect(page.locator('#aces-campaigns .card').first()).toContainText('Scouring Sands');
  await expect(page.locator('#aces-campaigns .card').first()).toContainText('1-6 players');
  await expect(page.locator('#aces-campaigns .card').first()).toContainText('ilClan Era');
  await page.locator('#classic-campaigns .card', { hasText: 'Refusal War' }).click();
  await expect(page).toHaveURL(/\/classic\/refusalwar\/$/);
  await expect(page.locator('#classic-empty')).toBeVisible();
  // Two forces, started through the endpoint the wizard posts to: both listed, each with its own page.
  await setHangar(page, STARTING);
  for (const name of ['Wolf Spiders', 'Ghost Bears']) {
    const form = { campaign: 'refusalwar', hangar: HANGAR_LINK, players: '1', force_name: name, pilot0_name: 'Alrek', pilot0_gunnery: '90', pilot0_edge_tokens: '60',
      pilot1_name: 'Katarina', pilot1_gunnery: '90', pilot1_edge_tokens: '60' };
    const res = await page.request.post('/api/campaign/start', { form: form });
    expect(res.status()).toBe(204);
  }
  await page.reload();
  const forces = page.locator('#classic-forces .card');
  await expect(forces).toHaveCount(2);
  await expect(forces.nth(0)).toContainText('Wolf Spiders');
  await expect(forces.nth(1)).toContainText('Ghost Bears');
  await expect(forces.nth(1)).toHaveAttribute('href', '/classic/refusalwar/2/');
  await forces.nth(1).click();
  await expect(page.locator('#force-overview h2')).toHaveText('Ghost Bears');
  // The preview: the campaign's briefing and missions, with no force of the player's.
  await page.goto('/classic/refusalwar/');
  await page.locator('#preview-open').click();
  await expect(page).toHaveURL(/\/classic\/refusalwar\/preview\/$/);
  await expect(page.locator('#campaign-preview')).toBeVisible();
  await expect(page.locator('#force-overview')).toHaveCount(0);
});
