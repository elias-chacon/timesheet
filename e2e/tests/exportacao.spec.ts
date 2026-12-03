import { readdirSync } from 'node:fs';
import { hostname } from 'node:os';
import { join } from 'node:path';

import { expect, test, tituloDoPeriodo } from './app';
import { COL, criarPrimeiraPlanilha, editarInline, primeiroDiaPendente } from './painel';
import { partesDoXlsx } from './xlsx';

/** "16-11-2026 a 15-12-2026" → "2026-11-16-ate-12-15" (RN08). */
function periodoNoNome(titulo: string): string {
  const [di, mi, ai, , df, mf] = titulo.split(/[- ]/);
  return `${ai}-${mi}-${di}-ate-${mf}-${df}`;
}

test('Exportar xlsx grava o período selecionado com o nome da RN08 (RF09)', async ({ app }) => {
  const { page } = app;
  await page.getByRole('button', { name: 'Configurações' }).first().click();
  const dialogo = page.locator('app-settings-dialog');
  const campos = dialogo.locator('#form-padrao');
  await campos.getByLabel('Colaborador').fill('Beltrano Conceição');
  await campos.getByLabel(/^Projeto\W*$/).fill('Projeto X');
  await campos.getByLabel('Perfil').fill('Analista');
  await dialogo.getByRole('button', { name: 'Salvar', exact: true }).click();
  await expect(dialogo).toHaveCount(0);

  await criarPrimeiraPlanilha(page);
  const data = await primeiroDiaPendente(page);
  await editarInline(page, data, COL.ticket, 'PROJ-42');

  await page.getByRole('button', { name: 'Exportar xlsx' }).click();
  const titulo = tituloDoPeriodo();
  const esperado = `timesheet-${periodoNoNome(titulo)}-beltrano-conceicao-${hostname()}.xlsx`;
  await expect(page.getByText(/Planilha exportada: /)).toBeVisible();
  const arquivos = readdirSync(app.exportacoes);
  expect(arquivos).toHaveLength(1);
  expect(arquivos[0].toLowerCase()).toBe(esperado.toLowerCase());
  await expect(page.getByText(`Planilha exportada: ${arquivos[0]}`)).toBeVisible();

  const partes = partesDoXlsx(join(app.exportacoes, arquivos[0]));
  const pasta = partes.get('xl/workbook.xml')!;
  expect(pasta.match(/<sheet /g)).toHaveLength(1);
  expect(pasta).toContain(`name="${titulo}"`);
  expect(pasta).toContain('fullCalcOnLoad="true"');
  const aba = partes.get('xl/worksheets/sheet1.xml')!;
  expect(aba).toContain('<mergeCell ref="C3:J3"/>');
  expect(aba).toContain('<f>TEXT(B8,&#34;DDD&#34;)</f>');
  const textos = aba + (partes.get('xl/sharedStrings.xml') ?? '');
  expect(textos).toContain('PROJ-42');
  expect(textos).toContain('Beltrano Conceição');
});
