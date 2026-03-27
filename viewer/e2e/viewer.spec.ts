import { test, expect } from '@playwright/test';

/**
 * AICiv Viewer e2e tests.
 * Requires game server on :8080 and Vite dev server on :5173.
 */

test.describe('Viewer loads and connects', () => {
  test.beforeEach(async ({ page }) => {
    await page.goto('/');
  });

  test('page title is AICiv', async ({ page }) => {
    await expect(page).toHaveTitle(/AICiv/i);
  });

  test('connection status reaches Connected', async ({ page }) => {
    const status = page.locator('#connection-status');
    await expect(status).toHaveText('Connected', { timeout: 8000 });
  });

  test('Phaser canvas is present and non-zero size', async ({ page }) => {
    const canvas = page.locator('canvas').first();
    await expect(canvas).toBeVisible({ timeout: 8000 });
    const box = await canvas.boundingBox();
    expect(box).not.toBeNull();
    expect(box!.width).toBeGreaterThan(100);
    expect(box!.height).toBeGreaterThan(100);
  });
});

test.describe('HUD displays live data', () => {
  test.beforeEach(async ({ page }) => {
    await page.goto('/');
    // Wait for connection
    await expect(page.locator('#connection-status')).toHaveText('Connected', { timeout: 8000 });
    // Wait for at least one tick to arrive
    await page.waitForTimeout(1500);
  });

  test('tick counter is a positive number', async ({ page }) => {
    const tickText = await page.locator('#tick-display').textContent();
    const tick = parseInt(tickText ?? '0', 10);
    expect(tick).toBeGreaterThan(0);
  });

  test('time display shows Day and hour', async ({ page }) => {
    const timeText = await page.locator('#time-display').textContent();
    expect(timeText).toMatch(/Day\s+\d+/);
    expect(timeText).toMatch(/\d{2}:\d{2}/);
  });

  test('weather display is a known value', async ({ page }) => {
    const weather = await page.locator('#weather-display').textContent();
    expect(['clear', 'cloudy', 'rain', 'storm']).toContain(weather?.trim());
  });

  test('agent count is at least 1', async ({ page }) => {
    const countText = await page.locator('#agent-count').textContent();
    const count = parseInt(countText ?? '0', 10);
    expect(count).toBeGreaterThanOrEqual(1);
  });
});

test.describe('Sidebar renders agents', () => {
  test.beforeEach(async ({ page }) => {
    await page.goto('/');
    await expect(page.locator('#connection-status')).toHaveText('Connected', { timeout: 8000 });
    await page.waitForTimeout(1500);
  });

  test('agent list has at least one entry', async ({ page }) => {
    const rows = page.locator('#agent-list .agent-row');
    await expect(rows.first()).toBeVisible({ timeout: 5000 });
    const count = await rows.count();
    expect(count).toBeGreaterThanOrEqual(1);
  });

  test('each agent row shows name and hp', async ({ page }) => {
    const firstRow = page.locator('#agent-list .agent-row').first();
    await expect(firstRow).toBeVisible({ timeout: 5000 });

    const name = firstRow.locator('.agent-name');
    const hp = firstRow.locator('.agent-hp');
    await expect(name).toBeVisible();
    await expect(hp).toBeVisible();

    const hpText = await hp.textContent();
    expect(hpText).toMatch(/\d+hp/);
  });
});

test.describe('Tick counter advances', () => {
  test('tick increments over time', async ({ page }) => {
    await page.goto('/');
    await expect(page.locator('#connection-status')).toHaveText('Connected', { timeout: 8000 });
    await page.waitForTimeout(500);

    const tick1 = parseInt(await page.locator('#tick-display').textContent() ?? '0', 10);
    await page.waitForTimeout(2000);
    const tick2 = parseInt(await page.locator('#tick-display').textContent() ?? '0', 10);

    expect(tick2).toBeGreaterThan(tick1);
  });
});

test.describe('Canvas renders world (not blank)', () => {
  test('canvas screenshot has non-uniform pixels after snapshot', async ({ page }) => {
    await page.goto('/');
    await expect(page.locator('#connection-status')).toHaveText('Connected', { timeout: 8000 });
    // Give Phaser time to receive snapshot and render tiles
    await page.waitForTimeout(3000);

    const canvas = page.locator('canvas').first();
    const screenshot = await canvas.screenshot();
    // A non-blank canvas screenshot must be larger than a few hundred bytes
    // (a solid-colour image compresses to ~100 bytes; real content is much larger)
    expect(screenshot.length).toBeGreaterThan(5000);
  });
});

test.describe('WebSocket reconnect', () => {
  test('status shows reconnecting when server goes away', async ({ page, context }) => {
    await page.goto('/');
    await expect(page.locator('#connection-status')).toHaveText('Connected', { timeout: 8000 });

    // Block the websocket endpoint so the next reconnect attempt fails, then
    // close the current socket from the JS side to trigger a reconnect.
    await context.route('**/viewer', route => route.abort());

    await page.evaluate(() => {
      // Find the WebSocket by duck-typing: close any open WS connections
      const ws = (window as any).__aicivWs;
      if (ws) ws.close();
    });

    await expect(page.locator('#connection-status')).toHaveText(/Reconnect/i, { timeout: 8000 });
  });
});
