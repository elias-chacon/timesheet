import { Locator, Page } from '@playwright/test';

import { expect, test } from './app';

/**
 * O menu da bandeja é nativo e o e2e não o alcança (DT-14): aqui o pedido
 * chega como o evento que o Go emite ao clicar no item.
 */
async function pedirPelaBandeja(page: Page, pedido: string): Promise<void> {
  await page.evaluate((dado) => {
    const wails = (
      window as unknown as {
        _wails: { dispatchWailsEvent(e: { name: string; data: string }): void };
      }
    )._wails;
    wails.dispatchWailsEvent({ name: 'janela:pedido', data: dado });
  }, pedido);
}

async function abrirAba(page: Page, aba: string): Promise<Locator> {
  await page.getByRole('button', { name: 'Configurações' }).first().click();
  const dialogo = page.locator('app-settings-dialog');
  await dialogo.getByRole('tab', { name: aba }).click();
  return dialogo;
}

async function preencherPadrao(dialogo: Locator): Promise<void> {
  // O Salvar grava todas as abas; o padrão de um banco novo exige estes campos.
  const campos = dialogo.locator('#form-padrao');
  await dialogo.getByRole('tab', { name: 'Padrão da planilha' }).click();
  await campos.getByLabel('Colaborador').fill('Fulano');
  await campos.getByLabel(/^Projeto\W*$/).fill('Projeto X');
  await campos.getByLabel('Perfil').fill('Analista');
}

const chave = (dialogo: Locator, id: string) => dialogo.getByTestId(id).getByRole('switch');

test('Sistema: bandeja, minimizar e iniciar com o Windows gravados; logon trava o início (RF17, RN11, RN16)', async ({
  app,
}) => {
  const { page } = app;
  let dialogo = await abrirAba(page, 'Sistema');
  await expect(chave(dialogo, 'iniciar-sistema')).not.toBeChecked();
  await expect(chave(dialogo, 'mostrar-bandeja')).toBeChecked();
  await expect(chave(dialogo, 'minimizar-bandeja')).toBeChecked();

  await chave(dialogo, 'mostrar-bandeja').click();
  await expect(chave(dialogo, 'minimizar-bandeja')).toBeDisabled();
  await expect(chave(dialogo, 'minimizar-bandeja')).not.toBeChecked();
  await chave(dialogo, 'iniciar-sistema').click();
  await preencherPadrao(dialogo);
  await dialogo.getByRole('button', { name: 'Salvar', exact: true }).click();
  await expect(dialogo).toHaveCount(0);

  dialogo = await abrirAba(page, 'Sistema');
  await expect(chave(dialogo, 'iniciar-sistema')).toBeChecked();
  await expect(chave(dialogo, 'mostrar-bandeja')).not.toBeChecked();
  await expect(chave(dialogo, 'minimizar-bandeja')).toBeDisabled();

  // Modo logon na aba Notificações liga e trava o início na aba Sistema.
  await chave(dialogo, 'iniciar-sistema').click();
  await expect(chave(dialogo, 'iniciar-sistema')).not.toBeChecked();
  await dialogo.getByRole('tab', { name: 'Notificações' }).click();
  await dialogo.getByRole('radio', { name: 'Ao entrar no Windows' }).check();
  await dialogo.getByRole('tab', { name: 'Sistema' }).click();
  await expect(chave(dialogo, 'iniciar-sistema')).toBeChecked();
  await expect(chave(dialogo, 'iniciar-sistema')).toBeDisabled();
  await chave(dialogo, 'mostrar-bandeja').click();
  await expect(chave(dialogo, 'minimizar-bandeja')).toBeEnabled();
  await dialogo.getByRole('button', { name: 'Salvar', exact: true }).click();
  await expect(dialogo).toHaveCount(0);

  dialogo = await abrirAba(page, 'Sistema');
  await expect(chave(dialogo, 'iniciar-sistema')).toBeChecked();
  await expect(chave(dialogo, 'mostrar-bandeja')).toBeChecked();
});

test('menu da bandeja: Configurações de notificação, Inserir task e Exportar xlsx (RF16)', async ({
  app,
}) => {
  const { page } = app;
  await expect(page.getByText('Nenhuma planilha ainda')).toBeVisible();

  await pedirPelaBandeja(page, 'configuracoes:notificacoes');
  const dialogo = page.locator('app-settings-dialog');
  await expect(dialogo.getByRole('tab', { name: 'Notificações', selected: true })).toBeVisible();
  await expect(dialogo.getByRole('radio', { name: 'Desligado' })).toBeVisible();
  await dialogo.getByRole('button', { name: 'Cancelar' }).click();
  await expect(dialogo).toHaveCount(0);

  // Sem período fechado, Exportar xlsx avisa.
  await pedirPelaBandeja(page, 'exportar-fechado');
  await expect(page.getByText('nenhum período fechado para exportar')).toBeVisible();

  // Inserir task = clique no toast: cria o período de hoje e abre a edição.
  await pedirPelaBandeja(page, 'abrir-dia');
  await expect(page.locator('app-entry-dialog')).toBeVisible();
});
