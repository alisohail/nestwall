import { expect, test, type Page } from '@playwright/test';
import { seedFreshFamily } from './support/seed';
import { signIn, watchForProblems } from './support/helpers';
import { CHILD, PARENT } from './support/stack';

const BONUS = { title: 'E2E Wash the car', points: 7 };

// A bonus is listed only for the day it was published. If the run crosses midnight, the child's list is empty,
// so a retry runs in a new worker, which re-seeds a fresh family and publishes again for the new day.
test.describe.configure({ retries: 1 });

test.beforeAll(async () => {
  await seedFreshFamily();
});

test('parent publishes a bonus, child grabs and finishes it, parent approves it', async ({ browser, page }) => {
  const childContext = await browser.newContext();
  const childPage = await childContext.newPage();
  const problems: string[] = [];
  watchForProblems(page, 'parent', problems);
  watchForProblems(childPage, 'child', problems);

  try {
    // Parent: publish a first-come bonus for today that needs approval.
    await signIn(page, PARENT.userId, PARENT.password);
    await page.goto('/bonus/new');
    await expect(page.getByTestId('bonus-new-page')).toBeVisible();
    // Publish needs the family time zone, which loads after the page. The Today chip is enabled once it has loaded.
    await expect(page.getByRole('button', { name: 'Today', exact: true })).toBeEnabled();

    await page.getByTestId('bonus-title').fill(BONUS.title);
    await page.getByTestId('bonus-points').fill(String(BONUS.points));

    const childChip = page.getByTestId(await childChipTestId(page));
    if ((await childChip.getAttribute('aria-pressed')) !== 'true') {
      await childChip.click();
    }
    await expect(childChip).toHaveAttribute('aria-pressed', 'true');

    const approval = page.getByTestId('bonus-approval');
    if (!(await approval.isChecked())) {
      await approval.check();
    }

    const published = page.waitForResponse((r) => r.url().includes('/api/v1/bonus-tasks') && r.request().method() === 'POST');
    await page.getByTestId('bonus-publish').click();
    const publishRes = await published;
    expect(publishRes.ok(), await publishRes.text()).toBeTruthy();
    await expect(page).toHaveURL(/\/bonus(\?.*)?$/);
    await expect(page.getByRole('heading', { name: BONUS.title, exact: true })).toBeVisible();

    // Child: grab the bonus from My tasks, then finish it.
    await signIn(childPage, CHILD.userId, CHILD.password);
    await childPage.goto('/my-tasks');
    await childPage.getByTestId('tab-bonus').click();
    const card = childPage.getByTestId('kid-bonus-card').filter({ hasText: BONUS.title });
    await expect(card).toHaveCount(1);
    await card.getByTestId('kid-bonus-grab').click();
    const completed = childPage.waitForResponse((r) => r.url().includes('/complete') && r.request().method() === 'POST');
    await card.getByTestId('kid-bonus-finish').click();
    expect((await completed).ok()).toBeTruthy();

    // Parent: the finished bonus waits for approval on the Bonus page.
    await page.goto('/bonus');
    const row = page.getByTestId('bonus-approve').first();
    await expect(row).toBeVisible();
    await row.click();
    await expect(page.getByTestId('bonus-approve')).toHaveCount(0);

    expect(problems).toEqual([]);
  } finally {
    await childContext.close();
  }
});

test('parent assigns an open bonus from Tasks and the child completes it', async ({ browser, page }) => {
  const childContext = await browser.newContext();
  const childPage = await childContext.newPage();
  const problems: string[] = [];
  watchForProblems(page, 'parent', problems);
  watchForProblems(childPage, 'child', problems);
  const title = 'E2E Parent assigned bonus';
  try {
    await signIn(page, PARENT.userId, PARENT.password);
    await page.goto('/tasks');
    await page.getByTestId('tasks-tab-bonus').click();
    await expect(page.getByTestId('bonus-page')).toBeVisible();
    await page.getByTestId('bonus-new-link').click();
    await expect(page.getByRole('button', { name: 'Today', exact: true })).toBeEnabled();
    await page.getByTestId('bonus-title').fill(title);
    const chip = page.getByTestId(await childChipTestId(page));
    if ((await chip.getAttribute('aria-pressed')) !== 'true') await chip.click();
    const publish = page.waitForResponse((r) => r.url().endsWith('/api/v1/bonus-tasks') && r.request().method() === 'POST');
    await page.getByTestId('bonus-publish').click();
    const response = await publish;
    expect(response.ok(), await response.text()).toBeTruthy();
    const created = await response.json() as { id: string; eligible_member_ids: string[] };
    await expect(page).toHaveURL(/\/tasks\?tab=bonus/);
    const card = page.getByTestId(`bonus-card-${created.id}`);
    await expect(card).toBeVisible();

    await signIn(childPage, CHILD.userId, CHILD.password);
    const csrf = (await childContext.cookies()).find((cookie) => cookie.name === 'nestwall-csrf')?.value;
    if (!csrf) throw new Error('Child CSRF cookie missing');
    const forbidden = await childPage.request.post(`/api/v1/bonus-tasks/${created.id}/assign`, {
      headers: { 'X-CSRF-Token': csrf },
      data: { member_id: created.eligible_member_ids[0] },
    });
    expect(forbidden.status()).toBe(403);

    const assigned = page.waitForResponse((r) => r.url().endsWith('/assign') && r.request().method() === 'POST');
    await card.getByTestId('bonus-assign').click();
    expect((await assigned).status()).toBe(201);
    await expect(card.getByTestId('bonus-unassign')).toBeVisible();
    await childPage.goto('/my-tasks');
    await childPage.getByTestId('tab-bonus').click();
    const childCard = childPage.getByTestId('kid-bonus-card').filter({ hasText: title });
    await expect(childCard.getByTestId('kid-bonus-finish')).toBeVisible();
    const completed = childPage.waitForResponse((r) => r.url().includes('/complete') && r.request().method() === 'POST');
    await childCard.getByTestId('kid-bonus-finish').click();
    expect((await completed).ok()).toBeTruthy();
    await page.reload();
    await card.getByTestId('bonus-approve').click();
    await expect(card.getByTestId('bonus-approve')).toHaveCount(0);
    expect(problems).toEqual([]);
  } finally {
    await childContext.close();
  }
});

test('parent assigns a bonus and marks it done for the child', async ({ browser, page }) => {
  const childContext = await browser.newContext();
  const childPage = await childContext.newPage();
  const problems: string[] = [];
  watchForProblems(page, 'parent', problems);
  const title = 'E2E Parent finished bonus';
  try {
    await signIn(page, PARENT.userId, PARENT.password);
    await page.goto('/bonus/new?from=tasks');
    await expect(page.getByRole('button', { name: 'Today', exact: true })).toBeEnabled();
    await page.getByTestId('bonus-title').fill(title);
    const chip = page.getByTestId(await childChipTestId(page));
    if ((await chip.getAttribute('aria-pressed')) !== 'true') await chip.click();
    const publish = page.waitForResponse((r) => r.url().endsWith('/api/v1/bonus-tasks') && r.request().method() === 'POST');
    await page.getByTestId('bonus-publish').click();
    const created = await (await publish).json() as { id: string; eligible_member_ids: string[] };
    await expect(page).toHaveURL(/\/tasks\?tab=bonus/);
    const card = page.getByTestId(`bonus-card-${created.id}`);

    const assigned = page.waitForResponse((r) => r.url().endsWith('/assign') && r.request().method() === 'POST');
    await card.getByTestId('bonus-assign').click();
    const claim = await (await assigned).json() as { id: string };

    // A child cannot use the parent's finish action.
    await signIn(childPage, CHILD.userId, CHILD.password);
    const csrf = (await childContext.cookies()).find((c) => c.name === 'nestwall-csrf')?.value;
    if (!csrf) throw new Error('Child CSRF cookie missing');
    const forbidden = await childPage.request.post(`/api/v1/bonus-claims/${claim.id}/finish`, { headers: { 'X-CSRF-Token': csrf } });
    expect(forbidden.status()).toBe(403);

    const finished = page.waitForResponse((r) => r.url().endsWith('/finish') && r.request().method() === 'POST');
    await card.getByTestId('bonus-finish').click();
    expect((await finished).status()).toBe(200);
    await expect(page.getByTestId('bonus-notice')).toContainText('Points added');
    await expect(card.getByTestId('bonus-finish')).toHaveCount(0);
    await expect(card.getByTestId('bonus-approve')).toHaveCount(0);
    expect(problems).toEqual([]);
  } finally {
    await childContext.close();
  }
});

/** The child's chip uses the member id, which the test reads from the page, not from a fixed value. */
async function childChipTestId(page: Page): Promise<string> {
  const chip = page.locator('[data-testid^="bonus-kid-"]').filter({ hasText: CHILD.displayName }).first();
  const testId = await chip.getAttribute('data-testid');
  if (!testId) {
    throw new Error(`no bonus kid chip for ${CHILD.displayName}`);
  }
  return testId;
}
