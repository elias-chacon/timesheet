import { Locator, Page } from '@playwright/test';

import { expect, test } from './app';
import { preencherColaborador } from './painel';

/** Senha que o dublê do SMTP aceita no e2e (app.SenhaSMTPE2E): sem rede nem e-mail real. */
const SENHA_E2E = 'senha-smtp-e2e';

async function abrirColaborador(page: Page): Promise<Locator> {
  await page.getByRole('button', { name: 'Configurações' }).first().click();
  const dialogo = page.locator('app-settings-dialog');
  await dialogo.getByRole('tab', { name: 'Colaborador' }).click();
  await expect(dialogo.locator('#form-colaborador')).toBeVisible();
  return dialogo;
}

test('Como enviar: cliente de e-mail por padrão; SMTP testado e salvo com a senha no cofre (RF34, RN50, RNF15)', async ({
  app,
}) => {
  const { page } = app;
  let dialogo = await abrirColaborador(page);
  await expect(
    dialogo.getByRole('radio', { name: 'Cliente de e-mail do computador' }),
  ).toBeChecked();
  await expect(dialogo.getByTestId('dica-cliente')).toContainText('novo Outlook');
  await expect(dialogo.getByTestId('smtp-servidor')).toHaveCount(0);

  await preencherColaborador(dialogo, 'Fulano', 'Colaborador', 'fulano@exemplo.test');
  await dialogo.getByRole('radio', { name: 'Servidor SMTP' }).check();
  await dialogo.getByTestId('smtp-servidor').fill('smtp.exemplo.test');
  await expect(dialogo.getByTestId('smtp-porta')).toHaveValue('587');
  await dialogo.getByTestId('smtp-seguranca').click();
  await page.getByRole('option', { name: 'SSL/TLS' }).click();
  await expect(dialogo.getByTestId('smtp-porta')).toHaveValue('465');

  // Testar conexão: senha errada, servidor fora do ar e a certa; nada é gravado.
  await dialogo.getByTestId('smtp-senha').fill('errada');
  await dialogo.getByTestId('smtp-testar').click();
  await expect(dialogo.getByTestId('smtp-resultado')).toHaveText('Usuário ou senha inválidos');
  await dialogo.getByTestId('smtp-servidor').fill('fora.exemplo.test');
  await dialogo.getByTestId('smtp-testar').click();
  await expect(dialogo.getByTestId('smtp-resultado')).toContainText('sem resposta');
  await dialogo.getByTestId('smtp-servidor').fill('smtp.exemplo.test');
  await dialogo.getByTestId('smtp-senha').fill(SENHA_E2E);
  await dialogo.getByTestId('smtp-testar').click();
  await expect(dialogo.getByTestId('smtp-resultado')).toHaveText('Conectado');

  // Salvar grava todas as abas: o padrão de um banco novo exige estes campos.
  await dialogo.getByRole('tab', { name: 'Padrão da planilha' }).click();
  const padrao = dialogo.locator('#form-padrao');
  await padrao.getByLabel(/^Projeto\W*$/).fill('Projeto X');
  await padrao.getByLabel('Perfil').fill('Analista');
  await dialogo.locator('mat-dialog-actions').getByRole('button', { name: 'Salvar' }).click();
  await expect(dialogo).toHaveCount(0);

  // Reaberto: SMTP com o servidor; a senha não volta, só "Senha salva".
  dialogo = await abrirColaborador(page);
  await expect(dialogo.getByRole('radio', { name: 'Servidor SMTP' })).toBeChecked();
  await expect(dialogo.getByTestId('smtp-servidor')).toHaveValue('smtp.exemplo.test');
  await expect(dialogo.getByTestId('smtp-porta')).toHaveValue('465');
  await expect(dialogo.getByTestId('smtp-senha')).toHaveValue('');
  await expect(dialogo.getByTestId('smtp-senha')).toHaveAttribute('placeholder', 'Senha salva');
  // Senha salva serve para o Testar sem digitar de novo.
  await dialogo.getByTestId('smtp-testar').click();
  await expect(dialogo.getByTestId('smtp-resultado')).toHaveText('Conectado');

  // Remover senha confirma e apaga do cofre (do e2e, em memória).
  await dialogo.getByTestId('smtp-remover').click();
  await page.locator('ts-confirm-dialog').getByRole('button', { name: 'Remover' }).click();
  await expect(dialogo.getByTestId('smtp-remover')).toHaveCount(0);
  await expect(dialogo.getByTestId('smtp-senha')).not.toHaveAttribute('placeholder', 'Senha salva');

  // SMTP sem servidor: o Salvar volta à aba com o motivo.
  await dialogo.getByTestId('smtp-servidor').fill('');
  await dialogo.getByRole('tab', { name: 'Padrão da planilha' }).click();
  await dialogo.locator('mat-dialog-actions').getByRole('button', { name: 'Salvar' }).click();
  await expect(dialogo.getByText('Informe o servidor SMTP.').first()).toBeVisible();
  await expect(dialogo.getByTestId('smtp-servidor')).toBeVisible();
});
