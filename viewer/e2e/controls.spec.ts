import { test, expect } from '@playwright/test';

/**
 * AICiv Viewer control bar e2e tests.
 * Requires game server on :8080 and Vite dev server on :5173.
 */

test.describe('Control bar UI elements', () => {
  test.beforeEach(async ({ page }) => {
    await page.goto('/');
    await expect(page.locator('#connection-status')).toHaveText('Connected', { timeout: 8000 });
  });

  test('pause button is visible', async ({ page }) => {
    const btn = page.locator('#btn-pause');
    await expect(btn).toBeVisible();
    await expect(btn).toHaveText('Pause');
  });

  test('speed selector is visible with default 1x', async ({ page }) => {
    const select = page.locator('#speed-select');
    await expect(select).toBeVisible();
    const value = await select.inputValue();
    expect(value).toBe('1');
  });

  test('spawn agent input and button are visible', async ({ page }) => {
    await expect(page.locator('#spawn-name')).toBeVisible();
    await expect(page.locator('#btn-spawn-agent')).toBeVisible();
  });

  test('coordinate display is visible', async ({ page }) => {
    const coord = page.locator('#coord-display');
    await expect(coord).toBeVisible();
  });
});

test.describe('Pause button toggles simulation', () => {
  test('clicking pause changes button text to Resume', async ({ page }) => {
    await page.goto('/');
    await expect(page.locator('#connection-status')).toHaveText('Connected', { timeout: 8000 });
    // Wait for at least one delta so we know we're connected
    await page.waitForTimeout(1000);

    const btn = page.locator('#btn-pause');
    await btn.click();

    // After clicking, the button should say Resume after next delta arrives
    await expect(btn).toHaveText('Resume', { timeout: 3000 });

    // Click again to resume
    await btn.click();
    await expect(btn).toHaveText('Pause', { timeout: 3000 });
  });

  test('tick counter stops advancing when paused', async ({ page }) => {
    await page.goto('/');
    await expect(page.locator('#connection-status')).toHaveText('Connected', { timeout: 8000 });
    await page.waitForTimeout(1000);

    // Pause
    await page.locator('#btn-pause').click();
    await expect(page.locator('#btn-pause')).toHaveText('Resume', { timeout: 3000 });

    // Record tick, wait, check it hasn't advanced much
    const tick1 = parseInt(await page.locator('#tick-display').textContent() ?? '0', 10);
    await page.waitForTimeout(2000);
    const tick2 = parseInt(await page.locator('#tick-display').textContent() ?? '0', 10);

    // When paused, tick should not advance (allow ±1 for in-flight delta)
    expect(tick2 - tick1).toBeLessThanOrEqual(1);

    // Resume and verify ticks advance again
    await page.locator('#btn-pause').click();
    await page.waitForTimeout(2000);
    const tick3 = parseInt(await page.locator('#tick-display').textContent() ?? '0', 10);
    expect(tick3).toBeGreaterThan(tick2);
  });
});

test.describe('Speed dropdown changes tick rate', () => {
  test('changing speed to 2x makes ticks advance faster', async ({ page }) => {
    await page.goto('/');
    await expect(page.locator('#connection-status')).toHaveText('Connected', { timeout: 8000 });
    await page.waitForTimeout(500);

    // Measure tick rate at 1x
    const t1 = parseInt(await page.locator('#tick-display').textContent() ?? '0', 10);
    await page.waitForTimeout(2000);
    const t2 = parseInt(await page.locator('#tick-display').textContent() ?? '0', 10);
    const rate1x = t2 - t1;

    // Switch to 2x
    await page.locator('#speed-select').selectOption('2');
    await page.waitForTimeout(500); // let server apply

    const t3 = parseInt(await page.locator('#tick-display').textContent() ?? '0', 10);
    await page.waitForTimeout(2000);
    const t4 = parseInt(await page.locator('#tick-display').textContent() ?? '0', 10);
    const rate2x = t4 - t3;

    // 2x should produce notably more ticks (allow some variance)
    expect(rate2x).toBeGreaterThan(rate1x * 1.3);

    // Reset to 1x
    await page.locator('#speed-select').selectOption('1');
  });
});

test.describe('Spawn agent creates new agent', () => {
  test('spawning increases agent count', async ({ page }) => {
    await page.goto('/');
    await expect(page.locator('#connection-status')).toHaveText('Connected', { timeout: 8000 });
    await page.waitForTimeout(1500);

    const before = parseInt(await page.locator('#agent-count').textContent() ?? '0', 10);

    // Type name and click spawn
    await page.locator('#spawn-name').fill('TestSpawn');
    await page.locator('#btn-spawn-agent').click();

    // Wait for delta to reflect the new agent
    await page.waitForTimeout(2000);
    const after = parseInt(await page.locator('#agent-count').textContent() ?? '0', 10);

    expect(after).toBeGreaterThan(before);
  });
});

test.describe('Agent detail shows skills', () => {
  test('clicking agent shows detail panel with skills section', async ({ page }) => {
    await page.goto('/');
    await expect(page.locator('#connection-status')).toHaveText('Connected', { timeout: 8000 });
    await page.waitForTimeout(2000);

    // Click first agent in sidebar
    const firstRow = page.locator('#agent-list .agent-row').first();
    await expect(firstRow).toBeVisible({ timeout: 5000 });
    await firstRow.click();

    // Agent detail panel should be visible
    const detail = page.locator('#agent-detail');
    await expect(detail).toBeVisible();

    // Skills section exists
    const skills = detail.locator('.ad-skills');
    await expect(skills).toBeVisible();
  });
});
