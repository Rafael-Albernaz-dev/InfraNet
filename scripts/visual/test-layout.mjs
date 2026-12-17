import fs from 'node:fs';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { chromium } from '../../frontend/node_modules/@playwright/test/index.mjs';
import { createServer } from '../../frontend/node_modules/vite/dist/node/index.js';
import { prepareMenuScene } from './menu-scenes.mjs';
import { measureGroupedInventory, measureWorkspaceSwitch, prepareLoadingScene } from './workspace-switch.mjs';
import { checkLayoutGuard, sceneReference, validateSceneCoverage } from '../../quality/layout/layout-guard.mjs';

checkLayoutGuard();
const read = (name) => JSON.parse(fs.readFileSync(name, 'utf8'));
const reference = 'frontend/visual/reference';
const scenes = read('frontend/visual/layout-scenes.json');
validateSceneCoverage(scenes, reference);
const requested = process.argv.flatMap((arg, i, args) => (arg === '--scene' ? [args[i + 1]] : [])).filter(Boolean);
if (requested.some((id) => !scenes.some((scene) => scene.id === id))) throw Error('Cena desconhecida');
const workspaceOnly = process.argv.includes('--workspace-only');
const groupOnly = process.argv.includes('--group-only');
const selected = workspaceOnly || groupOnly ? [] : requested.length ? scenes.filter((scene) => requested.includes(scene.id)) : scenes;
const out = path.resolve('build/layout');
fs.mkdirSync(out, { recursive: true });
const results = [];
const server = await createServer({
  root: path.resolve('frontend'),
  cacheDir: path.join(out, groupOnly ? 'vite-group-cache' : 'vite-cache'),
  server: { host: '127.0.0.1', port: 0, strictPort: true },
});
await server.listen();
const address = server.httpServer.address();
const browser = await chromium.launch({ executablePath: '/usr/bin/google-chrome', headless: true });
try {
  if (workspaceOnly) {
    const transition = await measureWorkspaceSwitch(browser, `http://127.0.0.1:${address.port}`);
    console.log('workspace switch', JSON.stringify(transition));
    if (!transition.pass) process.exitCode = 1;
  }
  if (groupOnly) {
    const grouped = await measureGroupedInventory(browser, `http://127.0.0.1:${address.port}`);
    console.log('inventory grouped paint ms', JSON.stringify(grouped));
    if (!grouped.pass) process.exitCode = 1;
  }
  for (const scene of selected) {
    for (const [theme, suffix] of [['light', 'claro'], ['dark', 'escuro']]) {
      if (scene.themes && !scene.themes.includes(suffix)) continue;
      const id = `${scene.id}-${suffix}`;
      let page = await browser.newPage({ viewport: { width: 1440, height: 900 }, deviceScaleFactor: 1, reducedMotion: 'reduce' });
      if (scene.elapsedMs) await page.clock.install();
      if (scene.now) await page.clock.setFixedTime(new Date(scene.now));
      const errors = [];
      page.context().on('weberror', (e) => errors.push(e.error().message));
      const params = new URLSearchParams({ scene: scene.id, theme });
      if (scene.fixtureScene) params.set('fixtureScene', scene.fixtureScene);
      await page.goto(`http://127.0.0.1:${address.port}/visual/layout.html?${params}`);
      if (scene.menuActions) {
        try {
          page = await prepareMenuScene(page, scene.menuActions);
        } catch (error) {
          errors.push(`menuActions: ${error.message.split('\n').slice(0, 4).join(' ').trim()}`);
        }
      }
      await page.locator('[data-layout-ready]').waitFor({ state: 'attached' });
      await page.evaluate(() => document.fonts.ready);
      if (scene.workspaceTab) await prepareLoadingScene(page, scene);
      if (scene.device) {
        await page.getByRole('heading', { name: scene.device, exact: true }).waitFor();
        if (scene.tab) await page.getByRole('tab', { name: scene.tab, exact: true }).click();
        if (scene.sub) await page.getByRole('tab', { name: scene.sub, exact: true }).click();
        for (const step of scene.prepare || []) {
          await page.getByRole('button', { name: step.button, exact: true }).click();
          await page.getByRole('cell', { name: step.ready, exact: true }).waitFor();
        }
        for (const step of scene.actions || []) {
          const region = step.dialog ? page.getByRole('dialog') : page;
          const control = step.summary
            ? region.getByRole('row').filter({ hasText: step.rowText }).locator('summary').filter({ hasText: step.summary }).first()
            : region.getByRole(step.role, { name: step.name, exact: true }).first();
          if (step.value === undefined) await control.click();
          else await control.selectOption(step.value);
          if (step.selected && (await control.getAttribute('aria-selected')) !== 'true') {
            errors.push(`A aba ${step.name} ficou inativa depois do clique`);
          }
        }
        if (scene.ready) await page.getByText(scene.ready, { exact: true }).first().waitFor();
      }
      for (const step of scene.collectorActions || []) {
        const region = step.dialog ? page.getByRole('dialog') : page;
        const locator = step.role === 'label'
          ? region.getByLabel(step.name, { exact: true })
          : region.getByRole(step.role, { name: step.name, exact: true });
        const control = locator.first();
        if (step.value !== undefined) await control.selectOption(step.value);
        else if (step.fill !== undefined) await control.fill(step.fill);
        else await control.click();
        if (step.blur) await control.blur();
      }
      if (scene.ready && !scene.device) await page.getByText(scene.ready, { exact: true }).first().waitFor();
      await page.mouse.move(0, 0);
      if (!scene.preserveScroll) await page.evaluate(() => window.scrollTo(0, 0));
      await page.evaluate(() => new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve))));
      await page.addStyleTag({ content: '*,*::before,*::after{animation:none!important;transition:none!important;caret-color:transparent!important}' });
      const domAudit = await page.evaluate(() => {
        const overflowTables = [];
        for (const wrap of document.querySelectorAll('.rolavel')) {
          const table = wrap.querySelector('table');
          const label = wrap.closest('[aria-label]')?.getAttribute('aria-label') || table?.getAttribute('aria-label') || 'table';
          if (wrap.clientWidth > 0 && wrap.scrollWidth > wrap.clientWidth) {
            overflowTables.push({ label, scrollWidth: wrap.scrollWidth, clientWidth: wrap.clientWidth });
          }
        }
        const text = document.body.innerText || '';
        const badTokens = text.match(/\b(undefined|NaN|null)\b|\[object\b/g) || [];
        return { overflowTables, badTokens };
      });
      if (!scene.allowTableOverflow && domAudit.overflowTables.length > 0) {
        errors.push(`tableOverflow: ${JSON.stringify(domAudit.overflowTables)}`);
      }
      if (domAudit.badTokens.length > 0) {
        errors.push(`badTextTokens: ${domAudit.badTokens.slice(0, 5).join(', ')}`);
      }
      const capture = path.join(out, id + '.png');
      if (scene.clipCard) await page.locator(scene.clipCard.selector).screenshot({ path: capture });
      else await page.screenshot({ path: capture, fullPage: scene.fullPage ?? true });
      const ref = sceneReference(scene, scenes);
      const compare = [
        'scripts/visual/compare-layout.py',
        `${ref.referenceDir || reference}/${ref.reference}-${suffix}.png`,
        capture,
        path.join(out, id),
      ];
      if (scene.clipCard?.reference) compare.push(JSON.stringify(scene.clipCard.reference));
      const compared = spawnSync('python3', compare, { encoding: 'utf8' });
      const metric = compared.stdout.trim() ? JSON.parse(compared.stdout) : { pass: false, reason: compared.stderr };
      results.push({ id, ...metric, errors, pass: metric.pass && errors.length === 0 });
      console.log(id, JSON.stringify(results.at(-1)));
      await page.context().close();
    }
  }
} finally {
  await browser.close();
  await server.close();
}
if (!workspaceOnly && !groupOnly) {
  fs.writeFileSync(path.join(out, 'results.json'), JSON.stringify({ at: new Date().toISOString(), results }, null, 2) + '\n');
  const passed = results.filter((r) => r.pass).length;
  console.log(`layout: ${passed}/${results.length} PASS`);
  if (passed !== results.length) process.exitCode = 1;
}
