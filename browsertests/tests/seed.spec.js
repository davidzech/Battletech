// The account dialog (seed.js): a plain text box for seeds with autofill off, so no password manager pops up over it; accounts to switch between.
const { test, expect } = require('./helpers');

test('adds an account by seed, then names it', async ({ page }) => {
  await page.goto('/');
  const dlg = page.locator('#seed-dialog');
  await expect(dlg).toBeVisible();
  // With no account the dialog opens on the choices.
  await dlg.getByRole('button', { name: /I have a seed/ }).click();
  const form = dlg.locator('#seed-form');
  await expect(form).toHaveAttribute('autocomplete', 'off');
  const seed = dlg.locator('#seed-input');
  await expect(seed).not.toHaveAttribute('type', 'password');

  // A short new seed is refused by the server: a new one must be 16 or more, so it can't be guessed.
  await seed.fill('wolfpack2026');
  await dlg.getByRole('button', { name: 'Add account' }).click();
  await expect(dlg.locator('#seed-error')).toContainText('at least 16');

  // A random seed: two words, then 12 random letters and digits.
  await dlg.getByRole('button', { name: 'Random' }).click();
  await expect(seed).toHaveValue(/^[a-z0-9]{18,32}$/);
  await expect(dlg.locator('#seed-error')).toHaveText('');
  const made = await seed.inputValue();

  // The page reloads on the new account, which asks for a name.
  await dlg.getByRole('button', { name: 'Add account' }).click();
  await expect(dlg.locator('#account-input')).toBeVisible();
  await dlg.locator('#account-input').fill('Wolf Pack');
  await dlg.getByRole('button', { name: 'Save account' }).click();
  await expect(page.locator('#seed-btn')).toHaveText('Wolf Pack');

  // The dialog opens on the list; the account in use opens its details, with its seed.
  await page.locator('#seed-btn').click();
  await expect(dlg.locator('.account-current')).toContainText('Wolf Pack');
  await dlg.locator('.account-current').click();
  await expect(dlg.locator('#seed-shown')).toHaveValue(made);
  // Edits are dropped when the dialog is closed.
  await dlg.locator('#account-input').fill('Jade Falcons');
  await page.keyboard.press('Escape');
  await page.locator('#seed-btn').click();
  await dlg.locator('.account-current').click();
  await expect(dlg.locator('#account-input')).toHaveValue('Wolf Pack');
});

test('switches between accounts and forgets one', async ({ page }) => {
  await page.goto('/');
  const dlg = page.locator('#seed-dialog');
  await dlg.getByRole('button', { name: /New account/ }).click();
  await dlg.locator('#new-name').fill('First');
  await dlg.getByRole('button', { name: 'Create account' }).click();
  await expect(page.locator('#seed-btn')).toHaveText('First');

  await page.locator('#seed-btn').click();
  await dlg.getByRole('button', { name: 'Add account' }).click();
  await dlg.getByRole('button', { name: /New account/ }).click();
  await dlg.locator('#new-name').fill('Second');
  await dlg.getByRole('button', { name: 'Create account' }).click();
  await expect(page.locator('#seed-btn')).toHaveText('Second');

  // Both are listed; a click on the other switches to it.
  await page.locator('#seed-btn').click();
  await expect(dlg.locator('.account-item')).toHaveCount(2);
  await dlg.locator('.account-switch', { hasText: 'First' }).click();
  await expect(page.locator('#seed-btn')).toHaveText('First');

  // Forgetting asks first.
  await page.locator('#seed-btn').click();
  await dlg.getByRole('button', { name: 'Forget' }).click();
  const ask = page.locator('dialog.confirm-dialog');
  await expect(ask.locator('#confirm-title')).toHaveText('Forget Second?');
  await ask.getByRole('button', { name: 'Forget account' }).click();
  await page.locator('#seed-btn').click();
  await expect(dlg.locator('.account-item')).toHaveCount(1);
});

test('signs in with Discord: a new account named after the Discord user, linked, and unlinked', async ({ page }) => {
  await page.goto('/?from=test');
  const dlg = page.locator('#seed-dialog');
  await expect(dlg).toBeVisible();
  // The fake Discord agrees at once, as the user Wolf Pack: back on the same page (its query too), signed in to a new account named after them.
  await dlg.getByRole('link', { name: /Sign in with Discord/ }).click();
  await expect(page).toHaveURL(/\/\?from=test$/);
  await expect(page.locator('#seed-btn')).toHaveText('Wolf Pack');
  // The list says it is Discord's; its details show the seed and that Discord is linked, and unlink it.
  await page.locator('#seed-btn').click();
  await expect(dlg.locator('.account-current')).toContainText('Discord');
  await dlg.locator('.account-current').click();
  await expect(dlg.locator('#discord-status')).toContainText('Linked to Discord as Wolf Pack');
  await expect(dlg.locator('#seed-shown')).toHaveValue(/^[a-z0-9]{20}$/);
  // Unlinking asks first: Cancel keeps the link, the red Unlink Discord removes it.
  const ask = page.locator('dialog.confirm-dialog');
  await dlg.getByRole('button', { name: 'Unlink Discord' }).click();
  await expect(ask).toBeVisible();
  await expect(ask.locator('#confirm-title')).toHaveText('Unlink Discord?');
  await ask.getByRole('button', { name: 'Cancel' }).click();
  await expect(ask).toBeHidden();
  await expect(dlg.locator('#discord-unlink')).toBeVisible();
  await dlg.getByRole('button', { name: 'Unlink Discord' }).click();
  await ask.getByRole('button', { name: 'Unlink Discord' }).click();
  await page.locator('#seed-btn').click();
  await dlg.locator('.account-current').click();
  await expect(dlg.getByRole('link', { name: 'Link Discord' })).toBeVisible();
});
