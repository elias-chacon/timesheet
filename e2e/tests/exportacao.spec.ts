import { readdirSync } from 'node:fs';
import { hostname } from 'node:os';
import { join } from 'node:path';

import { expect, test, tituloDoPeriodo } from './app';
import {
  COL,
  criarPrimeiraPlanilha,
  editarInline,
  exportarXlsx,
  primeiroDiaPendente,
  preencherColaborador,
} from './painel';
import { partesDoXlsx } from './xlsx';

/** "16-11-2026 a 15-12-2026" → "2026-11-16-ate-12-15" (RN08). */
function periodoNoNome(titulo: string): string {
  const [di, mi, ai, , df, mf] = titulo.split(/[- ]/);
  return `${ai}-${mi}-${di}-ate-${mf}-${df}`;
}

/** PNG 1×1 válido. */
const PNG_1X1 = Buffer.from(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==',
  'base64',
);

test('Exportar xlsx grava o período selecionado com o nome da RN08 (RF09)', async ({ app }) => {
  const { page } = app;
  // Planilha criada antes de configurar o padrão: a em aberto recebe o cabeçalho (RN05).
  await criarPrimeiraPlanilha(page);
  await expect(page.locator('app-period-header')).toContainText('Colaborador não definido');

  await page.getByRole('button', { name: 'Configurações' }).first().click();
  const dialogo = page.locator('app-settings-dialog');
  const campos = dialogo.locator('#form-padrao');
  await preencherColaborador(dialogo, 'Beltrano Conceição');
  await campos.getByLabel(/^Projeto\W*$/).fill('Projeto X');
  await campos.getByLabel('Perfil').fill('Analista');
  await dialogo
    .getByTestId('arquivo-logo')
    .setInputFiles({ name: 'logo.png', mimeType: 'image/png', buffer: PNG_1X1 });
  await dialogo.getByRole('button', { name: 'Laranja #F58220' }).click();
  await dialogo.getByRole('button', { name: 'Salvar', exact: true }).click();
  await expect(dialogo).toHaveCount(0);
  await expect(page.getByText('Padrão salvo e aplicado à planilha em aberto')).toBeVisible();
  const cabecalho = page.locator('app-period-header');
  await expect(cabecalho).toContainText('Beltrano Conceição');
  await expect(cabecalho.locator('img')).toBeVisible();

  const data = await primeiroDiaPendente(page);
  await editarInline(page, data, COL.ticket, 'PROJ-42');

  await exportarXlsx(page);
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
  expect(aba).toMatch(/<f>SUM\(D8:D\d+\)<\/f>/); // linha Total, como na referência
  const textos = aba + (partes.get('xl/sharedStrings.xml') ?? '');
  expect(textos).toContain('PROJ-42');
  expect(textos).toContain('Beltrano Conceição');
  expect(textos).toContain('Analista');
  expect(textos).toContain('Total');
  expect([...partes.keys()].some((nome) => nome.startsWith('xl/media/'))).toBe(true);
  expect(partes.get('xl/styles.xml')).toContain('F58220');
});

test('Exportar xlsx com as abas anteriores do ano, a mais recente primeiro (RF27, RN36)', async ({
  app,
}) => {
  const { page } = app;
  await criarPrimeiraPlanilha(page);
  const primeiro = tituloDoPeriodo();
  await page.getByRole('button', { name: 'Nova planilha' }).click();
  const titulo = page.getByTestId('titulo-planilha');
  await expect(titulo).not.toHaveText(primeiro);
  const segundo = (await titulo.innerText()).trim();
  // "Ano" = ano da data final (RN36, P33): o anterior só vai se terminar no mesmo ano.
  const anoFim = (t: string) => t.slice(-4);
  const esperadas = anoFim(primeiro) === anoFim(segundo) ? [segundo, primeiro] : [segundo];

  // O modal mostra as abas que irão, e a escolha fica gravada.
  await page.getByRole('button', { name: 'Exportar xlsx' }).click();
  const modal = page.locator('app-export-dialog');
  const checkbox = modal.getByRole('checkbox', {
    name: 'Exportar também as abas anteriores do ano',
  });
  await expect(checkbox).not.toBeChecked();
  await expect(modal).toContainText(`Só a aba ${segundo}`);
  await checkbox.check();
  await expect(modal.getByRole('listitem')).toHaveText(esperadas);
  await modal.getByRole('button', { name: 'Exportar', exact: true }).click();
  await expect(page.getByText(/Planilha exportada: /)).toBeVisible();

  const [arquivo] = readdirSync(app.exportacoes);
  const pasta = partesDoXlsx(join(app.exportacoes, arquivo)).get('xl/workbook.xml')!;
  const nomes = [...pasta.matchAll(/<sheet [^>]*name="([^"]+)"/g)].map((m) => m[1]);
  expect(nomes).toEqual(esperadas);

  await page.getByRole('button', { name: 'Exportar xlsx' }).click();
  await expect(checkbox).toBeChecked();
  await modal.getByRole('button', { name: 'Cancelar' }).click();
  await expect(modal).toHaveCount(0);
  expect(readdirSync(app.exportacoes)).toHaveLength(1);
});
