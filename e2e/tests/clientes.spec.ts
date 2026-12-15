import { Locator, Page } from '@playwright/test';
import { readdirSync } from 'node:fs';

import { expect, test, tituloDoPeriodo } from './app';
import { criarPrimeiraPlanilha } from './painel';

/** Mês cheio de hoje, no formato do título (dia de início 1, RN28). */
function mesCheio(hoje = new Date()): string {
  const f = (d: Date) =>
    `${String(d.getDate()).padStart(2, '0')}-${String(d.getMonth() + 1).padStart(2, '0')}-${d.getFullYear()}`;
  const inicio = new Date(hoje.getFullYear(), hoje.getMonth(), 1);
  const fim = new Date(hoje.getFullYear(), hoje.getMonth() + 1, 0);
  return `${f(inicio)} a ${f(fim)}`;
}

/** Combobox do cliente visível (barra da tabela ou estado vazio). */
function comboCliente(page: Page): Locator {
  return page.locator('app-client-select mat-select');
}

async function escolherCliente(page: Page, nome: string): Promise<void> {
  await comboCliente(page).click();
  await page.getByRole('option', { name: nome, exact: true }).click();
  await expect(comboCliente(page)).toContainText(nome);
}

/** Abre Configurações e preenche o cabeçalho (campos de #form-padrao; Rótulos repete os nomes). */
async function salvarPadrao(page: Page, colaborador: string, diaInicio?: string): Promise<void> {
  await page.getByRole('button', { name: 'Configurações' }).first().click();
  const dialogo = page.locator('app-settings-dialog');
  const form = dialogo.locator('#form-padrao');
  await expect(form.getByLabel('Título')).toHaveValue('Timesheet');
  await form.getByLabel('Colaborador').fill(colaborador);
  await form.getByLabel(/^Projeto\W*$/).fill('Projeto X');
  await form.getByLabel('Perfil').fill('Analista');
  if (diaInicio) {
    await dialogo.getByTestId('dia-inicio').click();
    await page.getByRole('option', { name: diaInicio, exact: true }).click();
  }
  await dialogo.getByRole('button', { name: 'Salvar', exact: true }).click();
  await expect(dialogo).toHaveCount(0);
}

async function abrirClientes(page: Page): Promise<Locator> {
  await comboCliente(page).click();
  await page.getByRole('option', { name: 'Gerenciar clientes…' }).click();
  const dialogo = page.locator('app-clientes-dialog');
  await expect(dialogo.getByRole('heading', { name: 'Clientes' })).toBeVisible();
  return dialogo;
}

test('clientes: cada um com padrão, período e planilhas; lembrado ao reabrir; excluir (RF21, RN27, RN28)', async ({
  app,
}) => {
  let page = app.page;
  await salvarPadrao(page, 'Beltrano da Silva');
  await criarPrimeiraPlanilha(page);
  await expect(comboCliente(page)).toContainText('Cliente 1');

  // Incluir com cópia do padrão: o novo já fica selecionado, sem planilhas.
  let dialogo = await abrirClientes(page);
  await expect(dialogo.getByTestId('cliente-Cliente 1')).toContainText('1 planilha');
  await dialogo.getByTestId('novo-cliente').fill('XYZ');
  await dialogo.getByRole('button', { name: 'Incluir' }).click();
  await expect(dialogo.getByText('XYZ incluído e selecionado')).toBeVisible();
  await expect(dialogo.getByTestId('cliente-XYZ')).toContainText('Selecionado');

  // Nome repetido, sem diferenciar maiúsculas: recusado pelo Go.
  await dialogo.getByTestId('novo-cliente').fill('xyz');
  await dialogo.getByRole('button', { name: 'Incluir' }).click();
  await expect(dialogo.getByRole('alert')).toContainText('já existe');
  await dialogo.getByRole('button', { name: 'Fechar' }).click();
  await expect(page.getByText('Nenhuma planilha ainda')).toBeVisible();
  await expect(comboCliente(page)).toContainText('XYZ');

  // O padrão do XYZ veio copiado do Cliente 1; muda colaborador e período sem mexer no outro.
  await page.getByRole('button', { name: 'Configurações' }).first().click();
  const config = page.locator('app-settings-dialog');
  await expect(config.getByTestId('cliente-configuracoes')).toContainText('XYZ');
  await expect(config.locator('#form-padrao').getByLabel('Colaborador')).toHaveValue(
    'Beltrano da Silva',
  );
  await config.getByRole('button', { name: 'Cancelar' }).click();
  await salvarPadrao(page, 'Fulana de Tal', '1');

  await page.getByRole('button', { name: 'Nova planilha' }).click();
  await expect(page.getByTestId('titulo-planilha')).toHaveText(mesCheio());
  await expect(page.locator('app-period-header')).toContainText('Fulana de Tal');

  // Voltar ao Cliente 1 mostra só a planilha dele.
  await escolherCliente(page, 'Cliente 1');
  await expect(page.getByTestId('titulo-planilha')).toHaveText(tituloDoPeriodo());
  await expect(page.locator('app-period-header')).toContainText('Beltrano da Silva');
  await page.locator('app-period-select mat-select').click();
  await expect(page.getByRole('option')).toHaveCount(1);
  await page.keyboard.press('Escape');

  // O cliente escolhido é lembrado ao reabrir.
  await escolherCliente(page, 'XYZ');
  page = await app.reabrir();
  await expect(comboCliente(page)).toContainText('XYZ');
  await expect(page.getByTestId('titulo-planilha')).toHaveText(mesCheio());

  // Excluir o selecionado: confirma com a contagem e volta ao Cliente 1.
  dialogo = await abrirClientes(page);
  await dialogo.getByRole('button', { name: 'Excluir XYZ' }).click();
  const confirmacao = page.locator('ts-confirm-dialog');
  await expect(confirmacao).toContainText('1 planilha com todos os lançamentos');
  await confirmacao.getByRole('button', { name: 'Excluir' }).click();
  await expect(dialogo.getByText('XYZ excluído')).toBeVisible();
  await expect(dialogo.getByRole('button', { name: 'Excluir Cliente 1' })).toBeDisabled();
  await dialogo.getByRole('button', { name: 'Fechar' }).click();
  await expect(comboCliente(page)).toContainText('Cliente 1');
  await expect(page.getByTestId('titulo-planilha')).toHaveText(tituloDoPeriodo());
});

test('clientes: renomear aparece no combobox e no nome do xlsx exportado (RN08)', async ({
  app,
}) => {
  const { page } = app;
  await criarPrimeiraPlanilha(page);
  const dialogo = await abrirClientes(page);
  await dialogo.getByRole('button', { name: 'Renomear Cliente 1' }).click();
  await dialogo.locator('.renomear input').fill('ABC');
  await dialogo.getByRole('button', { name: 'Salvar' }).click();
  await expect(dialogo.getByTestId('cliente-ABC')).toBeVisible();
  await dialogo.getByTestId('novo-cliente').fill('DEF');
  await dialogo.getByRole('button', { name: 'Incluir' }).click();
  await expect(dialogo.getByText('DEF incluído e selecionado')).toBeVisible();
  await dialogo.getByRole('button', { name: 'Fechar' }).click();

  await escolherCliente(page, 'ABC');
  await page.getByRole('button', { name: 'Exportar xlsx' }).click();
  await expect(page.getByText(/Planilha exportada: timesheet-abc-/)).toBeVisible();
});

/** Grava o modelo do nome do arquivo do cliente selecionado e confere a prévia (RN30). */
async function salvarModelo(page: Page, modelo: string, previa: string): Promise<void> {
  await page.getByRole('button', { name: 'Configurações' }).first().click();
  const dialogo = page.locator('app-settings-dialog');
  await dialogo.getByTestId('modelo-arquivo').fill(modelo);
  await expect(dialogo.getByTestId('previa-nome')).toContainText(previa);
  await dialogo.getByRole('button', { name: 'Salvar', exact: true }).click();
  await expect(dialogo).toHaveCount(0);
}

test('projetos: cada um exporta com o próprio modelo de nome (RN30)', async ({ app }) => {
  const { page } = app;
  await salvarPadrao(page, 'Fulano de Tal');
  await criarPrimeiraPlanilha(page);
  const dialogo = await abrirClientes(page);
  await dialogo.getByRole('button', { name: 'Renomear Cliente 1' }).click();
  await dialogo.locator('.renomear input').fill('Projeto A');
  await dialogo.getByRole('button', { name: 'Salvar' }).click();
  await expect(dialogo.getByTestId('cliente-Projeto A')).toBeVisible();
  await dialogo.getByTestId('novo-cliente').fill('Projeto B');
  await dialogo.getByRole('button', { name: 'Incluir' }).click();
  await expect(dialogo.getByText('Projeto B incluído e selecionado')).toBeVisible();
  await dialogo.getByRole('button', { name: 'Fechar' }).click();

  // Projeto B: modelo com o mês do fim; modelo inválido mostra o motivo e não salva.
  await page.getByRole('button', { name: 'Configurações' }).first().click();
  const config = page.locator('app-settings-dialog');
  await config.getByTestId('modelo-arquivo').fill('{nada}');
  await expect(config.getByTestId('previa-nome-erro')).toContainText('campo desconhecido');
  await config.getByRole('button', { name: 'Cancelar' }).click();
  const [inicio, fim] = tituloDoPeriodo().split(' a ');
  const fimMesAno = fim.slice(3); // mm-aaaa
  await salvarModelo(
    page,
    '{cliente:slug}-timesheet-{fim:mm-aaaa}',
    `projeto-b-timesheet-${fimMesAno}`,
  );
  await page.getByRole('button', { name: 'Nova planilha' }).click();
  await page.getByRole('button', { name: 'Exportar xlsx' }).click();
  await expect(
    page.getByText(`Planilha exportada: projeto-b-timesheet-${fimMesAno}.xlsx`),
  ).toBeVisible();

  // Projeto A: outro modelo, com o colaborador e o mês do início.
  await escolherCliente(page, 'Projeto A');
  const aaaamm = inicio.slice(6) + inicio.slice(3, 5);
  await salvarModelo(page, 'TS_{colaborador:_}_{inicio:aaaamm}', `TS_Fulano_de_Tal_${aaaamm}`);
  await page.getByRole('button', { name: 'Exportar xlsx' }).click();
  await expect(page.getByText(`Planilha exportada: TS_Fulano_de_Tal_${aaaamm}.xlsx`)).toBeVisible();

  expect(readdirSync(app.exportacoes).sort()).toEqual(
    [`TS_Fulano_de_Tal_${aaaamm}.xlsx`, `projeto-b-timesheet-${fimMesAno}.xlsx`].sort(),
  );
});
