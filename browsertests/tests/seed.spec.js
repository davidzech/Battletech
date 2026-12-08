// The seed dialog (seed.js): a plain text box with autofill off, so no password manager pops up over it.
const { test, expect } = require('./helpers');

test('chooses a new seed and names its account', async ({ page }) => {
  await page.goto('/');
  const dlg = page.locator('#seed-dialog');
  await expect(dlg).toBeVisible();
  const form = dlg.locator('#seed-form');
  await expect(form).toHaveAttribute('autocomplete', 'off');
  const seed = dlg.locator('#seed-input');
  await expect(seed).not.toHaveAttribute('type', 'password');

  // A short new seed is refused by the server: a new one must be 16 or more, so it can't be guessed.
  await seed.fill('wolfpack2026');
  await dlg.getByRole('button', { name: 'Use this seed' }).click();
  await expect(dlg.locator('#seed-error')).toContainText('at least 16');
  await expect(dlg.locator('#seed-form')).toBeVisible();

  // A random seed: two words, then 12 random letters and digits.
  await dlg.getByRole('button', { name: 'Random' }).click();
  await expect(seed).toHaveValue(/^[a-z0-9]{18,32}$/);
  await expect(dlg.locator('#seed-error')).toHaveText('');

  await dlg.getByRole('button', { name: 'Use this seed' }).click();
  await expect(dlg.locator('#setup-form')).toBeVisible();
  await dlg.locator('#account-input').fill('Wolf Pack');
  await dlg.getByRole('button', { name: 'Save account' }).click();
  await expect(page.locator('#seed-btn')).toHaveText('Wolf Pack');

  // Edits are dropped when the dialog is closed: it opens again on the seed in use and the saved account name.
  await page.locator('#seed-btn').click();
  const inUse = await seed.inputValue();
  await seed.fill('somethingelseentirely');
  await dlg.getByRole('button', { name: 'Not now' }).click();
  await page.locator('#seed-btn').click();
  await expect(seed).toHaveValue(inUse);
  await dlg.getByRole('button', { name: 'Account details' }).click();
  await dlg.locator('#account-input').fill('Jade Falcons');
  await page.keyboard.press('Escape');
  await page.locator('#seed-btn').click();
  await dlg.getByRole('button', { name: 'Account details' }).click();
  await expect(dlg.locator('#account-input')).toHaveValue('Wolf Pack');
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
  await expect(dlg.locator('#seed-input')).toHaveValue(/^[a-z0-9]{20}$/);
  await dlg.getByRole('button', { name: 'Account details' }).click();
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
  await dlg.getByRole('button', { name: 'Account details' }).click();
  await expect(dlg.getByRole('link', { name: 'Link Discord' })).toBeVisible();
});
