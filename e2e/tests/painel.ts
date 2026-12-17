import { Locator, Page } from '@playwright/test';
import { join } from 'node:path';
import { DatabaseSync } from 'node:sqlite';

import { AppEmExecucao, expect, tituloDoPeriodo } from './app';

/** Colunas da tabela do dashboard (RF04). */
export const COL = { data: 0, dia: 1, horas: 2, projeto: 3, ticket: 4, atividade: 5 } as const;

/**
 * Aba Colaborador de Configurações (RF33): preenche nome (e e-mail) e volta à
 * aba indicada; o nome vale para todos os clientes (RN43).
 */
export async function preencherColaborador(
  dialogo: Locator,
  nome: string,
  voltar = 'Padrão da planilha',
  email?: string,
): Promise<void> {
  await dialogo.getByRole('tab', { name: 'Colaborador' }).click();
  const form = dialogo.locator('#form-colaborador');
  await form.getByLabel('Nome do colaborador').fill(nome);
  if (email !== undefined) {
    await form.getByLabel('E-mail do colaborador').fill(email);
  }
  await dialogo.getByRole('tab', { name: voltar }).click();
}

export function linhas(page: Page): Locator {
  return page.locator('tr.mat-mdc-row');
}

export function linhaDaData(page: Page, data: string): Locator {
  return linhas(page).filter({ has: page.locator('td').first().getByText(data, { exact: true }) });
}

export function celula(linha: Locator, coluna: number): Locator {
  return linha.locator('td').nth(coluna);
}

export function indicador(page: Page, rotulo: string): Locator {
  return page.locator('ts-stat-tile').filter({ hasText: rotulo });
}

export async function criarPrimeiraPlanilha(page: Page): Promise<void> {
  await page.getByRole('button', { name: 'Nova planilha' }).click();
  await expect(page.getByTestId('titulo-planilha')).toHaveText(tituloDoPeriodo());
}

/** Primeiro dia útil sem lançamento: devolve a data (dd/MM/aaaa) da linha. */
export async function primeiroDiaPendente(page: Page): Promise<string> {
  const linha = linhas(page).filter({ hasText: 'Sem lançamento' }).first();
  return (await celula(linha, COL.data).innerText()).trim();
}

export async function editarInline(
  page: Page,
  data: string,
  coluna: number,
  valor: string,
): Promise<void> {
  await celula(linhaDaData(page, data), coluna).click();
  const campo = page.locator('ts-inline-edit-cell input');
  await campo.fill(valor);
  await campo.press('Enter');
  await expect(page.locator('ts-inline-edit-cell')).toHaveCount(0);
}

/**
 * Editar > Exportar xlsx (RF27): abre o modal, deixa o checkbox "Exportar
 * também as abas anteriores do ano" como pedido (RN36) e confirma.
 */
export async function exportarXlsx(page: Page, ano = false): Promise<Locator> {
  await page.getByRole('button', { name: 'Exportar xlsx' }).click();
  const modal = page.locator('app-export-dialog');
  const checkbox = modal.getByRole('checkbox', {
    name: 'Exportar também as abas anteriores do ano',
  });
  await expect(checkbox).toBeVisible();
  await checkbox.setChecked(ano);
  await modal.getByRole('button', { name: 'Exportar', exact: true }).click();
  await expect(modal).toHaveCount(0);
  return modal;
}

export async function pendencias(page: Page): Promise<number> {
  return Number((await indicador(page, 'Pendências').locator('.valor').innerText()).trim());
}

/**
 * Cadastra Projetos/Sistemas direto no banco temporário do teste (o banco novo
 * nasce sem lista), no cliente 1 (o único de um banco novo, RN27), e reabre o
 * app para a tela carregar a lista.
 */
export async function cadastrarProjetos(app: AppEmExecucao, nomes: string[]): Promise<Page> {
  const banco = new DatabaseSync(join(app.dados, 'Timesheet', 'timesheet.db'));
  try {
    const inserir = banco.prepare(
      'INSERT INTO projeto_sistema (cliente_id, nome, ordem) VALUES (1, ?, ?)',
    );
    nomes.forEach((nome, i) => inserir.run(nome, i + 1));
  } finally {
    banco.close();
  }
  return app.reabrir();
}

/** Combobox do cliente visível (barra da tabela ou estado vazio). */
export function comboCliente(page: Page): Locator {
  return page.locator('app-client-select mat-select');
}

export async function escolherCliente(page: Page, nome: string): Promise<void> {
  await comboCliente(page).click();
  await page.getByRole('option', { name: nome, exact: true }).click();
  await expect(comboCliente(page)).toContainText(nome);
}

export async function abrirClientes(page: Page): Promise<Locator> {
  await comboCliente(page).click();
  await page.getByRole('option', { name: 'Gerenciar clientes…' }).click();
  const dialogo = page.locator('app-clientes-dialog');
  await expect(dialogo.getByRole('heading', { name: 'Clientes' })).toBeVisible();
  return dialogo;
}
