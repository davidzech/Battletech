// The Turn order panel the MekBay proxy injects into a link's page (internal/mekbayproxy/turnorder.js), run on a bare page with the site's answer stubbed.
const fs = require('fs');
const path = require('path');
const { test, expect } = require('@playwright/test');

const script = fs.readFileSync(path.join(__dirname, '..', '..', 'internal', 'mekbayproxy', 'turnorder.js'), 'utf8');

const side = (id, name, n, more) => ({ id, name, groups: [{ name, units: Array.from({ length: n }, (_, i) => ({ id: `${id}-${i}`, name: `${name} ${i + 1}` })).concat(more || []) }] });

async function open(page, reply, query = '?operation=op-1') {
  const answer = { current: reply };
  await page.route('**/mekbay-fixture/**', (r) => r.fulfill({ contentType: 'text/html', body: `<!doctype html><html><head><meta charset="utf-8"><script>${script}</script></head><body></body></html>` }));
  await page.route('**/__bt/turn-order*', (r) => r.fulfill(answer.current.status ? answer.current : { json: answer.current }));
  await page.goto('/mekbay-fixture/' + query);
  if (query) await page.getByRole('button', { name: 'Turn order', exact: true }).click();
  return answer;
}
// The rows as drawn: each move's side and number of squares, e.g. "opfor1 players2".
const rows = (page) => page.locator('.rounds li').evaluateAll((ls) => ls.map((l) => [...l.querySelectorAll('.move')].map((m) => m.classList[1] + m.querySelectorAll('i').length).join(' ')));
const won = (page, name, field = 'Won Initiative') => page.getByRole('group', { name: field }).getByRole('radio', { name, exact: true }).check();

test('Aces: the rulebook’s 5 against 7 and 3 against 8, extra units first, the loser moving first', async ({ page }) => {
  const answer = await open(page, { rule: 'front', sides: [side('players', 'Players', 7), side('opfor', 'OpFor', 5)] });
  await expect(page.getByText('Choose who won Initiative')).toBeVisible();
  await won(page, 'Players');
  expect(await rows(page)).toEqual(['opfor1 players2', 'opfor1 players2', 'opfor1 players1', 'opfor1 players1', 'opfor1 players1']);
  await won(page, 'OpFor');
  expect((await rows(page))[0]).toBe('players2 opfor1');
  answer.current = { rule: 'front', sides: [side('players', 'Players', 3), side('opfor', 'OpFor', 8)] };
  await page.getByRole('button', { name: 'New turn' }).click();
  await expect(page.locator('.counts')).toContainText('OpFor 8');
  await expect(page.locator('.rounds')).toHaveCount(0); // each turn's Initiative is chosen anew
  await won(page, 'OpFor');
  expect(await rows(page)).toEqual(['players1 opfor3', 'players1 opfor3', 'players1 opfor2']);
});

test('Total Warfare: extra units last', async ({ page }) => {
  await open(page, { rule: 'back', sides: [side('players', 'Players', 5), side('opfor', 'OpFor', 7)] });
  await won(page, 'OpFor');
  expect(await rows(page)).toEqual(['players1 opfor1', 'players1 opfor1', 'players1 opfor1', 'players1 opfor2', 'players1 opfor2']);
});

test('a third force has its own Initiative, or moves with another side; allies move with the players', async ({ page }) => {
  await open(page, { rule: 'front', sides: [side('players', 'Players', 2), side('allies', 'Allies', 1), side('opfor', 'OpFor', 3), side('opfor2', 'Pirates', 3)] });
  await won(page, 'Pirates');
  await expect(page.locator('.rounds')).toHaveCount(0);
  await won(page, 'Players', 'Came second');
  expect(await rows(page)).toEqual(Array(3).fill('opfor1 players1 opfor21'));
  await page.getByText('Units that move').click();
  await page.locator('.join select').nth(1).selectOption('opfor');
  await won(page, 'Players');
  expect(await rows(page)).toEqual(Array(3).fill('opfor2 players1'));
});

test('destroyed and reserve units don’t count; the players correct the rest, and it is kept', async ({ page }) => {
  await open(page, { rule: 'front', sides: [side('players', 'Players', 2), side('opfor', 'OpFor', 1, [{ id: 'dead', name: 'Dead', out: 'Destroyed', destroyed: true }, { id: 'res', name: 'Late', out: 'Not on the table yet' }])] });
  await won(page, 'Players');
  expect(await rows(page)).toEqual(['opfor1 players2']);
  await page.getByText('Units that move').click();
  await expect(page.getByRole('checkbox', { name: /Dead/ })).toBeDisabled();
  await page.getByRole('checkbox', { name: /Late/ }).check();
  expect(await rows(page)).toEqual(['opfor1 players1', 'opfor1 players1']);
  await page.getByRole('button', { name: 'Move 1: Players, 1 unit' }).click();
  await expect(page.locator('.move.done')).toHaveCount(2);
  await page.reload();
  await page.getByRole('button', { name: 'Turn order', exact: true }).click();
  await expect(page.locator('.move.done')).toHaveCount(2);
  await page.getByRole('button', { name: 'New turn' }).click();
  await won(page, 'OpFor');
  await expect(page.locator('.move.done')).toHaveCount(0);
  expect(await rows(page)).toEqual(['players1 opfor1', 'players1 opfor1']);
});

test('a battle that ended says so; MekBay with no battle has no tab', async ({ page }) => {
  await open(page, { status: 404, contentType: 'text/plain', body: 'This battle is no longer in progress (it was aborted or completed).' });
  await expect(page.getByRole('alert')).toHaveText(/no longer in progress/);
  await page.evaluate(() => sessionStorage.clear());
  await open(page, {}, '');
  await expect(page.locator('#bt-turn-order')).toHaveCount(0);
});
