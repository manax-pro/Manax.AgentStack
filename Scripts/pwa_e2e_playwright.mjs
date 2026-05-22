#!/usr/bin/env node
import process from 'node:process';

const baseURL = process.env.MANAX_E2E_BASE_URL || '';
const username = process.env.MANAX_E2E_USERNAME || 'manax';
const password = process.env.MANAX_E2E_PASSWORD || '';

if (!baseURL || !password) {
  console.log('SKIP: set MANAX_E2E_BASE_URL and MANAX_E2E_PASSWORD to run the browser-level PWA smoke test.');
  process.exit(0);
}

let chromium;
try {
  ({ chromium } = await import('playwright'));
} catch (error) {
  console.log('SKIP: playwright package is not installed. Install it in an external test workspace with npm i -D playwright.');
  process.exit(0);
}

const browser = await chromium.launch({ headless: true });
const page = await browser.newPage();
try {
  await page.goto(`${baseURL}/manax`, { waitUntil: 'networkidle' });
  if (await page.locator('input[name="username"]').count()) {
    await page.fill('input[name="username"]', username);
    await page.fill('input[name="password"]', password);
    await Promise.all([
      page.waitForLoadState('networkidle'),
      page.click('button[type="submit"]'),
    ]);
  }
  for (const path of ['/manax/people', '/manax/knowledge', '/manax/logs', '/manax/comms', '/manax/deployment/maturity', '/manax/deployment/conformance', '/manax/deployment/reliability']) {
    await page.goto(`${baseURL}${path}`, { waitUntil: 'networkidle' });
    await page.locator('main').waitFor({ timeout: 10000 });
  }
  await page.goto(`${baseURL}/manax/people`, { waitUntil: 'networkidle' });
  await page.locator('text=Manual fact editor').waitFor({ timeout: 10000 });
  await page.locator('text=Provider-backed actions').waitFor({ timeout: 10000 });
  await page.goto(`${baseURL}/manax/deployment/maturity`, { waitUntil: 'networkidle' });
  await page.locator('text=Redacted fixture upload wizard').waitFor({ timeout: 10000 });
  await page.goto(`${baseURL}/manax/deployment/conformance`, { waitUntil: 'networkidle' });
  await page.locator('text=Provider fixture schema lint').waitFor({ timeout: 10000 });
  await page.locator('text=Evidence signature verifier bridge').waitFor({ timeout: 10000 });
  await page.goto(`${baseURL}/manax/deployment/reliability`, { waitUntil: 'networkidle' });
  await page.locator('text=Versioned provider schemas').waitFor({ timeout: 10000 });
  await page.locator('text=Signed evidence-pack import gate').waitFor({ timeout: 10000 });
  const forbiddenRawBody = process.env.MANAX_E2E_FORBIDDEN_RAW_BODY || '';
  if (forbiddenRawBody) {
    for (const path of ['/manax/comms', '/manax/deployment/evidence', '/manax/deployment/maturity', '/manax/deployment/reliability']) {
      await page.goto(`${baseURL}${path}`, { waitUntil: 'networkidle' });
      const bodyText = await page.locator('body').innerText();
      if (bodyText.includes(forbiddenRawBody)) {
        throw new Error(`Raw communication body sentinel leaked on ${path}`);
      }
    }
  }
  console.log('OK: browser-level PWA smoke test passed.');
} finally {
  await browser.close();
}
