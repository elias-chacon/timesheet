import { Locator, Page } from '@playwright/test';

import { expect, test } from './app';
import { COL, celula, criarPrimeiraPlanilha, linhaDaData, primeiroDiaPendente } from './painel';

/** PNG 1×1 válido (assinatura conferida no Go). */
const PNG_1X1 = Buffer.from(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==',
  'base64',
);

async function abrirConfiguracoes(page: Page): Promise<Locator> {
  await page.getByRole('button', { name: 'Configurações' }).first().click();
  const dialogo = page.locator('app-settings-dialog');
  await expect(campos(dialogo).getByLabel('Título')).toHaveValue('Timesheet');
  return dialogo;
}

/** Campos do cabeçalho (a seção Rótulos repete os nomes Colaborador, Projeto e Perfil). */
function campos(dialogo: Locator): Locator {
  return dialogo.locator('#form-padrao');
}

async function incluirNaLista(raiz: Locator, nome: string): Promise<void> {
  const campo = raiz.getByTestId('novo-item');
  await campo.fill(nome);
  await campo.press('Enter');
  await expect(raiz.locator('ts-list-editor .nome').last()).toHaveValue(nome);
}

test('Padrão da planilha: cabeçalho, logo e Projetos/Sistemas valem para a nova planilha (RF11, RN05)', async ({
  app,
}) => {
  const { page } = app;
  const dialogo = await abrirConfiguracoes(page);

  await campos(dialogo).getByLabel('Colaborador').fill('Beltrano da Silva');
  await campos(dialogo).getByLabel(/^Projeto\W*$/).fill('Projeto X');
  await campos(dialogo).getByLabel('Perfil').fill('Analista');
  await dialogo.getByTestId('arquivo-logo').setInputFiles({ name: 'logo.png', mimeType: 'image/png', buffer: PNG_1X1 });
  await expect(dialogo.getByTestId('previa-cabecalho').locator('img')).toBeVisible();
  await expect(dialogo.getByTestId('previa-cabecalho')).toContainText('Beltrano da Silva');
  await incluirNaLista(dialogo, 'ABC');
  await incluirNaLista(dialogo, 'XYZ');
  await dialogo.getByRole('button', { name: 'Salvar', exact: true }).click();

  await expect(dialogo).toHaveCount(0);
  await expect(page.getByText('Padrão salvo')).toBeVisible();

  await criarPrimeiraPlanilha(page);
  const cabecalho = page.locator('app-period-header');
  await expect(cabecalho).toContainText('Beltrano da Silva');
  await expect(cabecalho).toContainText('Analista');
  await expect(cabecalho.locator('img')).toBeVisible();

  const data = await primeiroDiaPendente(page);
  await celula(linhaDaData(page, data), COL.projeto).click();
  await page.locator('ts-inline-edit-cell mat-select').click();
  await expect(page.getByRole('option', { name: 'XYZ', exact: true })).toBeVisible();
  await page.getByRole('option', { name: 'XYZ', exact: true }).click();
  await expect(celula(linhaDaData(page, data), COL.projeto)).toContainText('XYZ');

  // Reabre com o que foi gravado.
  const deNovo = await abrirConfiguracoes(page);
  await expect(campos(deNovo).getByLabel('Colaborador')).toHaveValue('Beltrano da Silva');
  await expect(deNovo.locator('ts-list-editor .nome')).toHaveCount(2);
});

test('Padrão recusado: campo obrigatório na tela e jornada inválida pelo Go', async ({ app }) => {
  const { page } = app;
  const dialogo = await abrirConfiguracoes(page);
  const salvar = dialogo.getByRole('button', { name: 'Salvar', exact: true });

  await salvar.click();
  await expect(dialogo.getByRole('alert')).toContainText('Corrija os campos destacados');

  await campos(dialogo).getByLabel('Colaborador').fill('Fulano');
  await campos(dialogo).getByLabel(/^Projeto\W*$/).fill('P');
  await campos(dialogo).getByLabel('Perfil').fill('Dev');
  await campos(dialogo).getByLabel('Jornada diária').fill('25:00');
  await salvar.click();
  await expect(dialogo.getByRole('alert')).toContainText('jornada inválida');
  await expect(dialogo).toBeVisible();
});

test('tela de edição do dia cadastra, renomeia e remove Projetos/Sistemas', async ({ app }) => {
  const { page } = app;
  await criarPrimeiraPlanilha(page);
  const data = await primeiroDiaPendente(page);

  await celula(linhaDaData(page, data), COL.data).dblclick();
  const edicao = page.locator('app-entry-dialog');
  await edicao.getByTestId('editar-projetos').click();
  let projetos = page.locator('app-projetos-dialog');
  await expect(projetos.getByText('Nenhum Projeto/Sistema cadastrado.')).toBeVisible();
  await incluirNaLista(projetos, 'ABC');
  await incluirNaLista(projetos, 'XYZ');
  await projetos.getByRole('button', { name: 'Salvar lista' }).click();
  await expect(projetos).toHaveCount(0);

  await edicao.getByLabel('Projeto/Sistema').click();
  await page.getByRole('option', { name: 'ABC', exact: true }).click();
  await edicao.getByLabel('Ticket').fill('PROJ-1');
  await edicao.getByRole('button', { name: 'Salvar', exact: true }).click();
  await expect(celula(linhaDaData(page, data), COL.projeto)).toContainText('ABC');

  // Renomeia ABC e remove XYZ: a linha gravada mantém o nome antigo.
  await celula(linhaDaData(page, data), COL.data).dblclick();
  await edicao.getByTestId('editar-projetos').click();
  projetos = page.locator('app-projetos-dialog');
  const primeiro = projetos.locator('ts-list-editor .nome').first();
  await primeiro.fill('ABD');
  await primeiro.press('Enter');
  await projetos.getByRole('button', { name: 'Remover XYZ' }).click();
  await projetos.getByRole('button', { name: 'Salvar lista' }).click();
  await expect(projetos).toHaveCount(0);

  await edicao.getByLabel('Projeto/Sistema').click();
  await expect(page.getByRole('option', { name: 'ABD', exact: true })).toBeVisible();
  await expect(page.getByRole('option', { name: 'ABC', exact: true })).toBeVisible(); // valor da linha continua escolhível
  await expect(page.getByRole('option', { name: 'XYZ', exact: true })).toHaveCount(0);
  await page.keyboard.press('Escape');
  await edicao.getByRole('button', { name: 'Cancelar' }).click();
  await expect(celula(linhaDaData(page, data), COL.projeto)).toContainText('ABC');
});
