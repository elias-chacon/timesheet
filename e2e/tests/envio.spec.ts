import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { DatabaseSync } from 'node:sqlite';

import { Locator, Page } from '@playwright/test';

import { AppEmExecucao, expect, test } from './app';
import { criarPrimeiraPlanilha, preencherColaborador } from './painel';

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
  await expect(page.getByTestId('toast').last()).toContainText('Informe o servidor SMTP.');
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
  await form.getByLabel('Assunto').fill('{colaborador}');
  await expect(previa).toContainText('campo desconhecido');
  await form.getByLabel('Assunto').fill('TS {fim:mm/aaaa}');

  // Cliente 1 sai do Padrão para este modelo (um por cliente, RN46).
  await form.getByTestId('amarrar-cliente-modelo').click();
  await page.getByRole('option', { name: 'Cliente 1 (em Padrão)' }).click();
  await expect(form.getByTestId('chip-modelo')).toContainText('sai de Padrão');
  await form.getByRole('button', { name: 'Salvar' }).click();
  // Salvar fecha o modal e confirma num toast (DT-29).
  await expect(form).toHaveCount(0);
  await expect(page.getByTestId('toast').last()).toContainText('Modelo Cliente com logo salvo');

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

/**
 * Cria a planilha do período atual pela tela e a leva um ano para trás no
 * banco do teste (período encerrado, RN48), com colaborador com e-mail e a Ana
 * principal do cliente 1; reabre o app. Devolve o título do período.
 */
async function periodoEncerrado(app: AppEmExecucao): Promise<{ page: Page; titulo: string }> {
  await criarPrimeiraPlanilha(app.page);
  const banco = new DatabaseSync(join(app.dados, 'Timesheet', 'timesheet.db'));
  let titulo = '';
  try {
    banco.exec(`UPDATE lancamento SET data = date(data, '-1 year');
      UPDATE planilha SET inicio = date(inicio, '-1 year'), fim = date(fim, '-1 year');
      UPDATE colaborador SET nome = 'Fulano de Tal', email = 'fulano@exemplo.test';
      UPDATE padrao SET projeto = 'XYZ', perfil = 'Dev';
      INSERT INTO destinatario (id, nome, email) VALUES (1, 'Ana Souza', 'ana@exemplo.test');
      INSERT INTO destinatario_cliente (destinatario_id, cliente_id, principal) VALUES (1, 1, 1);`);
    const p = banco.prepare('SELECT inicio, fim FROM planilha').get() as {
      inicio: string;
      fim: string;
    };
    const br = (d: string) => d.split('-').reverse().join('-');
    titulo = `${br(p.inicio)} a ${br(p.fim)}`;
    banco.prepare('UPDATE planilha SET titulo = ?').run(titulo);
  } finally {
    banco.close();
  }
  const page = await app.reabrir();
  await expect(page.getByTestId('titulo-planilha')).toHaveText(titulo);
  return { page, titulo };
}

/** Abre o modal Exportar xlsx com o checkbox de e-mail marcado. */
async function exportarComEmail(page: Page, rotulo: string): Promise<Locator> {
  await page.getByRole('button', { name: 'Exportar xlsx' }).click();
  const modal = page.locator('app-export-dialog');
  const secao = modal.getByTestId('secao-envio');
  await expect(secao.getByTestId('destinatario-envio')).toContainText(
    '★ Ana Souza <ana@exemplo.test>',
  );
  await secao.getByRole('checkbox', { name: rotulo }).check();
  return modal;
}

function enviadaPara(app: AppEmExecucao): string {
  const banco = new DatabaseSync(join(app.dados, 'Timesheet', 'timesheet.db'), { readOnly: true });
  try {
    return (banco.prepare('SELECT enviada_para FROM planilha').get() as { enviada_para: string })
      .enviada_para;
  } finally {
    banco.close();
  }
}

const SVG_ASSINATURA =
  '<svg xmlns="http://www.w3.org/2000/svg" width="120" height="40"><rect width="120" height="40" fill="#0b1641"/><circle cx="20" cy="20" r="12" fill="#f58220"/></svg>';

test('Modelo de e-mail: SVG colado ou escolhido vira PNG e continua depois de salvar (RN47)', async ({
  app,
}) => {
  const { page } = app;
  const dialogo = await abrirColaborador(page);
  const secao = dialogo.locator('app-modelos-email-form');
  await secao.getByRole('button', { name: 'Novo modelo' }).click();
  const form = page.locator('app-modelo-email-form-dialog');
  await form.getByLabel('Nome do modelo').fill('Assinatura');
  const corpo = form.getByRole('textbox', { name: 'Corpo do e-mail' });
  await corpo.click();
  await page.keyboard.type('Atenciosamente');

  // Colar HTML de assinatura com SVG embutido (ex.: copiado do webmail).
  const html = `<p><img width="120" src="data:image/svg+xml;base64,${Buffer.from(SVG_ASSINATURA).toString('base64')}"></p>`;
  await corpo.evaluate((alvo, h) => {
    const dados = new DataTransfer();
    dados.setData('text/html', h);
    alvo.dispatchEvent(
      new ClipboardEvent('paste', { clipboardData: dados, bubbles: true, cancelable: true }),
    );
  }, html);
  // Arquivo .svg pelo botão de imagem.
  const escolha = page.waitForEvent('filechooser');
  await form.locator('.ql-image').click();
  await (
    await escolha
  ).setFiles({
    name: 'assinatura.svg',
    mimeType: 'image/svg+xml',
    buffer: Buffer.from(SVG_ASSINATURA),
  });
  const imagens = corpo.locator('img');
  await expect(imagens).toHaveCount(2);
  await expect(imagens.nth(0)).toHaveAttribute('src', /^data:image\/png;base64,/);
  await expect(imagens.nth(1)).toHaveAttribute('src', /^data:image\/png;base64,/);
  await expect(form.locator('.ts-html-editor-erro')).toHaveCount(0);

  await form.getByRole('button', { name: 'Salvar' }).click();
  await expect(form).toHaveCount(0);
  await expect(page.getByTestId('toast').last()).toContainText('Modelo Assinatura salvo');

  // Reaberto: as duas imagens voltam ao editor.
  await secao.getByRole('button', { name: 'Editar Assinatura' }).click();
  await expect(corpo.locator('img')).toHaveCount(2);
  await expect(corpo.locator('img').first()).toHaveAttribute('src', /^data:image\/png;base64,/);
  await form.getByRole('button', { name: 'Cancelar' }).click();
});

test('Exportar período encerrado: abre o e-mail no programa (.eml) e Marcar como enviada (RF36, RF37, RN50, P45)', async ({
  app,
}) => {
  const { page, titulo } = await periodoEncerrado(app);
  const modal = await exportarComEmail(page, 'Abrir e-mail para');
  await modal.getByRole('button', { name: 'Exportar e abrir e-mail' }).click();
  await expect(modal).toHaveCount(0);
  await expect(page.getByText('E-mail aberto no seu programa de e-mail')).toBeVisible();

  // O dublê guarda o .eml que o programa de e-mail abriria (sem abrir nada).
  const eml = readFileSync(join(app.exportacoes, 'aberto.eml'), 'utf8');
  expect(eml).toContain('X-Unsent: 1');
  expect(eml).toMatch(/^To: "Ana Souza" <ana@exemplo\.test>/m);
  expect(eml).toMatch(/^From: "Fulano de Tal" <fulano@exemplo\.test>/m);
  const [inicio, fim] = titulo.split(' a ').map((d) => d.split('-').reverse().join('-'));
  expect(eml).toContain(`Subject: Timesheet ${inicio} a ${fim}`);
  expect(eml).toMatch(/filename="timesheet-.*\.xlsx"/);
  expect(enviadaPara(app)).toBe('');

  await page.getByRole('button', { name: 'Marcar como enviada' }).click();
  await expect(page.getByText('Marcada como enviada para ana@exemplo.test')).toBeVisible();
  expect(enviadaPara(app)).toBe('ana@exemplo.test');

  // ✅ depois do título e no combobox, com para quem e quando (RF38).
  const selo = page.locator('.titulo h2').getByRole('img', {
    name: /^enviado para ana@exemplo\.test em \d{2}\/\d{2}\/\d{4} \d{2}:\d{2}$/,
  });
  await expect(selo).toHaveText('✅');
  await expect(page.locator('app-period-select').getByTestId('enviada')).toBeVisible();

  // Reaberto o app, a marca continua (RN49).
  const reaberta = await app.reabrir();
  await expect(reaberta.locator('.titulo h2').getByTestId('enviada')).toBeVisible();
});

test('Exportar período encerrado por SMTP: envia com o modelo e marca; marca (RF36, RF37, RN49)', async ({
  app,
}) => {
  const { page } = await periodoEncerrado(app);
  const dialogo = await abrirColaborador(page);
  await dialogo.getByRole('radio', { name: /Servidor SMTP/ }).check();
  await dialogo.getByTestId('smtp-servidor').fill('smtp.exemplo.test');
  await dialogo.getByTestId('smtp-senha').fill(SENHA_E2E);
  await dialogo.getByRole('button', { name: 'Salvar', exact: true }).click();
  await expect(dialogo).toHaveCount(0);

  const modal = await exportarComEmail(page, 'Enviar para');
  await modal.getByRole('button', { name: 'Exportar e enviar' }).click();
  await expect(page.getByText('Exportado e enviado para ana@exemplo.test')).toBeVisible();
  const eml = readFileSync(join(app.exportacoes, 'smtp-enviado.eml'), 'utf8');
  expect(eml).not.toContain('X-Unsent');
  expect(eml).toContain('Content-Type: text/html');
  expect(enviadaPara(app)).toBe('ana@exemplo.test');
});
