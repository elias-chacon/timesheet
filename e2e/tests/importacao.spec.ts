import { execFileSync } from 'node:child_process';
import { resolve } from 'node:path';

import { expect, test } from './app';
import { COL, celula, editarInline, linhaDaData } from './painel';

// O xlsx importado é a amostra neutra de internal/xlsx/amostra (layout novo,
// layout antigo e uma aba fora do padrão), gerada na hora por tools/amostra-xlsx.
// No e2e o "Importar xlsx" lê TIMESHEET_E2E_IMPORT_FILE sem abrir o diálogo (DT-14).
const REPOSITORIO = resolve(__dirname, '..', '..');

test('Importar xlsx: relatório com as linhas fora do período, períodos no combobox e merge só dos dias diferentes (RF12, RN09, RN26)', async ({
  app,
}) => {
  test.setTimeout(120_000); // go run compila o gerador na primeira vez
  execFileSync('go', ['run', './tools/amostra-xlsx', app.importacao], {
    cwd: REPOSITORIO,
    stdio: 'ignore',
  });
  const { page } = app;
  await expect(page.getByText('Nenhuma planilha ainda')).toBeVisible();

  await page.getByRole('button', { name: 'Importar xlsx' }).click();
  let dialogo = page.locator('app-import-dialog');
  await expect(dialogo.getByTestId('arquivo-importado')).toHaveText('importar.xlsx');
  const nova = dialogo.getByTestId('aba-16-10-2026 a 15-11-2026');
  await expect(nova).toContainText('32');
  await expect(nova).toContainText('Nova');
  await expect(dialogo.getByTestId('aba-16-02-2026 a 15-03-2026')).toContainText('28');
  await expect(dialogo.getByTestId('aba-Resumo')).toContainText('Fica de fora');

  // RN09: linhas com data fora do período da aba ficam de fora e são listadas.
  const ocorrencias = dialogo.getByTestId('ocorrencias');
  await expect(ocorrencias.locator('li')).toHaveCount(3);
  await expect(ocorrencias).toContainText('16-10-2026 a 15-11-2026 · linha 40 · 16/11/2026');
  await expect(ocorrencias).toContainText('16-10-2026 a 15-11-2026 · linha 41 · 17/11/2026');
  await expect(ocorrencias).toContainText('16-02-2026 a 15-03-2026 · linha 36 · 15/03/2025');
  await expect(ocorrencias).toContainText('data fora do período da aba');
  await expect(dialogo).toContainText('Projetos/Sistemas novos entram na lista: ABC, XYZ, ABC/XYZ');
  await expect(dialogo).toContainText('recebe o cabeçalho de 16-10-2026 a 15-11-2026');

  await dialogo.getByTestId('confirmar-importacao').click();
  await expect(dialogo.getByTestId('resultado-importacao')).toContainText('2 planilhas importadas');
  await dialogo.getByRole('button', { name: 'Fechar' }).click();
  await expect(dialogo).toHaveCount(0);

  // Abre a mais recente, com o cabeçalho da aba; o combobox lista os 2 períodos.
  await expect(page.getByTestId('titulo-planilha')).toHaveText('16-10-2026 a 15-11-2026');
  await expect(page.getByText('Pessoa Exemplo')).toBeVisible();
  await expect(page.getByText('123456')).toBeVisible();
  await page.locator('app-period-select mat-select').click();
  await expect(page.getByRole('option')).toHaveText([
    /^\s*16-10-2026 a 15-11-2026 mais recente/,
    /^\s*16-02-2026 a 15-03-2026\s*$/,
  ]);
  await page.keyboard.press('Escape');

  // De novo, sem mudar nada: os dois períodos já existem e estão iguais (RN26).
  await page.getByRole('button', { name: 'Importar xlsx' }).click();
  dialogo = page.locator('app-import-dialog');
  await expect(dialogo.getByTestId('situacao-16-10-2026 a 15-11-2026')).toHaveText(
    'sem diferenças',
  );
  await expect(dialogo.getByTestId('situacao-16-02-2026 a 15-03-2026')).toHaveText(
    'sem diferenças',
  );
  await expect(dialogo.getByTestId('conflitos')).toHaveCount(0);
  await expect(dialogo.getByTestId('confirmar-importacao')).toBeDisabled();
  await dialogo.getByRole('button', { name: 'Cancelar' }).click();

  // O usuário muda o ticket de 16/10 no app: só esse dia diverge e pede escolha.
  await editarInline(page, '16/10/2026', COL.ticket, 'APP-9');
  await page.getByRole('button', { name: 'Importar xlsx' }).click();
  dialogo = page.locator('app-import-dialog');
  await expect(dialogo.getByTestId('situacao-16-10-2026 a 15-11-2026')).toHaveText(
    '1 dia diferente',
  );
  const conflito = dialogo.getByTestId('conflito-16-10-2026 a 15-11-2026|2026-10-16');
  await expect(conflito).toContainText('16/10/2026');
  await expect(conflito).toContainText('ABC · APP-9');
  await expect(conflito).toContainText('ABC · ABC-1');
  const confirmar = dialogo.getByTestId('confirmar-importacao');
  await expect(confirmar).toBeDisabled(); // padrão: fica o app
  await dialogo.getByTestId('usar-xlsx-16-10-2026 a 15-11-2026|2026-10-16').click();
  await expect(confirmar).toHaveText('Importar (1)');
  await confirmar.click();
  const resultado = dialogo.getByTestId('resultado-importacao');
  await expect(resultado).toContainText('1 período existente atualizado (1 dia do xlsx)');
  await expect(resultado).toContainText('1 período já existente ficou como estava');
  await dialogo.getByRole('button', { name: 'Fechar' }).click();
  await expect(page.getByTestId('titulo-planilha')).toHaveText('16-10-2026 a 15-11-2026');
  await expect(celula(linhaDaData(page, '16/10/2026'), COL.ticket)).toHaveText('ABC-1');
});
