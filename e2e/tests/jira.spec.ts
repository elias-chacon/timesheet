import { Locator, Page } from '@playwright/test';

import { expect, test } from './app';

// No e2e o Jira é um dublê sem rede (DT-14): "token-e2e" responde como a conta
// "Pessoa E2E" com três tasks; "token-e2e-vencido" dá 401. O token fica em
// memória, nunca no cofre do usuário, e "Abrir página de tokens" não abre nada.

async function abrirConfiguracoes(page: Page): Promise<Locator> {
  await page.getByRole('button', { name: 'Configurações' }).first().click();
  const dialogo = page.locator('app-settings-dialog');
  await expect(dialogo.getByRole('tab', { name: 'Jira' })).toBeVisible();
  return dialogo;
}

/** Banco novo: o Salvar grava todas as abas e o padrão exige estes campos; ABC entra na lista (RN18). */
async function preencherPadrao(dialogo: Locator): Promise<void> {
  await dialogo.getByRole('tab', { name: 'Padrão da planilha' }).click();
  const campos = dialogo.locator('#form-padrao');
  await campos.getByLabel('Colaborador').fill('Fulano');
  await campos.getByLabel(/^Projeto\W*$/).fill('Projeto X');
  await campos.getByLabel('Perfil').fill('Analista');
  const novo = dialogo.getByTestId('novo-item');
  await novo.fill('ABC');
  await novo.press('Enter');
  await expect(dialogo.locator('ts-list-editor .nome').last()).toHaveValue('ABC');
}

async function configurarJira(dialogo: Locator, token: string): Promise<void> {
  await dialogo.getByRole('tab', { name: 'Jira' }).click();
  await dialogo.getByRole('switch', { name: 'Usar Jira' }).click();
  await dialogo.getByTestId('jira-url').fill('jira.exemplo.test/jira/your-work');
  await dialogo.getByTestId('jira-email').fill('pessoa@exemplo.test');
  await dialogo.getByTestId('jira-token').fill(token);
}

/** Tela de edição de hoje pelo "clique" no lembrete (Testar notificação, dublê do toast); Configurações fica aberta por baixo. */
async function abrirHoje(page: Page): Promise<Locator> {
  const dialogo = await abrirConfiguracoes(page);
  await dialogo.getByRole('tab', { name: 'Notificações' }).click();
  await dialogo.getByRole('button', { name: 'Testar notificação' }).click();
  const edicao = page.locator('app-entry-dialog');
  await expect(edicao.getByTestId('subtitulo')).toBeVisible();
  return edicao;
}

test('Jira: URL normalizada, Testar conexão e sugestões no Ticket preenchem Atividade e Projeto (RF18, RF19, RN17–RN19, RN23)', async ({
  app,
}) => {
  const { page } = app;
  let dialogo = await abrirConfiguracoes(page);
  await preencherPadrao(dialogo);
  await configurarJira(dialogo, 'token-e2e');
  await dialogo.getByTestId('testar-conexao').click();
  await expect(dialogo.getByTestId('resultado-conexao')).toHaveText('Conectado como Pessoa E2E');
  await dialogo.getByRole('button', { name: 'Salvar', exact: true }).click();
  await expect(dialogo).toHaveCount(0);

  // Reaberta: URL só com o site, token mascarado e nunca devolvido (RN20, RN23).
  dialogo = await abrirConfiguracoes(page);
  await dialogo.getByRole('tab', { name: 'Jira' }).click();
  await expect(dialogo.getByTestId('jira-url')).toHaveValue('https://jira.exemplo.test');
  await expect(dialogo.getByTestId('jira-token')).toHaveValue('');
  await expect(dialogo.getByTestId('jira-token')).toHaveAttribute('placeholder', 'Token salvo');
  await expect(dialogo.getByTestId('situacao-jira')).toContainText('Conectado');
  await expect(page.getByText('token-e2e')).toHaveCount(0);
  await dialogo.getByRole('button', { name: 'Cancelar' }).click();

  const edicao = await abrirHoje(page);
  await expect(edicao.getByTestId('situacao-jira')).toContainText('Conectado');
  await edicao.getByTestId('ticket').click();
  const lista = page.locator('.sugestoes-ticket');
  await expect(lista.locator('mat-optgroup')).toHaveCount(1);
  const opcoes = lista.getByRole('option');
  await expect(opcoes).toHaveCount(3);
  // Em andamento primeiro, depois a fazer e concluídas (RN17).
  await expect(opcoes.nth(0)).toContainText('E2E-1');
  await expect(opcoes.nth(0)).toContainText('Em andamento');
  await expect(opcoes.nth(1)).toContainText('E2E-2');
  await expect(opcoes.nth(2)).toContainText('E2E-3');

  await edicao.getByTestId('ticket').fill('ajustar');
  await expect(opcoes).toHaveCount(1);
  await opcoes.first().click();
  await expect(edicao.getByTestId('ticket')).toHaveValue('E2E-1');
  await expect(edicao.getByLabel('Atividade')).toHaveValue(
    '[SR-1234- ABC] Ajustar relatório mensal',
  );
  await expect(edicao.getByLabel('Projeto/Sistema')).toContainText('ABC');
  await edicao.getByRole('button', { name: 'Salvar' }).click();
  await expect(edicao).toHaveCount(0);
  await page.locator('app-settings-dialog').getByRole('button', { name: 'Cancelar' }).click();

  // O ticket salvo vira Recente na próxima edição.
  const deNovo = await abrirHoje(page);
  await deNovo.getByTestId('ticket').fill('');
  await expect(page.locator('.sugestoes-ticket mat-optgroup[label="Recentes"]')).toContainText(
    'E2E-1',
  );
});

test('Jira: token vencido mostra o erro claro e a situação abre a ajuda sem fechar a edição (RF18, RF20, RN22, RN24)', async ({
  app,
}) => {
  const { page } = app;
  const dialogo = await abrirConfiguracoes(page);
  await preencherPadrao(dialogo);
  await configurarJira(dialogo, 'token-e2e-vencido');
  await dialogo.getByTestId('testar-conexao').click();
  await expect(dialogo.getByTestId('resultado-conexao')).toHaveText('Token inválido ou expirado');

  // "?" ao lado do token abre a ajuda por cima das Configurações.
  await dialogo.getByTestId('ajuda-token').click();
  const ajuda = page.locator('app-jira-token-help-dialog');
  await expect(ajuda.getByRole('heading', { name: 'Como criar o token do Jira' })).toBeVisible();
  await expect(ajuda.getByTestId('link-tokens')).toHaveText(
    'https://id.atlassian.com/manage-profile/security/api-tokens',
  );
  await ajuda.getByRole('button', { name: 'Abrir página de tokens' }).click();
  await ajuda.getByRole('button', { name: 'Fechar' }).click();
  await expect(ajuda).toHaveCount(0);

  await dialogo.getByRole('button', { name: 'Salvar', exact: true }).click();
  await expect(dialogo).toHaveCount(0);

  const edicao = await abrirHoje(page);
  await edicao.getByLabel('Atividade').fill('Reunião');
  const situacao = edicao.getByRole('button', { name: /Token inválido ou expirado/ });
  await expect(situacao).toBeVisible();
  await situacao.click();
  await expect(ajuda.getByRole('heading', { name: 'Como criar o token do Jira' })).toBeVisible();
  await ajuda.getByRole('button', { name: 'Fechar' }).click();
  await expect(edicao.getByLabel('Atividade')).toHaveValue('Reunião');

  // Sem sugestão, tudo continua livre para digitar e salvar (RN21).
  await edicao.getByTestId('ticket').fill('ABC-999');
  await edicao.getByRole('button', { name: 'Salvar' }).click();
  await expect(edicao).toHaveCount(0);
});
