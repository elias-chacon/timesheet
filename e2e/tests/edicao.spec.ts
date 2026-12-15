import { Locator, Page } from '@playwright/test';

import { expect, test } from './app';
import {
  COL,
  celula,
  criarPrimeiraPlanilha,
  linhaDaData,
  pendencias,
  primeiroDiaPendente,
} from './painel';

/** Duplo clique na coluna Data (não editável) abre a tela detalhada (RF06). */
async function abrirEdicao(page: Page, data: string, indice = 0): Promise<Locator> {
  await celula(linhaDaData(page, data).nth(indice), COL.data).dblclick();
  const dialogo = page.locator('app-entry-dialog');
  await expect(dialogo).toBeVisible();
  return dialogo;
}

function calculo(dialogo: Locator): Locator {
  return dialogo.getByTestId('horas-calculadas');
}

async function confirmarExclusao(page: Page): Promise<void> {
  const confirmacao = page.locator('ts-confirm-dialog');
  await expect(confirmacao).toContainText('Não dá para desfazer');
  await confirmacao.getByRole('button', { name: 'Excluir' }).click();
}

test('tela detalhada mostra o cálculo do Go, salva todos os campos e reabre preenchida (RF06, RN02, RN03)', async ({
  app,
}) => {
  const { page } = app;
  await criarPrimeiraPlanilha(page);
  const data = await primeiroDiaPendente(page);

  let dialogo = await abrirEdicao(page, data);
  await expect(dialogo.getByTestId('subtitulo')).toContainText(data);
  await expect(calculo(dialogo)).toContainText('sem ticket: linha não soma horas');

  await dialogo.getByLabel('Ticket').fill('PROJ-9');
  await dialogo.getByLabel('Ajuste de horas').fill('+1h');
  await expect(calculo(dialogo)).toContainText('09:00');
  await expect(calculo(dialogo)).toContainText('8h ÷ 1 linha no dia + 1h');
  await dialogo.getByLabel('Elemento PEP').fill('PEP-42');
  await dialogo.getByLabel('Tarefa').fill('Revisão do diálogo');
  await dialogo.getByRole('button', { name: 'Salvar' }).click();

  await expect(dialogo).toHaveCount(0);
  await expect(page.getByText('Lançamento salvo')).toBeVisible();
  const linha = linhaDaData(page, data);
  await expect(celula(linha, COL.ticket)).toHaveText('PROJ-9');
  await expect(celula(linha, COL.horas)).toHaveText('09:00');

  dialogo = await abrirEdicao(page, data);
  await expect(dialogo.getByLabel('Ajuste de horas')).toHaveValue('+1h');
  await expect(dialogo.getByLabel('Elemento PEP')).toHaveValue('PEP-42');
  await expect(dialogo.getByLabel('Tarefa')).toHaveValue('Revisão do diálogo');
});

test('ajuste inválido mostra o erro do Go e bloqueia Salvar; Cancelar não grava (RN03)', async ({
  app,
}) => {
  const { page } = app;
  await criarPrimeiraPlanilha(page);
  const data = await primeiroDiaPendente(page);

  const dialogo = await abrirEdicao(page, data);
  await dialogo.getByLabel('Ticket').fill('PROJ-9');
  await dialogo.getByLabel('Ajuste de horas').fill('1x');

  await expect(dialogo.locator('mat-error')).toContainText('ajuste inválido');
  await expect(calculo(dialogo)).toContainText('ajuste inválido bloqueia Salvar');
  await expect(dialogo.getByRole('button', { name: 'Salvar' })).toBeDisabled();

  await dialogo.getByRole('button', { name: 'Cancelar' }).click();
  await expect(dialogo).toHaveCount(0);
  await expect(celula(linhaDaData(page, data), COL.ticket)).toHaveText('');
});

test('ausência escolhida na lista vira chip na tabela (RN04)', async ({ app }) => {
  const { page } = app;
  await criarPrimeiraPlanilha(page);
  const data = await primeiroDiaPendente(page);

  const dialogo = await abrirEdicao(page, data);
  await dialogo.getByLabel('Ausência').click();
  await page.getByRole('option', { name: 'Atestado', exact: true }).click();
  await expect(dialogo.getByLabel('Atividade')).toHaveValue('Atestado');
  await dialogo.getByRole('button', { name: 'Salvar' }).click();

  await expect(
    celula(linhaDaData(page, data), COL.atividade).locator('ts-status-chip.absence'),
  ).toHaveText('Atestado');
});

test('Dividir dia reparte as horas e a linha extra pode ser excluída (RF06, RN02, RN25)', async ({
  app,
}) => {
  const { page } = app;
  await criarPrimeiraPlanilha(page);
  const data = await primeiroDiaPendente(page);

  let dialogo = await abrirEdicao(page, data);
  await dialogo.getByLabel('Ticket').fill('PROJ-1');
  await dialogo.getByRole('button', { name: 'Dividir dia' }).click();

  await expect(dialogo).toHaveCount(0);
  await expect(page.getByText(`Linha incluída em ${data}`)).toBeVisible();
  const doDia = linhaDaData(page, data);
  await expect(doDia).toHaveCount(2);
  await expect(celula(doDia.nth(0), COL.horas)).toHaveText('04:00');

  dialogo = await abrirEdicao(page, data, 1);
  await expect(dialogo.getByTestId('subtitulo')).toContainText('linha 2 de 2');
  await dialogo.getByLabel('Ticket').fill('PROJ-2');
  await expect(calculo(dialogo)).toContainText('8h ÷ 2 linhas no dia, sem ajuste');
  await dialogo.getByRole('button', { name: 'Cancelar' }).click();

  dialogo = await abrirEdicao(page, data, 1);
  await dialogo.getByRole('button', { name: 'Excluir linha' }).click();
  await confirmarExclusao(page);

  await expect(dialogo).toHaveCount(0);
  await expect(page.getByText('Linha excluída')).toBeVisible();
  await expect(doDia).toHaveCount(1);
  await expect(celula(doDia, COL.horas)).toHaveText('08:00');
});

test('excluir a única linha do dia limpa os campos e salva (RN25)', async ({ app }) => {
  const { page } = app;
  await criarPrimeiraPlanilha(page);
  const data = await primeiroDiaPendente(page);
  const antes = await pendencias(page);

  let dialogo = await abrirEdicao(page, data);
  await dialogo.getByLabel('Ticket').fill('PROJ-9');
  await dialogo.getByLabel('Atividade').fill('Revisão');
  await dialogo.getByRole('button', { name: 'Salvar' }).click();
  await expect(dialogo).toHaveCount(0);
  const doDia = linhaDaData(page, data);
  await expect(celula(doDia, COL.ticket)).toHaveText('PROJ-9');
  expect(await pendencias(page)).toBe(antes - 1);

  dialogo = await abrirEdicao(page, data);
  await dialogo.getByRole('button', { name: 'Excluir linha' }).click();
  const confirmacao = page.locator('ts-confirm-dialog');
  await expect(confirmacao).toContainText(`Esta é a única linha de ${data}`);
  await confirmacao.getByRole('button', { name: 'Limpar' }).click();

  await expect(dialogo).toHaveCount(0);
  await expect(page.getByText(`Linha de ${data} limpa; o dia continua na planilha`)).toBeVisible();
  await expect(doDia).toHaveCount(1);
  await expect(celula(doDia, COL.ticket)).toHaveText('');
  await expect(celula(doDia, COL.horas)).toHaveText('');
  await expect(doDia).toContainText('Sem lançamento');
  expect(await pendencias(page)).toBe(antes);
});
