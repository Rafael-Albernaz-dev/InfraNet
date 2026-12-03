import { writeFile } from 'node:fs/promises';

const selectors = {
  inventory: 'main table[aria-label="Lista de equipamentos"] tbody tr',
  ppp: 'main .ppp-menu table tbody tr',
  sheet: 'main section[aria-label="Ficha do equipamento"] h1',
  log: 'main .equipment-sheet .block[data-state="ready"]',
  skeleton: 'main .screen-read-skeleton',
};

async function paintedAfterClick(control, selector, text = '', samples = []) {
  const sample = await control.evaluate(async (node, { selector, text }) => {
    const start = performance.now();
    node.click();
    const handlerMs = performance.now() - start;
    const visible = () => Array.from(document.querySelectorAll(selector)).some(
      (element) => element.getClientRects().length > 0 && (!text || element.textContent.includes(text)),
    );
    while (!visible()) {
      if (performance.now() - start >= 2500) return null;
      await new Promise(requestAnimationFrame);
    }
    const visibleMs = performance.now() - start;
    await new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve)));
    return { handlerMs, visibleMs, paintMs: Math.round((performance.now() - start) * 10) / 10 };
  }, { selector, text });
  if (sample) samples.push(sample);
  return sample?.paintMs ?? null;
}

const stageP95 = (samples) => Object.fromEntries(
  ['handlerMs', 'visibleMs', 'paintMs'].map((stage) => [stage, p95(samples.map((sample) => sample[stage]))]),
);

const p95 = (samples) => samples.includes(null) ? null : [...samples].sort((a, b) => a - b)[Math.ceil(samples.length * 0.95) - 1];

export async function measureWorkspaceSwitch(browser, baseURL) {
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 }, reducedMotion: 'reduce' });
  const errors = [];
  page.on('pageerror', (error) => errors.push(error.message));
  try {
    await page.goto(baseURL + '/visual/layout.html?scene=ws-load-benchmark', { waitUntil: 'domcontentloaded' });
    const ws = page.getByRole('tablist', { name: 'Abas abertas' });
    const tab = (name) => ws.getByTitle(name, { exact: true });
    const initial = await paintedAfterClick(tab('Equipamentos'), selectors.skeleton);
    console.log('workspace first skeleton ms', initial);
    await page.locator(selectors.inventory).first().waitFor({ state: 'visible' });
    await tab('PPP · Sessões PPPoE').click();
    await page.locator(selectors.ppp).first().waitFor({ state: 'visible' });
    const profilePath = process.env.WORKSPACE_CPU_PROFILE;
    const devtools = profilePath && await page.context().newCDPSession(page);
    if (devtools) await devtools.send('Profiler.start', {}).catch(async () => {
      await devtools.send('Profiler.enable');
      await devtools.send('Profiler.start');
    });
    const workspace = [];
    const inventorySamples = [];
    const pppSamples = [];
    for (let i = 0; i < 10; i++) {
      if (workspace.includes(null)) break;
      workspace.push(await paintedAfterClick(tab('Equipamentos'), selectors.inventory, '', inventorySamples));
      workspace.push(await paintedAfterClick(tab('PPP · Sessões PPPoE'), selectors.ppp, '', pppSamples));
    }

    if (devtools) {
      const { profile } = await devtools.send('Profiler.stop');
      await writeFile(profilePath, JSON.stringify(profile));
      await devtools.detach();
    }
    console.log('workspace opened tabs p95 ms', p95(workspace));
    console.log('workspace stages by tab', JSON.stringify({ inventory: stageP95(inventorySamples), ppp: stageP95(pppSamples) }));
    await tab('CCR-CENTRO').click();
    await page.getByRole('heading', { name: 'CCR-CENTRO', exact: true }).waitFor();
    const sheetTabs = page.getByRole('tablist', { name: 'Ficha do equipamento' });
    const sheetTab = (name) => sheetTabs.getByRole('tab', { name, exact: true });
    await sheetTab('Log').click();
    await page.locator(selectors.log).filter({ hasText: 'Log do equipamento' }).first().waitFor();
    await sheetTab('PPP').click();
    const pppSheet = 'main .equipment-sheet table tbody tr';
    await page.locator(pppSheet).first().waitFor();
    const sheet = [];
    for (let i = 0; i < 10; i++) {
      if (sheet.includes(null)) break;
      sheet.push(await paintedAfterClick(sheetTab('Log'), selectors.log, 'Log do equipamento'));
      sheet.push(await paintedAfterClick(sheetTab('PPP'), pppSheet));
    }
    const result = { firstSkeletonMs: initial, workspaceP95Ms: p95(workspace), sheetP95Ms: p95(sheet), errors };
    return { ...result, pass: errors.length === 0 && [
      result.firstSkeletonMs, result.workspaceP95Ms, result.sheetP95Ms,
    ].every((ms) => ms !== null && ms <= 100) };
  } catch (error) {
    console.error('workspace fixture errors', errors);
    console.error('workspace fixture headings', await page.getByRole('heading').allTextContents());
    console.error('workspace fixture tabs', await page.getByRole('tab').allTextContents());
    throw error;
  } finally {
    await page.close();
  }
}

export async function measureGroupedInventory(browser, baseURL) {
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 }, reducedMotion: 'reduce' });
  const errors = [];
  page.on('pageerror', (error) => errors.push(error.message));
  const groupedRows = 'main .visao-grupo tbody tr[data-device-id]';
  const groupedTables = 'main .visao-grupo table';
  try {
    await page.goto(baseURL + '/visual/layout.html?scene=ws-group-benchmark');
    await page.locator('nav.side > a[href="#equipamentos"]').click();
    const grouped = page.getByRole('button', { name: 'Por grupo', exact: true });
    const ungrouped = page.getByRole('button', { name: 'Uma tabela', exact: true });
    const inventory = page.locator(selectors.inventory).first();
    await inventory.waitFor({ state: 'visible' });
    const samples = [];
    for (let i = 0; i < 5; i++) {
      samples.push(await paintedAfterClick(grouped, groupedRows));
      const devices = await page.locator(groupedRows).count();
      const groups = await page.locator(groupedTables).count();
      if (devices !== 400 || groups !== 15) {
        throw Error(`A fixture renderizou ${devices} equipamentos em ${groups} grupos`);
      }
      await ungrouped.click();
      await inventory.waitFor({ state: 'visible' });
    }
    return {
      samples,
      errors,
      pass: errors.length === 0 && samples.every((ms) => ms !== null && ms <= 300),
    };
  } finally {
    await page.close();
  }
}

export async function prepareLoadingScene(page, scene) {
  await page.getByRole('tablist', { name: 'Abas abertas' }).getByTitle(scene.workspaceTab, { exact: true }).click();
  if (scene.sheetTab) {
    await page.getByRole('tablist', { name: 'Ficha do equipamento' }).getByRole('tab', { name: scene.sheetTab, exact: true }).click();
  }
  await page.locator(selectors.skeleton).filter({ visible: true }).first().waitFor();
  if (scene.elapsedMs) await page.clock.runFor(scene.elapsedMs);
}
