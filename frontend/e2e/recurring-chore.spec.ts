import { expect, test, type Page } from '@playwright/test';
import { seedFreshFamily } from './support/seed';
import { signIn, watchForProblems } from './support/helpers';
import { CHILD, PARENT, TEMPLATE } from './support/stack';

type TaskCopy = {
  id: string; title: string; member_id: string; status: string;
  due_date: string; recurrence_rule: string | null;
};

test.beforeAll(async () => {
  await seedFreshFamily();
});

test('parent creates a recurring chore, child completes it, parent approves it', async ({ browser, page }) => {
  const childContext = await browser.newContext();
  const childPage = await childContext.newPage();
  const problems: string[] = [];
  watchForProblems(page, 'parent', problems);
  watchForProblems(childPage, 'child', problems);

  try {
    // Parent: create a daily chore from the template and assign it to the child.
    await signIn(page, PARENT.userId, PARENT.password);
    await page.getByTestId('dash-quick-add').click();
    await expect(page).toHaveURL(/\/tasks\/new$/);

    await page.locator('button.chip', { hasText: TEMPLATE.name }).click();
    const childChip = page.locator('button.chip', { hasText: CHILD.displayName });
    if ((await childChip.getAttribute('aria-pressed')) !== 'true') {
      await childChip.click();
    }
    await expect(childChip).toHaveAttribute('aria-pressed', 'true');

    await page.getByRole('button', { name: 'Daily', exact: true }).click();
    await page.getByRole('button', { name: 'Create task', exact: true }).click();
    await expect(page).toHaveURL(/\/tasks$/);

    // A daily series generates one copy per day for the child, not a single task.
    const copies = (await listTaskCopies(page)).filter((c) => c.title === TEMPLATE.title);
    expect(copies.length).toBeGreaterThan(1);

    // Child: finish today's copy.
    await signIn(childPage, CHILD.userId, CHILD.password);
    await childPage.goto('/my-tasks');
    const row = childPage.getByTestId('today-task').filter({ hasText: TEMPLATE.title }).first();
    await expect(row).toBeVisible();
    await row.getByTestId('today-task-title').click();
    await expect(childPage).toHaveURL(/\/my-tasks\/[0-9a-f-]{36}(\?.*)?$/);
    const taskPath = new URL(childPage.url()).pathname;

    await childPage.getByTestId('task-finish').click();
    await childPage.getByTestId('task-confirm-ok').click();
    await expect(childPage.getByTestId('task-submitted')).toBeVisible();

    await page.goto('/approvals');
    await page.getByTestId('task-send-back').click();
    await page.getByTestId('send-back-note').fill('Please try again');
    await page.getByTestId('send-back-submit').click();
    await expect(page.getByTestId('send-back-dialog')).toBeHidden();
    await page.goto('/tasks?tab=approved');
    const sentBack = page.getByTestId('task-row').filter({ hasText: TEMPLATE.title });
    await expect(page.getByTestId('tasks-empty').or(page.getByTestId('task-row')).first()).toBeVisible();
    await expect(sentBack).toHaveCount(0);
    await page.getByTestId('tasks-tab-today').click();
    await expect(sentBack.getByTestId('task-expiry')).toContainText('Expires');
    await sentBack.getByTestId('task-edit').click();
    await page.getByLabel('Title', { exact: true }).fill(`${TEMPLATE.title} again`);
    await page.getByTestId('task-form-submit').click();
    await page.getByTestId('scope-prompt-save').click();
    await expect(sentBack).toContainText(`${TEMPLATE.title} again`);

    await childPage.goto(taskPath);
    await expect(childPage.getByTestId('task-rejected')).toBeVisible();
    await childPage.getByTestId('task-finish').click();
    await childPage.getByTestId('task-confirm-ok').click();
    await expect(childPage.getByTestId('task-submitted')).toBeVisible();

    // Parent: approve the resubmitted copy from the dashboard.
    await page.goto('/dashboard');
    const approval = page.getByTestId('approval-row').filter({ hasText: TEMPLATE.title });
    await expect(approval).toHaveCount(1);
    await approval.getByTestId('approve-btn').click();
    await expect(page.getByTestId('approvals-empty')).toBeVisible();

    // Child: the approved state is shown on reload.
    await childPage.goto(taskPath);
    await expect(childPage.getByTestId('task-approved')).toBeVisible();

    expect(problems).toEqual([]);
  } finally {
    await childContext.close();
  }
});

test('parent edits a repeat from the selected occurrence onward and can stop it', async ({ page }) => {
  const problems: string[] = [];
  watchForProblems(page, 'repeat edit', problems);
  const title = 'E2E editable repeat';
  await signIn(page, PARENT.userId, PARENT.password);
  await page.goto('/tasks/new');
  await expect(page.getByLabel('From date', { exact: true })).toBeVisible();
  await expect(page.locator('[formcontrolname="expires_value"]')).toHaveValue('1');
  await expect(page.locator('[formcontrolname="expires_unit"]')).toHaveValue('days');
  await page.getByLabel('Title', { exact: true }).fill(title);
  await page.getByLabel('Add a checklist item', { exact: true }).fill('Keep this step');
  await page.getByLabel('Add a checklist item', { exact: true }).press('Enter');
  await page.locator('button.chip', { hasText: CHILD.displayName }).click();
  await page.getByRole('button', { name: 'Daily', exact: true }).click();
  await page.getByRole('spinbutton', { name: 'Number of occurrences', exact: true }).fill('5');
  await page.getByTestId('task-form-submit').click();
  await expect(page).toHaveURL(/\/tasks$/);

  const originals = (await listTaskCopies(page)).filter((copy) => copy.title === title)
    .sort((a, b) => a.due_date.localeCompare(b.due_date));
  expect(originals).toHaveLength(5);
  const earlier = originals[0];
  const selected = originals[1];
  const from = plusDays(selected.due_date, 1);
  await page.goto(`/tasks/${selected.id}/edit`);
  await expect(page.getByRole('button', { name: 'Daily', exact: true })).toHaveAttribute('aria-pressed', 'true');
  await expect(page.getByRole('spinbutton', { name: 'Number of occurrences', exact: true })).toHaveValue('5');
  await page.getByLabel('Title', { exact: true }).fill(`${title} changed`);
  await page.getByLabel('From date', { exact: true }).fill(from);
  await page.getByRole('spinbutton', { name: 'Interval', exact: true }).fill('2');
  await page.getByRole('spinbutton', { name: 'Number of occurrences', exact: true }).fill('3');
  await page.getByTestId('task-form-submit').click();
  await expect(page).toHaveURL(/\/tasks$/);

  const copies = await listTaskCopies(page);
  expect(copies.filter((copy) => copy.title === title).map((copy) => copy.id)).toEqual([earlier.id]);
  const updated = copies.filter((copy) => copy.title === `${title} changed`)
    .sort((a, b) => a.due_date.localeCompare(b.due_date));
  expect(updated.map((copy) => copy.due_date)).toEqual([from, plusDays(from, 2), plusDays(from, 4)]);
  expect(updated[0].id).toBe(selected.id);
  const futureResponse = await page.request.get(`/api/v1/tasks/${updated[1].id}`);
  expect(futureResponse.ok()).toBeTruthy();
  const future = await futureResponse.json() as { checklist: { text: string; done: boolean }[]; expires_after_minutes: number };
  expect(future.checklist).toEqual([expect.objectContaining({ text: 'Keep this step', done: false })]);
  expect(future.expires_after_minutes).toBe(1440);

  await page.goto(`/tasks/${selected.id}/edit`);
  await expect(page.getByRole('spinbutton', { name: 'Interval', exact: true })).toHaveValue('2');
  await expect(page.getByRole('spinbutton', { name: 'Number of occurrences', exact: true })).toHaveValue('3');
  await page.getByRole('button', { name: 'Never', exact: true }).click();
  await page.getByTestId('task-form-submit').click();
  await expect(page).toHaveURL(/\/tasks$/);
  const stopped = (await listTaskCopies(page)).filter((copy) => copy.title === `${title} changed`);
  expect(stopped).toHaveLength(1);
  expect(stopped[0].id).toBe(selected.id);
  expect(stopped[0].recurrence_rule).toBeNull();
  expect(problems).toEqual([]);
});

test('end-of-day expiry is saved for each repeating occurrence and survives edit', async ({ page }) => {
  const problems: string[] = [];
  watchForProblems(page, 'end-of-day expiry', problems);
  const title = 'E2E midnight expiry';
  await signIn(page, PARENT.userId, PARENT.password);
  await page.goto('/tasks/new');
  await page.getByLabel('Title', { exact: true }).fill(title);
  await page.locator('button.chip', { hasText: CHILD.displayName }).click();
  await page.getByLabel('When does it expire?', { exact: true }).selectOption('end_of_day');
  await expect(page.locator('[formcontrolname="expires_value"]')).toHaveCount(0);
  await page.getByTestId('task-template-open').click();
  await page.getByLabel('Template name', { exact: true }).fill('E2E midnight template');
  await page.getByTestId('task-template-save').click();
  await expect(page.getByText('Template saved.', { exact: true })).toBeVisible();
  await page.getByRole('button', { name: 'Daily', exact: true }).click();
  await page.getByRole('spinbutton', { name: 'Number of occurrences', exact: true }).fill('3');
  await page.getByTestId('task-form-submit').click();
  await expect(page).toHaveURL(/\/tasks$/);

  const copies = (await listTaskCopies(page)).filter((copy) => copy.title === title)
    .sort((a, b) => a.due_date.localeCompare(b.due_date));
  expect(copies).toHaveLength(3);
  for (const copy of copies) {
    const response = await page.request.get(`/api/v1/tasks/${copy.id}`);
    expect(response.ok()).toBeTruthy();
    const task = await response.json() as { expiry_mode: string; expires_at: string; expires_after_minutes: number | null };
    expect(task.expiry_mode).toBe('end_of_day');
    expect(task.expires_after_minutes).toBeNull();
    const localExpiry = new Intl.DateTimeFormat('en-CA', {
      timeZone: Intl.DateTimeFormat().resolvedOptions().timeZone,
      year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
    }).formatToParts(new Date(task.expires_at));
    const part = (name: string) => localExpiry.find((p) => p.type === name)?.value;
    expect(`${part('year')}-${part('month')}-${part('day')}`).toBe(plusDays(copy.due_date, 1));
    expect(`${part('hour')}:${part('minute')}`).toBe('00:00');
  }
  await page.goto(`/tasks/${copies[0].id}/edit`);
  await expect(page.getByLabel('When does it expire?', { exact: true })).toHaveValue('end_of_day');
  await page.getByLabel('When does it expire?', { exact: true }).selectOption('family');
  await page.getByTestId('task-form-submit').click();
  await page.getByTestId('scope-prompt-occurrence').check();
  await page.getByTestId('scope-prompt-save').click();
  await expect(page).toHaveURL(/\/tasks$/);
  const edited = await page.request.get(`/api/v1/tasks/${copies[0].id}`);
  expect(edited.ok()).toBeTruthy();
  expect((await edited.json() as { expiry_mode: string }).expiry_mode).toBe('family');
  await page.goto('/tasks/new');
  await page.locator('button.chip', { hasText: 'E2E midnight template' }).click();
  await expect(page.getByLabel('When does it expire?', { exact: true })).toHaveValue('end_of_day');
  expect(problems).toEqual([]);
});

function plusDays(date: string, days: number): string {
  const value = new Date(`${date}T00:00:00Z`);
  value.setUTCDate(value.getUTCDate() + days);
  return value.toISOString().slice(0, 10);
}

async function listTaskCopies(page: Page): Promise<TaskCopy[]> {
  const res = await page.request.get('/api/v1/tasks', { params: { limit: '200' } });
  expect(res.ok()).toBeTruthy();
  const body = (await res.json()) as { tasks: TaskCopy[] };
  return body.tasks;
}
