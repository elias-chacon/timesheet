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

/** PNG 1×1 válido (assinatura conferida no Go). */
const PNG_1X1 = Buffer.from(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==',
  'base64',
);

test('Modelos de e-mail: Padrão do banco novo; novo modelo com campo, imagem e prévia leva o cliente; excluir (RF35, RN45–RN47)', async ({
  app,
}) => {
  const { page } = app;
  const dialogo = await abrirColaborador(page);
  const secao = dialogo.locator('app-modelos-email-form');
  await expect(secao.getByTestId('chip-cliente-modelo')).toHaveText('Cliente 1');
  await expect(secao).toContainText('Padrão');

  await secao.getByRole('button', { name: 'Novo modelo' }).click();
  const form = page.locator('app-modelo-email-form-dialog');
  await form.getByLabel('Nome do modelo').fill('Cliente com logo');
  await expect(form.getByLabel('Assunto')).toHaveValue('Timesheet {inicio} a {fim}');
  const corpo = form.getByRole('textbox', { name: 'Corpo do e-mail' });
  await corpo.click();
  await page.keyboard.type('Segue o arquivo ');
  await form.getByTestId('campo-nome-arquivo').click();
  await expect(corpo).toContainText('Segue o arquivo {nome-arquivo}');
  // Imagem pelo botão da barra: vai embutida como data URL (RN47).
  const escolha = page.waitForEvent('filechooser');
  await form.locator('.ql-image').click();
  await (await escolha).setFiles({ name: 'logo.png', mimeType: 'image/png', buffer: PNG_1X1 });
  await expect(corpo.locator('img')).toHaveAttribute('src', /^data:image\/png;base64,/);
  // Prévia do Go: o nome do xlsx da RN08 no lugar do campo.
  const previa = form.getByTestId('previa-email');
  await expect(previa).toContainText(/Segue o arquivo timesheet-.*\.xlsx/);
  await expect(previa).toContainText(/Assunto: Timesheet \d{4}-\d{2}-\d{2} a \d{4}-\d{2}-\d{2}/);
  await expect(previa.locator('img')).toHaveCount(1);

  // Campo desconhecido: a prévia diz o motivo.
  await form.getByLabel('Assunto').fill('{cliente}');
  await expect(previa).toContainText('campo desconhecido');
  await form.getByLabel('Assunto').fill('TS {fim:mm/aaaa}');

  // Cliente 1 sai do Padrão para este modelo (um por cliente, RN46).
  await form.getByTestId('amarrar-cliente-modelo').click();
  await page.getByRole('option', { name: 'Cliente 1 (em Padrão)' }).click();
  await expect(form.getByTestId('chip-modelo')).toContainText('sai de Padrão');
  await form.getByRole('button', { name: 'Salvar' }).click();
  await expect(form).toHaveCount(0);

  await expect(secao.getByText('2 modelos')).toBeVisible();
  const linhaNovo = secao.getByRole('row', { name: /Cliente com logo/ });
  await expect(linhaNovo.getByTestId('chip-cliente-modelo')).toHaveText('Cliente 1');
  await expect(secao.getByRole('row', { name: /Padrão/ })).toContainText('Nenhum cliente');

  // Reaberto: corpo com a imagem de volta no editor.
  await secao.getByRole('button', { name: 'Editar Cliente com logo' }).click();
  await expect(
    form.getByRole('textbox', { name: 'Corpo do e-mail' }).locator('img'),
  ).toHaveAttribute('src', /^data:image\/png;base64,/);
  await form.getByRole('button', { name: 'Cancelar' }).click();

  // Excluir avisa quem fica sem modelo.
  await secao.getByRole('button', { name: 'Excluir Cliente com logo' }).click();
  const confirmacao = page.locator('ts-confirm-dialog');
  await expect(confirmacao).toContainText('Cliente 1 fica sem modelo');
  await confirmacao.getByRole('button', { name: 'Excluir' }).click();
  await expect(secao.getByTestId('sem-modelo')).toContainText('Sem modelo: Cliente 1');
});
