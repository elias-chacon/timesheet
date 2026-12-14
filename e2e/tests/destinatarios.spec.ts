import { Locator, Page } from '@playwright/test';

import { expect, test } from './app';

async function abrirDestinatarios(page: Page): Promise<Locator> {
  await page.getByRole('button', { name: 'Destinatários' }).first().click();
  const dialogo = page.locator('app-destinatarios-dialog');
  await expect(dialogo.getByRole('heading', { name: 'Destinatários' })).toBeVisible();
  return dialogo;
}

async function preencher(
  page: Page,
  nome: string,
  email: string,
  principal = false,
): Promise<Locator> {
  const form = page.locator('app-destinatario-form-dialog');
  // Espera a animação de abertura e confere os valores: preencher durante a
  // abertura às vezes deixava um campo vazio ("Obrigatório") no Windows do CI.
  await expect(
    page.locator('mat-dialog-container.mdc-dialog--open app-destinatario-form-dialog'),
  ).toBeVisible();
  await expect(async () => {
    await form.getByLabel('Nome').fill(nome);
    await form.getByLabel('E-mail').fill(email);
    await expect(form.getByLabel('Nome')).toHaveValue(nome, { timeout: 500 });
    await expect(form.getByLabel('E-mail')).toHaveValue(email, { timeout: 500 });
  }).toPass({ timeout: 5_000 });
  if (principal) {
    await form.getByLabel('Principal').check();
  }
  await form.getByRole('button', { name: 'Salvar' }).click();
  return form;
}

function linha(dialogo: Locator, texto: string): Locator {
  return dialogo.locator('tr.mat-mdc-row').filter({ hasText: texto });
}

test('destinatários: inserir, recusar e-mail inválido ou repetido, editar e excluir (RF07, RF08, RN07)', async ({
  app,
}) => {
  let page = app.page;
  let dialogo = await abrirDestinatarios(page);
  await expect(dialogo.getByText('Nenhum destinatário', { exact: true })).toBeVisible();

  await dialogo.getByRole('button', { name: 'Inserir novo' }).click();
  let form = await preencher(page, 'Ana Gestora', 'ana@empresa.com', true);
  await expect(form).toHaveCount(0);
  await expect(linha(dialogo, 'ana@empresa.com')).toContainText('Principal');

  // E-mail inválido e repetido (sem diferenciar maiúsculas): erro no campo, vindo do Go.
  await dialogo.getByRole('button', { name: 'Inserir novo' }).click();
  form = await preencher(page, 'Bruno', 'bruno@empresa');
  await expect(form.locator('mat-error')).toHaveText('e-mail inválido');
  form = await preencher(page, 'Bruno', 'ANA@empresa.com');
  await expect(form.locator('mat-error')).toHaveText('e-mail já cadastrado');
  form = await preencher(page, 'Bruno', 'bruno@empresa.com');
  await expect(form).toHaveCount(0);
  await expect(dialogo).toContainText('2 destinatários');

  // Duplo clique edita; tirar o único principal mostra o aviso da RN07.
  await linha(dialogo, 'ana@empresa.com').locator('td').first().dblclick();
  form = page.locator('app-destinatario-form-dialog');
  await expect(form.getByLabel('Nome')).toHaveValue('Ana Gestora');
  await form.getByLabel('Principal').uncheck();
  await preencher(page, 'Ana Souza', 'ana@empresa.com');
  await expect(linha(dialogo, 'ana@empresa.com')).toContainText('Ana Souza');
  await expect(dialogo.getByTestId('sem-principal')).toBeVisible();

  // Excluir pede confirmação; Cancelar mantém.
  const confirmacao = page.locator('ts-confirm-dialog');
  await dialogo.getByRole('button', { name: 'Excluir Bruno' }).click();
  await confirmacao.getByRole('button', { name: 'Cancelar' }).click();
  await expect(confirmacao).toHaveCount(0); // espera a animação de saída antes de abrir outra
  await expect(linha(dialogo, 'bruno@empresa.com')).toHaveCount(1);
  await dialogo.getByRole('button', { name: 'Excluir Bruno' }).click();
  await confirmacao.getByRole('button', { name: 'Excluir' }).click();
  await expect(confirmacao).toHaveCount(0);
  await expect(linha(dialogo, 'bruno@empresa.com')).toHaveCount(0);
  await expect(dialogo).toContainText('1 destinatário');

  // Gravado no banco: continua após reabrir o app.
  page = await app.reabrir();
  dialogo = await abrirDestinatarios(page);
  await expect(linha(dialogo, 'ana@empresa.com')).toContainText('Ana Souza');
});
