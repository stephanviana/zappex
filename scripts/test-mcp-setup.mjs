import assert from 'node:assert/strict';

export async function assertAgentSetup(page) {
  const section = page.getByRole('region', { name: 'Agentes MCP' });
  await section
    .getByText('Nenhum agente conectado.', { exact: false })
    .waitFor();
  assert.equal(
    await section.getByRole('button', { name: 'Instalar MCP' }).count(),
    0,
  );
  await section.getByRole('button', { name: 'Conectar outro agente' }).click();
  const dialog = page.getByRole('dialog', { name: 'Conectar outro agente' });
  const selector = dialog.getByRole('combobox', { name: 'Agente MCP' });
  assert.equal(await selector.inputValue(), 'manual');
  await dialog.getByRole('button', { name: 'Gerar configuração' }).waitFor();
  await selector.selectOption('codex');
  await dialog
    .getByRole('button', { name: 'Instalar MCP', exact: true })
    .waitFor();
  await selector.selectOption('antigravity');
  await dialog
    .getByRole('button', { name: 'Instalar MCP', exact: true })
    .waitFor();
  await selector.selectOption('manual');
  await dialog.getByRole('button', { name: 'Fechar', exact: true }).click();
  await dialog.waitFor({ state: 'hidden' });
}
