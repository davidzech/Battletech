// The seed dialog (seed.js): the seed is the account's password, so the form is one a password manager (Safari's iCloud Keychain among them) saves and
// fills: a password box with a username (the account's name) beside it, autofill left on.
const { test, expect } = require('./helpers');

test('a new seed is a password a password manager can save, named for its account', async ({ page }) => {
  await page.goto('/');
  const dlg = page.locator('#seed-dialog');
  await expect(dlg).toBeVisible();
  const form = dlg.locator('#seed-form');
  await expect(form).not.toHaveAttribute('autocomplete', 'off');
  const seed = dlg.locator('#seed-input');
  await expect(seed).toHaveAttribute('type', 'password');
  await expect(seed).toHaveAttribute('autocomplete', 'current-password');
  await expect(dlg.locator('#seed-user')).toHaveAttribute('autocomplete', 'username');
  await expect(dlg.locator('#seed-user')).toHaveValue('BattleTech seed');

  // A short new seed is refused by the server: a new one must be 16 or more, so it can't be guessed.
  await seed.fill('wolfpack2026');
  await dlg.getByRole('button', { name: 'Use this seed' }).click();
  await expect(dlg.locator('#seed-error')).toContainText('at least 16');
  await expect(dlg.locator('#seed-form')).toBeVisible();

  // A random seed (two words, then 12 random letters and digits) is shown, so it can be noted; Show and Hide toggle it.
  await dlg.getByRole('button', { name: 'Random' }).click();
  await expect(seed).toHaveAttribute('type', 'text');
  await expect(seed).toHaveValue(/^[a-z0-9]{18,32}$/);
  await expect(dlg.locator('#seed-error')).toHaveText('');
  const show = dlg.locator('#seed-show');
  await expect(show).toHaveText('Hide');
  await show.click();
  await expect(seed).toHaveAttribute('type', 'password');
  await expect(show).toHaveText('Show');
  await expect(show).toHaveAttribute('aria-pressed', 'false');
  await show.click();
  await expect(seed).toHaveAttribute('type', 'text');

  await dlg.getByRole('button', { name: 'Use this seed' }).click();
  await expect(dlg.locator('#setup-form')).toBeVisible();
  await dlg.locator('#account-input').fill('Wolf Pack');
  await dlg.getByRole('button', { name: 'Save account' }).click();
  await expect(page.locator('#seed-btn')).toHaveText('Wolf Pack');

  // Opened again, the seed is masked and saved under the account's name.
  await page.locator('#seed-btn').click();
  await expect(seed).toHaveAttribute('type', 'password');
  await expect(dlg.locator('#seed-user')).toHaveValue('Wolf Pack');
});

test('signs in with Discord: a new account named after the Discord user, linked, and unlinked', async ({ page }) => {
  await page.goto('/?from=test');
  const dlg = page.locator('#seed-dialog');
  await expect(dlg).toBeVisible();
  // The fake Discord agrees at once, as the user Wolf Pack: back on the same page (its query too), signed in to a new account named after them.
  await dlg.getByRole('link', { name: 'Sign in with Discord' }).click();
  await expect(page).toHaveURL(/\/\?from=test$/);
  await expect(page.locator('#seed-btn')).toHaveText('Wolf Pack');
  // The seed is still there to see; Account details says Discord is linked, and unlinks it.
  await page.locator('#seed-btn').click();
  await expect(dlg.locator('#discord-status')).toContainText('Linked to Discord as Wolf Pack');
  await dlg.locator('#seed-show').click();
  await expect(dlg.locator('#seed-input')).toHaveValue(/^[a-z0-9]{20}$/);
  await dlg.getByRole('button', { name: 'Account details' }).click();
  await dlg.getByRole('button', { name: 'Unlink Discord' }).click();
  await page.locator('#seed-btn').click();
  await dlg.getByRole('button', { name: 'Account details' }).click();
  await expect(dlg.getByRole('link', { name: 'Link Discord' })).toBeVisible();
});
