import { Locator, Page } from '@playwright/test';

import { expect, test, tituloDoPeriodo } from './app';

/** Hoje como a tela mostra (dd/MM/aaaa). */
function hojeBr(hoje = new Date()): string {
  return `${String(hoje.getDate()).padStart(2, '0')}/${String(hoje.getMonth() + 1).padStart(2, '0')}/${hoje.getFullYear()}`;
}

async function abrirNotificacoes(page: Page): Promise<Locator> {
  await page.getByRole('button', { name: 'Configurações' }).first().click();
  const dialogo = page.locator('app-settings-dialog');
  await dialogo.getByRole('tab', { name: 'Notificações' }).click();
  await expect(dialogo.getByRole('radio', { name: 'Desligado' })).toBeVisible();
  return dialogo;
}

async function preencherPadrao(dialogo: Locator): Promise<void> {
  // O Salvar grava as duas abas; o padrão de um banco novo exige estes campos.
  const campos = dialogo.locator('#form-padrao');
  await dialogo.getByRole('tab', { name: 'Padrão da planilha' }).click();
  await campos.getByLabel('Colaborador').fill('Fulano');
  await campos.getByLabel(/^Projeto\W*$/).fill('Projeto X');
  await campos.getByLabel('Perfil').fill('Analista');
  await dialogo.getByRole('tab', { name: 'Notificações' }).click();
}

test('Notificações: horário validado e gravado; logon trava Iniciar com o Windows (RF13, RN11, RN12)', async ({
  app,
}) => {
  const { page } = app;
  let dialogo = await abrirNotificacoes(page);
  const iniciar = dialogo.getByRole('checkbox', { name: 'Iniciar com o Windows' });
  await expect(iniciar).not.toBeChecked();
  await expect(iniciar).toBeDisabled();

  await dialogo.getByRole('radio', { name: 'Ao entrar no Windows' }).check();
  await expect(iniciar).toBeChecked();

  await dialogo.getByRole('radio', { name: 'Horário' }).check();
  await expect(iniciar).not.toBeChecked();
  await expect(dialogo.getByTestId('aviso-app-aberto')).toBeVisible();
  const horario = dialogo.getByTestId('lembrete-horario');
  await horario.fill('25:00');
  await preencherPadrao(dialogo);
  await dialogo.getByRole('button', { name: 'Salvar', exact: true }).click();
  await expect(dialogo.getByRole('alert')).toContainText('horário do lembrete');
  await expect(dialogo.getByText('Use HH:MM')).toBeVisible();

  await horario.fill('23:59'); // não dispara durante o teste
  await dialogo.getByRole('button', { name: 'Salvar', exact: true }).click();
  await expect(dialogo).toHaveCount(0);

  dialogo = await abrirNotificacoes(page);
  await expect(dialogo.getByRole('radio', { name: 'Horário' })).toBeChecked();
  await expect(dialogo.getByTestId('lembrete-horario')).toHaveValue('23:59');
});

test('clique no lembrete abre a tela de hoje, criando a planilha do período (RF14, RN14)', async ({
  app,
}) => {
  const { page } = app;
  await expect(page.getByText('Nenhuma planilha ainda')).toBeVisible();

  // No e2e o toast é um dublê que já "clica" (DT-14): Testar notificação = clique.
  let dialogo = await abrirNotificacoes(page);
  await dialogo.getByRole('button', { name: 'Testar notificação' }).click();
  let edicao = page.locator('app-entry-dialog');
  await expect(edicao.getByTestId('subtitulo')).toContainText(hojeBr());
  await expect(page.getByTestId('titulo-planilha')).toHaveText(tituloDoPeriodo());

  await edicao.getByLabel('Ticket').fill('PROJ-7');
  await edicao.getByRole('button', { name: 'Salvar' }).click();
  await expect(edicao).toHaveCount(0);

  // Dia já com ticket: abre a última linha do dia e avisa para usar Dividir dia.
  await dialogo.getByRole('button', { name: 'Testar notificação' }).click();
  edicao = page.locator('app-entry-dialog');
  await expect(edicao.getByLabel('Ticket')).toHaveValue('PROJ-7');
  await expect(
    page.getByText('Dia já tem 1 lançamento(s). Use Dividir dia para incluir outra task'),
  ).toBeVisible();
});
