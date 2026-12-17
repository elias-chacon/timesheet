import { Locator, Page } from '@playwright/test';

import { expect, test } from './app';
import {
  COL,
  celula,
  criarPrimeiraPlanilha,
  linhaDaData,
  primeiroDiaPendente,
  preencherColaborador,
} from './painel';

/** PNG 1×1 válido (assinatura conferida no Go). */
const PNG_1X1 = Buffer.from(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==',
  'base64',
);

async function abrirConfiguracoes(page: Page): Promise<Locator> {
  await page.getByRole('button', { name: 'Configurações' }).first().click();
  const dialogo = page.locator('app-settings-dialog');
  await expect(campos(dialogo).getByLabel('Título')).toHaveValue('Timesheet');
  return dialogo;
}

/** Campos do cabeçalho (a seção Rótulos repete os nomes Colaborador, Projeto e Perfil). */
function campos(dialogo: Locator): Locator {
  return dialogo.locator('#form-padrao');
}

async function incluirNaLista(raiz: Locator, nome: string): Promise<void> {
  const campo = raiz.getByTestId('novo-item');
  await campo.fill(nome);
  await campo.press('Enter');
  await expect(raiz.locator('ts-list-editor .nome').last()).toHaveValue(nome);
}

test('Padrão da planilha: cabeçalho, logo e Projetos/Sistemas valem para a nova planilha (RF11, RN05)', async ({
  app,
}) => {
  const { page } = app;
  const dialogo = await abrirConfiguracoes(page);

  await preencherColaborador(
    dialogo,
    'Beltrano da Silva',
    'Padrão da planilha',
    'beltrano@exemplo.test',
  );
  await campos(dialogo)
    .getByLabel(/^Projeto\W*$/)
    .fill('Projeto X');
  await campos(dialogo).getByLabel('Perfil').fill('Analista');
  await dialogo
    .getByTestId('arquivo-logo')
    .setInputFiles({ name: 'logo.png', mimeType: 'image/png', buffer: PNG_1X1 });
  await expect(dialogo.getByTestId('previa-cabecalho').locator('img')).toBeVisible();
  await expect(dialogo.getByTestId('previa-cabecalho')).toContainText('Beltrano da Silva');
  await incluirNaLista(dialogo, 'ABC');
  await incluirNaLista(dialogo, 'XYZ');
  await dialogo.getByRole('button', { name: 'Salvar', exact: true }).click();

  await expect(dialogo).toHaveCount(0);
  await expect(page.getByText('Padrão salvo')).toBeVisible();

  await criarPrimeiraPlanilha(page);
  const cabecalho = page.locator('app-period-header');
  await expect(cabecalho).toContainText('Beltrano da Silva');
  await expect(cabecalho).toContainText('Analista');
  await expect(cabecalho.locator('img')).toBeVisible();

  const data = await primeiroDiaPendente(page);
  await celula(linhaDaData(page, data), COL.projeto).click();
  await page.locator('ts-inline-edit-cell mat-select').click();
  await expect(page.getByRole('option', { name: 'XYZ', exact: true })).toBeVisible();
  await page.getByRole('option', { name: 'XYZ', exact: true }).click();
  await expect(celula(linhaDaData(page, data), COL.projeto)).toContainText('XYZ');

  // Reabre com o que foi gravado.
  const deNovo = await abrirConfiguracoes(page);
  await deNovo.getByRole('tab', { name: 'Colaborador' }).click();
  const colaborador = deNovo.locator('#form-colaborador');
  await expect(colaborador.getByLabel('Nome do colaborador')).toHaveValue('Beltrano da Silva');
  await expect(colaborador.getByLabel('E-mail do colaborador')).toHaveValue(
    'beltrano@exemplo.test',
  );
  await expect(deNovo.locator('ts-list-editor .nome')).toHaveCount(2);
});

test('Padrão recusado: campo obrigatório na tela e jornada inválida pelo Go', async ({ app }) => {
  const { page } = app;
  const dialogo = await abrirConfiguracoes(page);
  const salvar = dialogo.getByRole('button', { name: 'Salvar', exact: true });

  await salvar.click();
  await expect(page.getByTestId('toast').last()).toContainText('Corrija os campos destacados');

  // Aba Colaborador visitada com o nome vazio: o Salvar volta para ela; e-mail inválido,
  // recusa do Go no campo (RF33).
  await campos(dialogo)
    .getByLabel(/^Projeto\W*$/)
    .fill('P');
  await campos(dialogo).getByLabel('Perfil').fill('Dev');
  await dialogo.getByRole('tab', { name: 'Colaborador' }).click();
  const colaborador = dialogo.locator('#form-colaborador');
  await expect(colaborador.getByLabel('Nome do colaborador')).toBeVisible();
  await dialogo.getByRole('tab', { name: 'Padrão da planilha' }).click();
  await salvar.click();
  await expect(page.getByTestId('toast').last()).toContainText('Preencha o nome do colaborador');
  await expect(colaborador.getByLabel('Nome do colaborador')).toBeVisible();
  await colaborador.getByLabel('Nome do colaborador').fill('Fulano');
  await colaborador.getByLabel('E-mail do colaborador').fill('fulano@');
  await salvar.click();
  await expect(colaborador.locator('mat-error')).toContainText('e-mail');
  await colaborador.getByLabel('E-mail do colaborador').fill('');
  await dialogo.getByRole('tab', { name: 'Padrão da planilha' }).click();
  await campos(dialogo)
    .getByLabel(/^Projeto\W*$/)
    .fill('P');
  await campos(dialogo).getByLabel('Perfil').fill('Dev');
  await campos(dialogo).getByLabel('Jornada diária').fill('25:00');
  await salvar.click();
  await expect(page.getByTestId('toast').last()).toContainText('jornada inválida');
  await expect(dialogo).toBeVisible();
});

test('tela de edição do dia cadastra, renomeia e remove Projetos/Sistemas', async ({ app }) => {
  const { page } = app;
  await criarPrimeiraPlanilha(page);
  const data = await primeiroDiaPendente(page);

  await celula(linhaDaData(page, data), COL.data).dblclick();
  const edicao = page.locator('app-entry-dialog');
  await edicao.getByTestId('editar-projetos').click();
  let projetos = page.locator('app-projetos-dialog');
  await expect(projetos.getByText('Nenhum Projeto/Sistema cadastrado.')).toBeVisible();
  await incluirNaLista(projetos, 'ABC');
  await incluirNaLista(projetos, 'XYZ');
  await projetos.getByRole('button', { name: 'Salvar lista' }).click();
  await expect(projetos).toHaveCount(0);

  await edicao.getByLabel('Projeto/Sistema').click();
  await page.getByRole('option', { name: 'ABC', exact: true }).click();
  await edicao.getByLabel('Ticket').fill('PROJ-1');
  await edicao.getByRole('button', { name: 'Salvar', exact: true }).click();
  await expect(celula(linhaDaData(page, data), COL.projeto)).toContainText('ABC');

  // Renomeia ABC e remove XYZ: a linha gravada mantém o nome antigo.
  await celula(linhaDaData(page, data), COL.data).dblclick();
  await edicao.getByTestId('editar-projetos').click();
  projetos = page.locator('app-projetos-dialog');
  const primeiro = projetos.locator('ts-list-editor .nome').first();
  await primeiro.fill('ABD');
  await primeiro.press('Enter');
  await projetos.getByRole('button', { name: 'Remover XYZ' }).click();
  await projetos.getByRole('button', { name: 'Salvar lista' }).click();
  await expect(projetos).toHaveCount(0);

  await edicao.getByLabel('Projeto/Sistema').click();
  await expect(page.getByRole('option', { name: 'ABD', exact: true })).toBeVisible();
  await expect(page.getByRole('option', { name: 'ABC', exact: true })).toBeVisible(); // valor da linha continua escolhível
  await expect(page.getByRole('option', { name: 'XYZ', exact: true })).toHaveCount(0);
  await page.keyboard.press('Escape');
  await edicao.getByRole('button', { name: 'Cancelar' }).click();
  await expect(celula(linhaDaData(page, data), COL.projeto)).toContainText('ABC');
});

/** Soma das diferenças de R, G e B entre duas cores #RRGGBB (texto inválido = infinito). */
function distanciaDe(esperada: string, obtida: string): number {
  if (!/^#[0-9A-F]{6}$/.test(obtida)) {
    return Infinity;
  }
  const canal = (cor: string, i: number) => parseInt(cor.slice(1 + 2 * i, 3 + 2 * i), 16);
  return [0, 1, 2].reduce((soma, i) => soma + Math.abs(canal(esperada, i) - canal(obtida, i)), 0);
}

/** Cola uma imagem gerada no canvas, como o Ctrl+V de um print ou de um navegador. */
async function colarImagem(
  page: Page,
  largura: number,
  altura: number,
  tipo: string,
): Promise<void> {
  await page.evaluate(
    async ({ largura, altura, tipo }) => {
      const canvas = document.createElement('canvas');
      canvas.width = largura;
      canvas.height = altura;
      const ctx = canvas.getContext('2d')!;
      ctx.fillStyle = '#F58220';
      ctx.fillRect(0, 0, largura, altura);
      const blob = await new Promise<Blob>((r) => canvas.toBlob((b) => r(b!), tipo));
      const dados = new DataTransfer();
      dados.setData('text/html', '<img src="logo">');
      dados.items.add(new File([blob], 'colada', { type: blob.type }));
      document.dispatchEvent(
        new ClipboardEvent('paste', { clipboardData: dados, bubbles: true, cancelable: true }),
      );
    },
    { largura, altura, tipo },
  );
}

test('logo colada com Ctrl+V, célula do tamanho da logo e cor de fundo na planilha', async ({
  app,
}) => {
  const { page } = app;
  const dialogo = await abrirConfiguracoes(page);
  const celulaLogo = dialogo.getByTestId('previa-logo');
  const imagem = celulaLogo.locator('img');

  // PNG 200×100: a célula cresce até a logo.
  await colarImagem(page, 200, 100, 'image/png');
  await expect(imagem).toHaveAttribute('src', /^data:image\/png;base64,/);
  await expect.poll(async () => (await imagem.boundingBox())?.width).toBe(200);
  expect((await celulaLogo.boundingBox())!.width).toBeGreaterThanOrEqual(200);
  expect((await celulaLogo.boundingBox())!.height).toBeGreaterThanOrEqual(100);

  // WebP grande: vira PNG e a exibição fica em até 300×150, proporcional.
  await colarImagem(page, 900, 300, 'image/webp');
  await expect.poll(async () => (await imagem.boundingBox())?.width).toBe(300);
  await expect(imagem).toHaveAttribute('src', /^data:image\/png;base64,/);
  expect(Math.round((await imagem.boundingBox())!.height)).toBe(100);

  // Texto colado num campo continua sendo texto.
  await preencherColaborador(dialogo, 'Fulano');
  await campos(dialogo)
    .getByLabel(/^Projeto\W*$/)
    .fill('P');
  await campos(dialogo).getByLabel('Perfil').fill('Dev');

  // Fundo: cor do canto da logo colada (laranja), amostra clicada e cor digitada.
  // A última logo colada é WebP (com perda): o canto fica perto do laranja #F58220.
  await dialogo.getByRole('button', { name: 'Cor do canto da logo' }).click();
  await expect
    .poll(async () =>
      distanciaDe('#F58220', await dialogo.getByTestId('logo-fundo-valor').innerText()),
    )
    .toBeLessThanOrEqual(6);
  await dialogo.getByRole('button', { name: 'Navy #0B1641' }).click();
  await expect(dialogo.getByRole('button', { name: 'Navy #0B1641' })).toHaveAttribute(
    'aria-pressed',
    'true',
  );
  await expect(celulaLogo).toHaveCSS('background-color', 'rgb(11, 22, 65)');
  const hex = dialogo.getByTestId('logo-fundo');
  await hex.fill('0068cc');
  await hex.press('Enter');
  await expect(hex).toHaveValue('#0068CC');
  await expect(dialogo).toBeVisible(); // Enter no campo da cor não envia o formulário
  await expect(dialogo.getByTestId('logo-fundo-valor')).toHaveText('#0068CC');
  await expect(celulaLogo).toHaveCSS('background-color', 'rgb(0, 104, 204)');
  await dialogo.getByRole('button', { name: 'Salvar', exact: true }).click();
  await expect(dialogo).toHaveCount(0);

  await criarPrimeiraPlanilha(page);
  await expect(page.locator('app-period-header img')).toHaveCSS(
    'background-color',
    'rgb(0, 104, 204)',
  );

  const deNovo = await abrirConfiguracoes(page);
  await expect(deNovo.getByTestId('logo-fundo-valor')).toHaveText('#0068CC');
  await deNovo.getByRole('button', { name: 'Sem cor' }).click();
  await expect(deNovo.getByTestId('logo-fundo-valor')).toHaveText('Sem cor');
});

test('barra da tabela: combobox, botões e título não se sobrepõem, nem na largura mínima', async ({
  app,
}) => {
  const { page } = app;
  await criarPrimeiraPlanilha(page);
  const combo = await page.locator('app-period-select mat-select').boundingBox();
  const botao = await page.getByRole('button', { name: 'Exportar xlsx' }).boundingBox();
  expect(combo!.x + combo!.width).toBeLessThanOrEqual(botao!.x);

  for (const largura of [1366, 1024]) {
    await page.setViewportSize({ width: largura, height: 700 });
    const itens = [
      page.getByTestId('titulo-planilha'),
      page.locator('app-period-select mat-select'),
      page.locator('app-client-select mat-select'),
      ...['Exportar xlsx', 'Nova planilha', 'Configurações'].map((nome) =>
        page.locator('ts-data-table').getByRole('button', { name: nome }),
      ),
    ];
    const caixas = await Promise.all(itens.map(async (item) => (await item.boundingBox())!));
    for (let i = 0; i < caixas.length; i++) {
      for (let j = i + 1; j < caixas.length; j++) {
        const [a, b] = [caixas[i], caixas[j]];
        const sobrepoe =
          a.x < b.x + b.width &&
          b.x < a.x + a.width &&
          a.y < b.y + b.height &&
          b.y < a.y + a.height;
        expect(sobrepoe, `itens ${i} e ${j} em ${largura} px`).toBe(false);
      }
    }
  }
});

test('Configurações em janela baixa: um scroll só, o do conteúdo', async ({ app }) => {
  const { page } = app;
  // Janela baixa como a do relato (≈ 630 px de altura) e mais baixa ainda, pelo
  // DevTools do WebView2.
  const cdp = await page.context().newCDPSession(page);
  const janela = (height: number) =>
    cdp.send('Emulation.setDeviceMetricsOverride', {
      width: 900,
      height,
      deviceScaleFactor: 1,
      mobile: false,
    });
  try {
    await janela(630);
    const dialogo = await abrirConfiguracoes(page);
    for (const altura of [630, 480]) {
      await janela(altura);
      for (const aba of ['Jira', 'Feriados', 'Notificações', 'Padrão da planilha']) {
        await dialogo.getByRole('tab', { name: aba }).click();
        // Quem rola: elementos com overflow auto/scroll e conteúdo maior que a caixa.
        const rolam = await dialogo.evaluate((el) => {
          const superficie = el.closest('.mat-mdc-dialog-surface')!;
          return [superficie, ...superficie.querySelectorAll('*')]
            .filter((n) => {
              const oy = getComputedStyle(n).overflowY;
              // Abas guardadas (preserveContent) ficam fora da tela, invisíveis.
              const visivel = n.checkVisibility({ visibilityProperty: true });
              return (
                visivel && (oy === 'auto' || oy === 'scroll') && n.scrollHeight > n.clientHeight + 1
              );
            })
            .map((n) => n.tagName.toLowerCase());
        });
        expect(rolam, `aba ${aba} com ${altura} px`).toEqual(['mat-dialog-content']);
        if (aba === 'Jira' && altura === 630 && process.env.CAPTURA) {
          await page.screenshot({ path: process.env.CAPTURA });
        }
      }
      await expect(dialogo.getByRole('button', { name: 'Salvar', exact: true })).toBeInViewport();
    }
  } finally {
    await cdp.send('Emulation.clearDeviceMetricsOverride');
  }
});
