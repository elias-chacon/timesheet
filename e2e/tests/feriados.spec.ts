import { Locator, Page } from '@playwright/test';

import { expect, test } from './app';
import { COL, celula, criarPrimeiraPlanilha, linhaDaData, primeiroDiaPendente } from './painel';

/** "17/12/2026" → "2026-12-17". */
function iso(dataBr: string): string {
  const [d, m, a] = dataBr.split('/');
  return `${a}-${m}-${d}`;
}

async function abrirAbaFeriados(page: Page): Promise<Locator> {
  await page.getByRole('button', { name: 'Configurações' }).first().click();
  const dialogo = page.locator('app-settings-dialog');
  await dialogo.getByRole('tab', { name: 'Feriados' }).click();
  const aba = dialogo.locator('app-feriados-form');
  await expect(aba.getByRole('table', { name: 'Feriados nacionais' })).toBeVisible();
  return aba;
}

async function fecharConfiguracoes(page: Page): Promise<void> {
  await page.locator('app-settings-dialog').getByRole('button', { name: 'Cancelar' }).click();
  await expect(page.locator('app-settings-dialog')).toHaveCount(0);
}

function chipDoDia(page: Page, data: string): Locator {
  return celula(linhaDaData(page, data), COL.atividade).locator('ts-status-chip.absence');
}

test('aba Feriados: nacionais calculados, feriado e férias preenchem e limpam a planilha (RF23, RF25, RF26, RN33)', async ({
  app,
}) => {
  const { page } = app;
  await criarPrimeiraPlanilha(page);
  const ano = new Date().getFullYear();

  // Nacionais do ano calculados pelo app (RN39).
  let aba = await abrirAbaFeriados(page);
  await expect(aba.getByTestId(`feriado-${ano}-12-25`)).toContainText('Natal');
  await expect(aba.getByTestId(`feriado-${ano}-12-25`)).toContainText('Calculado');
  await expect(
    aba.getByTestId(`feriado-${ano}-02-16`).or(aba.locator('.facultativo').first()),
  ).toContainText('Ponto facultativo');

  // Feriado manual num dia livre: o dia vira "Feriado" com o motivo.
  const dia = await (async () => {
    await fecharConfiguracoes(page);
    return primeiroDiaPendente(page);
  })();
  aba = await abrirAbaFeriados(page);
  await aba.getByTestId('feriado-data').fill(iso(dia));
  await aba.getByTestId('feriado-motivo').fill('Ponte de teste');
  await aba.getByRole('button', { name: 'Incluir' }).first().click();
  await expect(page.getByText(/Feriado incluído: 1 dia preenchido/)).toBeVisible();
  await expect(aba.getByTestId(`feriado-${iso(dia)}`)).toContainText('Manual');
  await fecharConfiguracoes(page);
  await expect(chipDoDia(page, dia)).toContainText('Feriado');

  // Excluir limpa o dia.
  aba = await abrirAbaFeriados(page);
  await aba.getByRole('button', { name: 'Excluir Ponte de teste' }).click();
  await page.locator('ts-confirm-dialog').getByRole('button', { name: 'Excluir' }).click();
  await expect(page.getByText(/Feriado excluído: 1 dia limpo/)).toBeVisible();
  await fecharConfiguracoes(page);
  await expect(linhaDaData(page, dia)).toContainText('Sem lançamento');

  // Férias de um dia: "Férias" com a observação; excluir limpa.
  aba = await abrirAbaFeriados(page);
  await aba.getByTestId('ferias-inicio').fill(iso(dia));
  await aba.getByTestId('ferias-fim').fill(iso(dia));
  await aba.getByTestId('ferias-observacao').fill('Folga de teste');
  await aba.getByTestId('form-ferias').getByRole('button', { name: 'Incluir' }).click();
  await expect(page.getByText(/Férias incluídas: 1 dia preenchido/)).toBeVisible();
  await fecharConfiguracoes(page);
  await expect(chipDoDia(page, dia)).toContainText('Férias');

  // Aplicar de novo não muda nada.
  await page.getByTestId('aplicar-feriados').click();
  await expect(page.getByText('Planilhas já estavam em dia')).toBeVisible();

  aba = await abrirAbaFeriados(page);
  await aba.getByRole('button', { name: /^Excluir férias de / }).click();
  await page.locator('ts-confirm-dialog').getByRole('button', { name: 'Excluir' }).click();
  await expect(page.getByText(/Férias excluídas: 1 dia limpo/)).toBeVisible();
  await fecharConfiguracoes(page);
  await expect(linhaDaData(page, dia)).toContainText('Sem lançamento');
});
