import { Locator, Page } from '@playwright/test';

import { expect, test, tituloDoPeriodo } from './app';
import { preencherColaborador } from './painel';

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
  await preencherColaborador(dialogo, 'Fulano');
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
  await expect(page.getByTestId('toast').last()).toContainText('horário do lembrete');
  await expect(dialogo.getByText('Use HH:MM')).toBeVisible();

  await horario.fill('23:59'); // não dispara durante o teste
  await dialogo.getByRole('button', { name: 'Salvar', exact: true }).click();
  await expect(dialogo).toHaveCount(0);

  dialogo = await abrirNotificacoes(page);
  await expect(dialogo.getByRole('radio', { name: 'Horário' })).toBeChecked();
  await expect(dialogo.getByTestId('lembrete-horario')).toHaveValue('23:59');
});

test('Notificações internas: tempo do toast testado, salvo e aplicado; inválido barra o Salvar (RNF17)', async ({
  app,
}) => {
  const { page } = app;
  let dialogo = await abrirNotificacoes(page);
  const sistema = dialogo.getByTestId('secao-notificacoes-sistema');
  const internas = dialogo.getByTestId('secao-notificacoes-internas');
  await expect(sistema.getByRole('heading', { name: 'Notificações do sistema' })).toBeVisible();
  await expect(sistema.getByRole('button', { name: 'Testar notificação' })).toBeVisible();
  await expect(internas.getByRole('heading', { name: 'Notificações internas' })).toBeVisible();
  const segundos = internas.getByTestId('toast-segundos');
  await expect(segundos).toHaveValue('2');
  if (process.env.CAPTURA) {
    await internas.scrollIntoViewIfNeeded();
    await page.screenshot({ path: process.env.CAPTURA });
  }

  // Testar aviso usa o tempo digitado, antes de salvar.
  await segundos.fill('6');
  await internas.getByTestId('testar-toast').click();
  await expect(page.getByTestId('toast').last()).toContainText('6 s na tela');

  await segundos.fill('31');
  await expect(internas.getByTestId('testar-toast')).toBeDisabled();
  await preencherPadrao(dialogo);
  await dialogo.getByRole('button', { name: 'Salvar', exact: true }).click();
  await expect(page.getByTestId('toast').last()).toContainText('tempo do aviso');
  await expect(dialogo).toBeVisible();

  await segundos.fill('6');
  await dialogo.getByRole('button', { name: 'Salvar', exact: true }).click();
  await expect(dialogo).toHaveCount(0);
  // O aviso do Salvar já usa os 6 s: ainda na tela depois de 4 s.
  const aviso = page.getByTestId('toast').last();
  await expect(aviso).toBeVisible();
  await page.waitForTimeout(4000);
  await expect(aviso).toBeVisible();

  // Reaberto o app, o tempo salvo continua.
  const reaberta = await app.reabrir();
  await reaberta.getByRole('button', { name: 'Configurações' }).first().click();
  dialogo = reaberta.locator('app-settings-dialog');
  await dialogo.getByRole('tab', { name: 'Notificações' }).click();
  await expect(dialogo.getByTestId('toast-segundos')).toHaveValue('6');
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
