import { Locator, Page } from '@playwright/test';

import { expect, test } from './app';
import {
  COL,
  abrirClientes,
  celula,
  criarPrimeiraPlanilha,
  escolherCliente,
  linhaDaData,
  primeiroDiaPendente,
  preencherColaborador,
} from './painel';

/** "17/12/2026" → "2026-12-17". */
function iso(dataBr: string): string {
  const [d, m, a] = dataBr.split('/');
  return `${a}-${m}-${d}`;
}

async function abrirAbaFeriados(page: Page): Promise<Locator> {
  await page.getByRole('button', { name: 'Configurações' }).first().click();
  const dialogo = page.locator('app-settings-dialog');
  await dialogo.getByRole('tab', { name: 'Feriados' }).click();
  const aba = dialogo.locator('app-feriados-form');
  await expect(aba.getByRole('table', { name: 'Feriados nacionais' })).toBeVisible();
  return aba;
}

async function fecharConfiguracoes(page: Page): Promise<void> {
  await page.locator('app-settings-dialog').getByRole('button', { name: 'Cancelar' }).click();
  await expect(page.locator('app-settings-dialog')).toHaveCount(0);
}

function chipDoDia(page: Page, data: string): Locator {
  return celula(linhaDaData(page, data), COL.atividade).locator('ts-status-chip.absence');
}

test('aba Feriados: nacionais calculados, feriado e férias preenchem e limpam a planilha (RF23, RF25, RF26, RN33)', async ({
  app,
}) => {
  const { page } = app;
  await criarPrimeiraPlanilha(page);
  const ano = new Date().getFullYear();

  // Nacionais do ano calculados pelo app (RN39).
  let aba = await abrirAbaFeriados(page);
  await expect(aba.getByTestId(`feriado-${ano}-12-25`)).toContainText('Natal');
  await expect(aba.getByTestId(`feriado-${ano}-12-25`)).toContainText('Calculado');
  await expect(
    aba.getByTestId(`feriado-${ano}-02-16`).or(aba.locator('.facultativo').first()),
  ).toContainText('Ponto facultativo');

  // Feriado manual num dia livre: o dia vira "Feriado" com o motivo.
  const dia = await (async () => {
    await fecharConfiguracoes(page);
    return primeiroDiaPendente(page);
  })();
  aba = await abrirAbaFeriados(page);
  await aba.getByTestId('feriado-data').fill(iso(dia));
  await aba.getByTestId('feriado-motivo').fill('Ponte de teste');
  await aba.getByRole('button', { name: 'Incluir' }).first().click();
  await expect(page.getByText(/Feriado incluído: 1 dia preenchido/)).toBeVisible();
  await expect(aba.getByTestId(`feriado-${iso(dia)}`)).toContainText('Manual');
  await fecharConfiguracoes(page);
  await expect(chipDoDia(page, dia)).toContainText('Feriado');

  // Excluir limpa o dia.
  aba = await abrirAbaFeriados(page);
  await aba.getByRole('button', { name: 'Excluir Ponte de teste' }).click();
  await page.locator('ts-confirm-dialog').getByRole('button', { name: 'Excluir' }).click();
  await expect(page.getByText(/Feriado excluído: 1 dia limpo/)).toBeVisible();
  await fecharConfiguracoes(page);
  await expect(linhaDaData(page, dia)).toContainText('Sem lançamento');

  // Férias de um dia: "Férias" com a observação; excluir limpa.
  aba = await abrirAbaFeriados(page);
  await aba.getByTestId('ferias-inicio').fill(iso(dia));
  await aba.getByTestId('ferias-fim').fill(iso(dia));
  await aba.getByTestId('ferias-observacao').fill('Folga de teste');
  await aba.getByTestId('form-ferias').getByRole('button', { name: 'Incluir' }).click();
  await expect(page.getByText(/Férias incluídas: 1 dia preenchido/)).toBeVisible();
  await fecharConfiguracoes(page);
  await expect(chipDoDia(page, dia)).toContainText('Férias');

  // Aplicar de novo não muda nada.
  await page.getByTestId('aplicar-feriados').click();
  await expect(page.getByText('Planilhas já estavam em dia')).toBeVisible();

  aba = await abrirAbaFeriados(page);
  await aba.getByRole('button', { name: /^Excluir férias de / }).click();
  await page.locator('ts-confirm-dialog').getByRole('button', { name: 'Excluir' }).click();
  await expect(page.getByText(/Férias excluídas: 1 dia limpo/)).toBeVisible();
  await fecharConfiguracoes(page);
  await expect(linhaDaData(page, dia)).toContainText('Sem lançamento');
});

test('localização detectada e feriado municipal do cliente; trocar a cidade mostra as diferenças (RF22, RF23, RF30, RN40)', async ({
  app,
}) => {
  const { page } = app;
  await criarPrimeiraPlanilha(page);
  const dia = await primeiroDiaPendente(page);

  let aba = await abrirAbaFeriados(page);
  await expect(aba).toContainText('Informe a localização para feriados estaduais e municipais.');
  await expect(aba.getByTestId('local-motivo')).toBeDisabled();

  // Detectar (dublê do e2e: Curitiba pelo sistema) só pré-preenche; Salvar grava.
  await aba.getByTestId('detectar-localizacao').click();
  await expect(aba.getByTestId('aviso-deteccao')).toContainText(
    'Detectado pela localização do sistema',
  );
  await expect(aba.getByTestId('localizacao-municipio')).toHaveValue('Curitiba');
  await aba.getByTestId('salvar-localizacao').click();
  await expect(page.getByText('Localização salva', { exact: false }).first()).toBeVisible();
  await expect(aba).toContainText('Feriados de Curitiba/PR');

  // Feriado municipal num dia livre: o dia vira "Feriado".
  await aba.getByTestId('local-data').fill(iso(dia));
  await aba.getByTestId('local-motivo').fill('Padroeira de teste');
  await aba.getByTestId('form-local').getByRole('button', { name: 'Incluir' }).click();
  await expect(page.getByText(/Feriado incluído: 1 dia preenchido/)).toBeVisible();
  await expect(aba.getByTestId(`local-${iso(dia)}`)).toContainText('Municipal · Curitiba/PR');
  await fecharConfiguracoes(page);
  await expect(chipDoDia(page, dia)).toContainText('Feriado');

  // Trocar para Londrina pela lista: a janela mostra o que sai e o efeito.
  aba = await abrirAbaFeriados(page);
  await aba.getByTestId('localizacao-municipio').fill('londr');
  await page.getByRole('option', { name: 'Londrina', exact: true }).click();
  await aba.getByTestId('salvar-localizacao').click();
  const janela = page.locator('app-diferencas-dialog');
  await expect(janela).toContainText('Feriados de Curitiba/PR → Londrina/PR');
  await expect(janela).toContainText('Padroeira de teste');
  await expect(janela.getByTestId('diferencas-efeito')).toContainText('1 dia será limpo');
  await janela.getByRole('button', { name: 'Confirmar' }).click();
  await expect(page.getByText(/Localização salva: 1 dia limpo/)).toBeVisible();
  await expect(aba).toContainText('Nenhum feriado estadual ou municipal neste ano.');
  await fecharConfiguracoes(page);
  await expect(linhaDaData(page, dia)).toContainText('Sem lançamento');
});

test('feriado municipal replicado em outro cliente e excluído só nele (RF32, RN41)', async ({
  app,
}) => {
  const { page } = app;
  await criarPrimeiraPlanilha(page);
  let aba = await abrirAbaFeriados(page);
  await aba.getByTestId('detectar-localizacao').click();
  await expect(aba.getByTestId('localizacao-municipio')).toHaveValue('Curitiba');
  await aba.getByTestId('salvar-localizacao').click();
  await expect(aba).toContainText('Feriados de Curitiba/PR');
  await fecharConfiguracoes(page);

  // Segundo cliente (copia a configuração) com a planilha do mesmo período.
  const clientes = await abrirClientes(page);
  await clientes.getByTestId('novo-cliente').fill('XYZ');
  await clientes.getByRole('button', { name: 'Incluir' }).click();
  await expect(page.getByTestId('toast').last()).toContainText('XYZ incluído e selecionado');
  await clientes.getByRole('button', { name: 'Fechar' }).click();
  await criarPrimeiraPlanilha(page);
  const dia = await primeiroDiaPendente(page);

  // No Cliente 1, incluir e replicar no XYZ: dois dias preenchidos.
  await escolherCliente(page, 'Cliente 1');
  aba = await abrirAbaFeriados(page);
  await expect(aba).toContainText('Estaduais e municipais · Cliente 1');
  await aba.getByTestId('local-data').fill(iso(dia));
  await aba.getByTestId('local-motivo').fill('Padroeira replicada');
  await aba.getByTestId('form-local').getByRole('button', { name: 'Incluir' }).click();
  const modal = page.locator('app-replicar-dialog');
  await expect(modal).toContainText('Deseja replicar em:');
  await modal.getByText('XYZ', { exact: true }).click();
  await modal.getByRole('button', { name: 'Confirmar' }).click();
  await expect(page.getByText(/Feriado incluído: 2 dias preenchidos/)).toBeVisible();
  await fecharConfiguracoes(page);
  await expect(chipDoDia(page, dia)).toContainText('Feriado');

  // No XYZ: excluir tira só dele.
  await escolherCliente(page, 'XYZ');
  await expect(chipDoDia(page, dia)).toContainText('Feriado');
  aba = await abrirAbaFeriados(page);
  await aba.getByRole('button', { name: 'Excluir Padroeira replicada' }).click();
  const confirmacao = page.locator('ts-confirm-dialog');
  await expect(confirmacao).toContainText('Continua em Cliente 1.');
  await confirmacao.getByRole('button', { name: 'Excluir' }).click();
  await expect(page.getByText(/Feriado excluído: 1 dia limpo/)).toBeVisible();
  await fecharConfiguracoes(page);
  await expect(linhaDaData(page, dia)).toContainText('Sem lançamento');

  await escolherCliente(page, 'Cliente 1');
  await expect(chipDoDia(page, dia)).toContainText('Feriado');
});

/** Próximo dia útil depois de hoje, "dd/mm/aaaa" (o dublê da API devolve um municipal nele). */
function proximoDiaUtil(): string {
  const d = new Date();
  do {
    d.setDate(d.getDate() + 1);
  } while (d.getDay() === 0 || d.getDay() === 6);
  const dois = (n: number) => String(n).padStart(2, '0');
  return `${dois(d.getDate())}/${dois(d.getMonth() + 1)}/${d.getFullYear()}`;
}

test('chave da feriadosapi: testar, salvar no cofre, Buscar na API preenche e remover (RF24, RF28, RN35, RN37)', async ({
  app,
}) => {
  const { page } = app;
  await criarPrimeiraPlanilha(page);
  let aba = await abrirAbaFeriados(page);
  await aba.getByTestId('detectar-localizacao').click();
  await expect(aba.getByTestId('localizacao-municipio')).toHaveValue('Curitiba');
  await aba.getByTestId('salvar-localizacao').click();
  await expect(aba).toContainText('Feriados de Curitiba/PR');

  // Sem chave: URL fixa, Não configurado e o Buscar desabilitado com a dica.
  await expect(aba.getByTestId('feriadosapi-url')).toHaveValue('https://feriadosapi.com/api/v1');
  await expect(aba.getByTestId('feriadosapi-url')).toBeDisabled();
  await expect(aba.getByTestId('situacao-feriadosapi')).toContainText('Não configurado');
  await expect(aba.getByTestId('buscar-na-api')).toBeDisabled();
  await expect(aba.getByTestId('dica-buscar')).toHaveText('Informe a chave da API acima');

  // Testar: a chave errada não grava; a do dublê do e2e conecta, vai já ao cofre (do e2e,
  // em memória) e libera o Buscar, sem esperar o Salvar.
  await aba.getByTestId('feriadosapi-chave').fill('chave-errada');
  await aba.getByTestId('feriadosapi-testar').click();
  await expect(aba.getByTestId('feriadosapi-resultado')).toContainText('Chave inválida');
  await expect(aba.getByTestId('buscar-na-api')).toBeDisabled();
  await aba.getByTestId('feriadosapi-chave').fill('chave-feriados-e2e');
  await aba.getByTestId('feriadosapi-testar').click();
  await expect(aba.getByTestId('feriadosapi-resultado')).toContainText(
    'Conectado; chave salva no cofre',
  );
  await expect(aba.getByTestId('situacao-feriadosapi')).not.toContainText('Não configurado');
  await expect(aba.getByTestId('buscar-na-api')).toBeEnabled();

  // Salvar do diálogo grava as outras abas; o padrão de um banco novo exige estes campos.
  const dialogo = page.locator('app-settings-dialog');
  const padrao = dialogo.locator('#form-padrao');
  await preencherColaborador(dialogo, 'Fulano');
  await padrao.getByLabel(/^Projeto\W*$/).fill('Projeto X');
  await padrao.getByLabel('Perfil').fill('Analista');
  await page
    .locator('app-settings-dialog mat-dialog-actions')
    .getByRole('button', { name: 'Salvar' })
    .click();
  await expect(page.locator('app-settings-dialog')).toHaveCount(0);

  // Buscar na API: o municipal do dublê entra e preenche o próximo dia útil.
  const dia = proximoDiaUtil();
  aba = await abrirAbaFeriados(page);
  await expect(aba.getByTestId('feriadosapi-chave')).toHaveAttribute('placeholder', 'Chave salva');
  await expect(aba.getByTestId('situacao-feriadosapi')).toContainText(/Conectado|Chave salva/);
  await expect(aba.getByTestId('buscar-na-api')).toBeEnabled();
  await aba.getByTestId('buscar-na-api').click();
  await expect(page.getByText(/1 feriado entrou da API: 1 dia preenchido/)).toBeVisible();
  await expect(aba.getByTestId(`local-${iso(dia)}`)).toContainText('Feriado municipal da API');
  await expect(aba.getByTestId(`local-${iso(dia)}`)).toContainText('Referência');

  // Buscar de novo: nada novo.
  await aba.getByTestId('buscar-na-api').click();
  await expect(
    page.getByText(/0 feriados entraram da API: planilhas já estavam em dia/),
  ).toBeVisible();

  // Remover chave volta a Não configurado.
  await aba.getByTestId('feriadosapi-remover').click();
  await page.locator('ts-confirm-dialog').getByRole('button', { name: 'Remover' }).click();
  await expect(aba.getByTestId('situacao-feriadosapi')).toContainText('Não configurado');
  await expect(aba.getByTestId('buscar-na-api')).toBeDisabled();
  await fecharConfiguracoes(page);
  await expect(chipDoDia(page, dia)).toContainText('Feriado');
});
