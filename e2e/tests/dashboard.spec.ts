import { expect, test, tituloDoPeriodo } from './app';
import {
  COL,
  cadastrarProjetos,
  celula,
  criarPrimeiraPlanilha,
  editarInline,
  indicador,
  linhaDaData,
  linhas,
  pendencias,
  primeiroDiaPendente,
} from './painel';

test('sem planilha mostra o estado vazio e cria a do período de hoje (RF02, RN01)', async ({
  app,
}) => {
  const { page } = app;
  await expect(page.getByText('Nenhuma planilha ainda')).toBeVisible();

  await criarPrimeiraPlanilha(page);

  const [inicio, fim] = tituloDoPeriodo()
    .split(' a ')
    .map((t) => t.split('-').reverse().join('-'));
  const dias = (Date.parse(fim) - Date.parse(inicio)) / 86_400_000 + 1;
  await expect(linhas(page)).toHaveCount(dias);
  await expect(page.locator('app-period-strip button')).toHaveCount(dias);
  await expect(page.getByText('Planilha criada')).toBeVisible();
});

test('ticket inline calcula as horas e atualiza indicadores e faixa (RF06, RN02)', async ({
  app,
}) => {
  const { page } = app;
  await criarPrimeiraPlanilha(page);
  const antes = await pendencias(page);
  const data = await primeiroDiaPendente(page);

  await editarInline(page, data, COL.ticket, '  PROJ-405 ');

  const linha = linhaDaData(page, data);
  await expect(celula(linha, COL.ticket)).toHaveText('PROJ-405');
  await expect(celula(linha, COL.horas)).toHaveText('08:00');
  await expect(indicador(page, 'Horas lançadas')).toContainText('08:00');
  expect(await pendencias(page)).toBe(antes - 1);
  const dia = String(Number(data.slice(0, 2)));
  await expect(page.locator('app-period-strip button.ticket')).toHaveText(new RegExp(`${dia}$`));
});

test('Esc cancela a edição inline sem gravar', async ({ app }) => {
  const { page } = app;
  await criarPrimeiraPlanilha(page);
  const data = await primeiroDiaPendente(page);

  await celula(linhaDaData(page, data), COL.ticket).click();
  const campo = page.locator('ts-inline-edit-cell input');
  await campo.fill('PROJ-1');
  await campo.press('Escape');

  await expect(page.locator('ts-inline-edit-cell')).toHaveCount(0);
  await expect(celula(linhaDaData(page, data), COL.ticket)).toHaveText('');
  await expect(celula(linhaDaData(page, data), COL.atividade)).toHaveText('Sem lançamento');
});

test('Projeto/Sistema é escolhido na lista cadastrada e grava ao selecionar', async ({ app }) => {
  await criarPrimeiraPlanilha(app.page);
  const page = await cadastrarProjetos(app, ['ABC', 'XYZ']);
  const data = await primeiroDiaPendente(page);

  await celula(linhaDaData(page, data), COL.projeto).click();
  await page.locator('ts-inline-edit-cell mat-select').click();
  await page.getByRole('option', { name: 'ABC', exact: true }).click();

  await expect(celula(linhaDaData(page, data), COL.projeto).locator('.etiqueta')).toHaveText('ABC');
});

test('ausência digitada vira grafia canônica, chip e sai das pendências (RN04)', async ({
  app,
}) => {
  const { page } = app;
  await criarPrimeiraPlanilha(page);
  const antes = await pendencias(page);
  // Feriados nacionais do período já vêm preenchidos (RN33): conta a partir deles.
  const ausencias = async () =>
    Number(
      /(\d+) ausências?/.exec(
        (await indicador(page, 'Dias úteis com lançamento').locator('.dica').textContent()) ?? '',
      )?.[1] ?? 0,
    );
  const ausenciasAntes = await ausencias();
  const data = await primeiroDiaPendente(page);

  await editarInline(page, data, COL.atividade, 'feriado');

  await expect(
    celula(linhaDaData(page, data), COL.atividade).locator('ts-status-chip.absence'),
  ).toHaveText('Feriado');
  expect(await pendencias(page)).toBe(antes - 1);
  await expect(indicador(page, 'Dias úteis com lançamento')).toContainText(
    ausenciasAntes === 0 ? '1 ausência' : `${ausenciasAntes + 1} ausências`,
  );
});

test('lançamentos continuam lá ao reabrir o app', async ({ app }) => {
  let page = app.page;
  await criarPrimeiraPlanilha(page);
  const data = await primeiroDiaPendente(page);
  await editarInline(page, data, COL.ticket, 'PROJ-380');

  page = await app.reabrir();

  await expect(page.getByTestId('titulo-planilha')).toHaveText(tituloDoPeriodo());
  await expect(celula(linhaDaData(page, data), COL.ticket)).toHaveText('PROJ-380');
  await expect(celula(linhaDaData(page, data), COL.horas)).toHaveText('08:00');
});

test('Nova planilha cria o período seguinte e o combobox volta ao anterior (RF05)', async ({
  app,
}) => {
  const { page } = app;
  await criarPrimeiraPlanilha(page);
  const atual = tituloDoPeriodo();

  await page.getByRole('button', { name: 'Nova planilha' }).click();
  const titulo = page.getByTestId('titulo-planilha');
  await expect(titulo).not.toHaveText(atual);
  const seguinte = (await titulo.innerText()).trim();
  await expect(page.locator('app-period-select')).toContainText(seguinte);

  await page.locator('app-period-select mat-select').click();
  await page.getByRole('option', { name: atual }).click();

  await expect(titulo).toHaveText(atual);
});
