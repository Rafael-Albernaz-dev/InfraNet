function sceneControl(page, step) {
  if (step.selector) return page.locator(step.selector).first();
  return page.getByRole(step.role, { name: step.name, exact: step.exact ?? true }).first();
}

const timeout = 4500;

export async function prepareMenuScene(page, steps) {
  await page.locator('nav.side > a[href="#equipamentos"]').click({ timeout });
  for (const step of steps) {
    const control = sceneControl(page, step);
    await control.waitFor({ timeout });
    if (step.action === 'ready') continue;
    if (step.action === 'ctrl') {
      await control.dispatchEvent('click', { ctrlKey: true, button: 0 }, { timeout });
    } else if (step.action === 'double') {
      await control.dblclick({ timeout });
    } else if (step.action === 'scroll') {
      await control.evaluate((element) => { element.scrollTop = 900; });
      const headerStayedVisible = await control.evaluate((element) => {
        const header = element.querySelector('thead');
        if (!header || element.scrollTop <= 0) return false;
        return Math.abs(header.getBoundingClientRect().top - element.getBoundingClientRect().top) <= 1;
      });
      if (!headerStayedVisible) throw new Error('Cabeçalho saiu da vista ao rolar a tabela');
    } else {
      await control.click({ button: step.action === 'context' ? 'right' : 'left', timeout });
    }
  }
}
