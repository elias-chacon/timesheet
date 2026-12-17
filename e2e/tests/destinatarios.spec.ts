import { Locator, Page } from '@playwright/test';

import { expect, test } from './app';
import { abrirClientes, criarPrimeiraPlanilha } from './painel';

/** Configurações > aba Destinatários (RF07, DT-24). */
async function abrirDestinatarios(page: Page): Promise<Locator> {
  await page.getByRole('button', { name: 'Configurações' }).first().click();
  const dialogo = page.locator('app-settings-dialog');
  await dialogo.getByRole('tab', { name: 'Destinatários' }).click();
  const aba = dialogo.locator('app-destinatarios-form');
  await expect(aba).toBeVisible();
  return aba;
}

async function fecharConfiguracoes(page: Page): Promise<void> {
  const dialogo = page.locator('app-settings-dialog');
  await dialogo.getByRole('button', { name: 'Cancelar', exact: true }).click();
  await expect(dialogo).toHaveCount(0);
}

/** Formulário do destinatário aberto e pronto (espera a animação de abertura). */
async function formulario(page: Page): Promise<Locator> {
  await expect(
    page.locator('mat-dialog-container.mdc-dialog--open app-destinatario-form-dialog'),
  ).toBeVisible();
  return page.locator('app-destinatario-form-dialog');
}

async function preencher(form: Locator, nome: string, email: string): Promise<void> {
  // Confere os valores: preencher durante a abertura às vezes deixava um campo
  // vazio ("Obrigatório") no Windows do CI.
  await expect(async () => {
    await form.getByLabel('Nome').fill(nome);
    await form.getByLabel('E-mail').fill(email);
    await expect(form.getByLabel('Nome')).toHaveValue(nome, { timeout: 500 });
    await expect(form.getByLabel('E-mail')).toHaveValue(email, { timeout: 500 });
  }).toPass({ timeout: 5_000 });
}

async function amarrar(page: Page, form: Locator, cliente: string): Promise<void> {
  await form.getByTestId('amarrar-cliente').click();
  await page.getByRole('option', { name: cliente, exact: true }).click();
  await expect(form.getByTestId('chip-vinculo').filter({ hasText: cliente })).toBeVisible();
}

function linha(aba: Locator, texto: string): Locator {
  return aba.locator('tr.mat-mdc-row').filter({ hasText: texto });
}

function chips(linhaDaTabela: Locator): Locator {
  return linhaDaTabela.getByTestId('chip-cliente');
}

test('destinatários: aba de Configurações, clientes em chips, principal por cliente, recusas e excluir (RF07, RF08, RN07, DT-24)', async ({
  app,
}) => {
  let page = app.page;
  // Com planilha, o combo de clientes fica na barra da tabela (Gerenciar clientes…).
  await criarPrimeiraPlanilha(page);
  let aba = await abrirDestinatarios(page);
  await expect(aba.getByText('Nenhum destinatário', { exact: true })).toBeVisible();

  // Com um cliente só, o novo já vem amarrado a ele; ★ liga principal.
  await aba.getByRole('button', { name: 'Inserir novo' }).click();
  let form = await formulario(page);
  await preencher(form, 'Ana Gestora', 'ana@empresa.com');
  await expect(form.getByTestId('chip-vinculo')).toHaveText([/Cliente 1/]);
  await form.getByRole('button', { name: 'Principal em Cliente 1' }).click();
  await form.getByRole('button', { name: 'Salvar' }).click();
  await expect(form).toHaveCount(0);
  await expect(chips(linha(aba, 'ana@empresa.com'))).toHaveText(['★ Cliente 1']);
  await expect(aba.getByTestId('sem-principal')).toHaveCount(0);

  // E-mail inválido e repetido (sem diferenciar maiúsculas): erro no campo, vindo do Go.
  await aba.getByRole('button', { name: 'Inserir novo' }).click();
  form = await formulario(page);
  await preencher(form, 'Bruno', 'bruno@empresa');
  await form.getByRole('button', { name: 'Salvar' }).click();
  await expect(form.locator('mat-error')).toHaveText('e-mail inválido');
  await preencher(form, 'Bruno', 'ANA@empresa.com');
  await form.getByRole('button', { name: 'Salvar' }).click();
  await expect(form.locator('mat-error')).toHaveText('e-mail já cadastrado');
  await preencher(form, 'Bruno', 'bruno@empresa.com');
  await form.getByRole('button', { name: 'Salvar' }).click();
  await expect(form).toHaveCount(0);
  await expect(aba).toContainText('2 destinatários');
  await expect(chips(linha(aba, 'bruno@empresa.com'))).toHaveText(['Cliente 1']);
  await fecharConfiguracoes(page);

  // Novo cliente: a lista é a mesma, e ele aparece sem principal (RN07 por cliente).
  const clientes = await abrirClientes(page);
  await clientes.getByTestId('novo-cliente').fill('XYZ');
  await clientes.getByRole('button', { name: 'Incluir' }).click();
  await expect(page.getByTestId('toast').last()).toContainText('XYZ incluído e selecionado');
  await clientes.getByRole('button', { name: 'Fechar' }).click();
  await expect(clientes).toHaveCount(0);
  aba = await abrirDestinatarios(page);
  await expect(aba).toContainText('2 destinatários');
  await expect(aba.getByTestId('sem-principal')).toHaveText('Sem destinatário principal: XYZ');

  // Duplo clique edita: o combo amarra XYZ e a ★ deixa Ana principal nele também.
  await linha(aba, 'ana@empresa.com').locator('td').first().dblclick();
  form = await formulario(page);
  await expect(form.getByLabel('Nome')).toHaveValue('Ana Gestora');
  await amarrar(page, form, 'XYZ');
  await expect(form.getByTestId('amarrar-cliente')).toHaveCount(0);
  await form.getByRole('button', { name: 'Principal em XYZ' }).click();
  await preencher(form, 'Ana Souza', 'ana@empresa.com');
  await form.getByRole('button', { name: 'Salvar' }).click();
  await expect(form).toHaveCount(0);
  await expect(linha(aba, 'ana@empresa.com')).toContainText('Ana Souza');
  await expect(chips(linha(aba, 'ana@empresa.com'))).toHaveText(['★ Cliente 1', '★ XYZ']);
  await expect(aba.getByTestId('sem-principal')).toHaveCount(0);

  // Desamarrar o único cliente: a pessoa continua no cadastro.
  await aba.getByRole('button', { name: 'Editar Bruno' }).click();
  form = await formulario(page);
  await form.getByRole('button', { name: 'Desamarrar Cliente 1' }).click();
  await expect(form.getByTestId('sem-clientes')).toBeVisible();
  await form.getByRole('button', { name: 'Salvar' }).click();
  await expect(form).toHaveCount(0);
  await expect(linha(aba, 'bruno@empresa.com')).toContainText('Nenhum cliente');

  // Excluir pede confirmação dizendo de quantos clientes sai; Cancelar mantém.
  const confirmacao = page.locator('ts-confirm-dialog');
  await aba.getByRole('button', { name: 'Excluir Ana Souza' }).click();
  await expect(confirmacao).toContainText('Sai de todos os 2 clientes.');
  await confirmacao.getByRole('button', { name: 'Cancelar' }).click();
  await expect(confirmacao).toHaveCount(0); // espera a animação de saída antes de abrir outra
  await aba.getByRole('button', { name: 'Excluir Bruno' }).click();
  await confirmacao.getByRole('button', { name: 'Excluir' }).click();
  await expect(confirmacao).toHaveCount(0);
  await expect(linha(aba, 'bruno@empresa.com')).toHaveCount(0);
  await expect(aba).toContainText('1 destinatário');
  await fecharConfiguracoes(page);

  // Gravado no banco: continua após reabrir o app.
  page = await app.reabrir();
  aba = await abrirDestinatarios(page);
  await expect(chips(linha(aba, 'ana@empresa.com'))).toHaveText(['★ Cliente 1', '★ XYZ']);
});
