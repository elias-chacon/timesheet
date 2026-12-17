import { TestBed } from '@angular/core/testing';
import { MatDialog } from '@angular/material/dialog';
import { of } from 'rxjs';

import { TimesheetApi, envioFechado } from '../../core/timesheet-api';
import {
  analiseImportacao,
  apiFalsa,
  clientes,
  linha,
  painel,
  planilhaOutubro,
} from '../../testing/painel-fixture';
import { ClientesDialogComponent } from '../clientes/clientes-dialog';
import { ImportDialogComponent } from '../importacao/import-dialog';
import { DashboardPage, avisoDoPadrao } from './dashboard-page';

const esperar = (ms: number) => new Promise((r) => setTimeout(r, ms));

/** Espera o modal "Exportar xlsx" (RF27), marca o ano se pedido e confirma. */
async function confirmarExportacao(ano = false): Promise<void> {
  await vi.waitFor(() =>
    expect(document.querySelector('app-export-dialog mat-checkbox')).not.toBeNull(),
  );
  const modal = document.querySelector<HTMLElement>('app-export-dialog')!;
  if (ano) {
    modal.querySelector<HTMLInputElement>('mat-checkbox input')!.click();
    await esperar(0);
  }
  Array.from(modal.querySelectorAll('button'))
    .find((b) => b.textContent?.trim() === 'Exportar')!
    .click();
}

async function montar(api = apiFalsa()) {
  TestBed.configureTestingModule({
    imports: [DashboardPage],
    providers: [{ provide: TimesheetApi, useValue: api }],
  });
  const fixture = TestBed.createComponent(DashboardPage);
  await fixture.whenStable();
  fixture.detectChanges();
  return { fixture, api, el: fixture.nativeElement as HTMLElement };
}

describe('DashboardPage', () => {
  it('mostra título, selo de pendências, indicadores e linhas da planilha mais recente', async () => {
    const { el, api } = await montar();

    expect(api.painel).toHaveBeenCalledWith(1);
    expect(el.querySelector('[data-testid="titulo-planilha"]')?.textContent).toContain(
      '16-10-2026 a 15-11-2026',
    );
    expect(el.textContent).toContain('1 pendência');
    expect(el.textContent).toContain('Horas lançadas');
    expect(el.textContent).toContain('de 16:00');
    expect(el.querySelectorAll('tr.mat-mdc-row').length).toBe(4);
    expect(el.textContent).toContain('16/10/2026');
    expect(el.textContent).toContain('PROJ-7');
    expect(el.textContent).toContain('Feriado');
    expect(el.textContent).toContain('Fim de semana');
    expect(el.textContent).toContain('Sem lançamento');
    expect(el.querySelector('tr.ts-row-muted')).not.toBeNull();
    expect(el.querySelector('tr.ts-row-marked')).not.toBeNull();
  });

  it('troca de cliente pelo combobox e recarrega as planilhas dele (RF21)', async () => {
    const api = apiFalsa();
    api.clientes.mockResolvedValue(
      clientes([
        { id: 1, nome: 'ABC', planilhas: 2 },
        { id: 2, nome: 'XYZ', planilhas: 0 },
      ]),
    );
    api.selecionarCliente.mockImplementation(async (id: number) => ({
      ...clientes([
        { id: 1, nome: 'ABC', planilhas: 2 },
        { id: 2, nome: 'XYZ', planilhas: 0 },
      ]),
      selecionado: id,
    }));
    const { fixture, el } = await montar(api);
    expect(el.querySelector('app-client-select')?.textContent).toContain('ABC');

    api.planilhas.mockResolvedValue([]);
    (
      fixture.componentInstance as unknown as { selecionarCliente(id: number): void }
    ).selecionarCliente(2);
    await vi.waitFor(() => expect(api.selecionarCliente).toHaveBeenCalledWith(2));
    await fixture.whenStable();
    fixture.detectChanges();
    expect(el.textContent).toContain('Nenhuma planilha ainda');
    expect(el.querySelector('ts-empty-state app-client-select')?.textContent).toContain('XYZ');
  });

  it('com um cliente só, o estado vazio oferece o botão Clientes', async () => {
    const api = apiFalsa([]);
    const { el } = await montar(api);
    const dialog = TestBed.inject(MatDialog);
    const abrir = vi.spyOn(dialog, 'open').mockReturnValue({} as never);
    [...el.querySelectorAll('ts-empty-state button')]
      .find((b) => b.textContent?.trim() === 'Clientes')!
      .dispatchEvent(new Event('click'));
    expect(abrir).toHaveBeenCalledWith(ClientesDialogComponent, expect.anything());
  });

  it('mostra estado vazio sem planilhas e cria a primeira', async () => {
    const api = apiFalsa([]);
    const { fixture, el } = await montar(api);
    expect(el.textContent).toContain('Nenhuma planilha ainda');

    api.planilhas.mockResolvedValue([
      { id: 2, titulo: '16-11-2026 a 15-12-2026', inicio: '', fim: '' },
    ]);
    (el.querySelector('ts-empty-state button') as HTMLButtonElement).click();
    await fixture.whenStable();
    fixture.detectChanges();

    expect(api.novaPlanilha).toHaveBeenCalled();
    expect(api.painel).toHaveBeenCalledWith(2);
    expect(el.textContent).not.toContain('Nenhuma planilha ainda');
  });

  it('edita o ticket inline e grava a linha', async () => {
    const api = apiFalsa();
    api.salvarLinha.mockResolvedValue(
      painel({ linhas: [linha({ id: 4, data: '2026-10-20', ticket: 'PROJ-9', horas: '08:00' })] }),
    );
    const { fixture, el } = await montar(api);

    const celulaTicket = el
      .querySelectorAll('tr.mat-mdc-row')[3]
      .querySelectorAll('td')[4] as HTMLElement;
    celulaTicket.click();
    await esperar(300);
    fixture.detectChanges();

    const campo = el.querySelector('ts-inline-edit-cell input') as HTMLInputElement;
    expect(campo).not.toBeNull();
    campo.value = ' PROJ-9 ';
    campo.dispatchEvent(new Event('input'));
    campo.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter' }));
    await fixture.whenStable();
    fixture.detectChanges();

    expect(api.salvarLinha).toHaveBeenCalledWith(
      expect.objectContaining({ id: 4, ticket: ' PROJ-9 ' }),
    );
    expect(el.textContent).toContain('PROJ-9');
    expect(el.querySelector('ts-inline-edit-cell')).toBeNull();
  });

  it('mostra o erro do backend sem perder a tela', async () => {
    const api = apiFalsa();
    api.salvarLinha.mockRejectedValue(new Error('ajuste inválido'));
    const { fixture, el } = await montar(api);

    const celula = el
      .querySelectorAll('tr.mat-mdc-row')[3]
      .querySelectorAll('td')[5] as HTMLElement;
    celula.click();
    await esperar(300);
    fixture.detectChanges();
    const campo = el.querySelector('ts-inline-edit-cell input') as HTMLInputElement;
    campo.value = 'x';
    campo.dispatchEvent(new Event('input'));
    (el.querySelector('ts-inline-edit-cell button.ok') as HTMLButtonElement).click();
    await fixture.whenStable();
    await esperar(0);

    expect(document.body.textContent).toContain('ajuste inválido');
    expect(el.querySelectorAll('tr.mat-mdc-row').length).toBe(4);
  });

  it('troca de período pelo combobox', async () => {
    const { fixture, api } = await montar();
    const pagina = fixture.componentInstance as unknown as { selecionar(id: number): void };
    pagina.selecionar(2);
    await fixture.whenStable();
    expect(api.painel).toHaveBeenLastCalledWith(2);
  });

  it('exporta o período selecionado e mostra o arquivo na pasta', async () => {
    const { fixture, api, el } = await montar();
    const botao = Array.from(el.querySelectorAll('button')).find((b) =>
      b.textContent?.includes('Exportar xlsx'),
    )!;
    botao.click();
    await fixture.whenStable();
    await confirmarExportacao();
    await vi.waitFor(() => expect(api.exportarPlanilha).toHaveBeenCalledWith(1, false, 0));
    await esperar(0);
    expect(api.opcaoExportacao).toHaveBeenCalledWith(1);
    expect(document.body.textContent).toContain(
      'Planilha exportada: timesheet-2026-10-16-ate-11-15-fulano-de-tal-PC-01.xlsx',
    );
    const mostrar = Array.from(document.querySelectorAll('button')).find((b) =>
      b.textContent?.includes('Mostrar na pasta'),
    )!;
    mostrar.click();
    await esperar(0);
    expect(api.mostrarNaPasta).toHaveBeenCalledWith(
      'C:/Docs/timesheet-2026-10-16-ate-11-15-fulano-de-tal-PC-01.xlsx',
    );
  });

  it('não avisa quando a exportação é cancelada e mostra o erro do Go', async () => {
    const api = apiFalsa();
    api.exportarPlanilha.mockResolvedValueOnce({ cancelado: true, caminho: '', arquivo: '' });
    const { fixture } = await montar(api);
    const pagina = fixture.componentInstance as unknown as {
      exportar(): Promise<void>;
      exportando(): boolean;
    };

    let exportando = pagina.exportar();
    await confirmarExportacao();
    await exportando;
    expect(document.body.textContent).not.toContain('Planilha exportada');
    expect(pagina.exportando()).toBe(false);

    api.exportarPlanilha.mockRejectedValueOnce(
      new Error('o arquivo está aberto em outro programa'),
    );
    exportando = pagina.exportar();
    await confirmarExportacao();
    await exportando;
    await esperar(0);
    expect(document.body.textContent).toContain('o arquivo está aberto em outro programa');
    expect(pagina.exportando()).toBe(false);
  });

  it('modal de exportação mostra as abas do ano e envia a escolha (RF27, RN36)', async () => {
    const api = apiFalsa();
    api.opcaoExportacao.mockResolvedValueOnce({
      exportarAno: true,
      abas: ['16-10-2026 a 15-11-2026', '16-09-2026 a 15-10-2026'],
      envio: envioFechado(),
    });
    const { fixture } = await montar(api);
    const pagina = fixture.componentInstance as unknown as { exportar(): Promise<void> };
    const modal = () => document.querySelector('app-export-dialog');

    // Escolha gravada marcada: lista das abas, a aberta primeiro.
    let exportando = pagina.exportar();
    await vi.waitFor(() => expect(modal()?.querySelectorAll('li').length).toBe(2));
    const itens = Array.from(modal()!.querySelectorAll('li')).map((li) => li.textContent?.trim());
    expect(itens).toEqual(['16-10-2026 a 15-11-2026', '16-09-2026 a 15-10-2026']);
    expect(modal()?.textContent).toContain('2 abas');
    await confirmarExportacao();
    await exportando;
    expect(api.exportarPlanilha).toHaveBeenLastCalledWith(1, true, 0);
    await vi.waitFor(() => expect(modal()).toBeNull());

    // Desmarcada (padrão do fixture): marcar envia true.
    exportando = pagina.exportar();
    await vi.waitFor(() =>
      expect(modal()?.textContent).toContain('Só a aba 16-10-2026 a 15-11-2026'),
    );
    await confirmarExportacao(true);
    await exportando;
    expect(api.exportarPlanilha).toHaveBeenLastCalledWith(1, true, 0);
    await vi.waitFor(() => expect(modal()).toBeNull());

    // Cancelar não exporta.
    api.exportarPlanilha.mockClear();
    exportando = pagina.exportar();
    await vi.waitFor(() => expect(modal()?.querySelector('mat-checkbox')).not.toBeNull());
    Array.from(modal()!.querySelectorAll<HTMLElement>('button'))
      .find((b) => b.textContent?.trim() === 'Cancelar')!
      .click();
    await exportando;
    expect(api.exportarPlanilha).not.toHaveBeenCalled();
  });

  it('período encerrado: seção Enviar por e-mail com o principal escolhido; envia e avisa (RF36, RF37)', async () => {
    const api = apiFalsa();
    const envio = {
      encerrado: true,
      modo: 'smtp',
      motivo: '',
      destinatarios: [
        { id: 7, nome: 'Ana', email: 'ana@exemplo.test', principal: true },
        { id: 8, nome: 'Bia', email: 'bia@exemplo.test', principal: false },
      ],
    };
    api.opcaoExportacao.mockResolvedValue({
      exportarAno: false,
      abas: ['16-10-2026 a 15-11-2026'],
      envio,
    });
    api.exportarPlanilha.mockResolvedValueOnce({
      cancelado: false,
      caminho: 'C:/Docs/ts.xlsx',
      arquivo: 'ts.xlsx',
      envio: { para: 'ana@exemplo.test', enviado: true, aberto: false, erro: '' },
    });
    const { fixture } = await montar(api);
    const pagina = fixture.componentInstance as unknown as { exportar(): Promise<void> };
    const modal = () => document.querySelector<HTMLElement>('app-export-dialog')!;
    const botao = (rotulo: string) =>
      Array.from(modal().querySelectorAll('button')).find((b) => b.textContent?.trim() === rotulo);

    let exportando = pagina.exportar();
    await vi.waitFor(() =>
      expect(modal()?.querySelector('[data-testid="secao-envio"]')).not.toBeNull(),
    );
    expect(modal().textContent).toContain('Enviar para');
    expect(modal().querySelector('[data-testid="destinatario-envio"]')?.textContent).toContain(
      '★ Ana <ana@exemplo.test>',
    );
    modal().querySelector<HTMLInputElement>('[data-testid="enviar-email"] input')!.click();
    await vi.waitFor(() => expect(botao('Exportar e enviar')).toBeDefined());
    botao('Exportar e enviar')!.click();
    await exportando;
    expect(api.exportarPlanilha).toHaveBeenLastCalledWith(1, false, 7);
    await vi.waitFor(() =>
      expect(document.body.textContent).toContain('Exportado e enviado para ana@exemplo.test'),
    );

    // Falha do e-mail: o xlsx ficou, o aviso diz o motivo.
    api.exportarPlanilha.mockResolvedValueOnce({
      cancelado: false,
      caminho: 'C:/Docs/ts.xlsx',
      arquivo: 'ts.xlsx',
      envio: {
        para: 'ana@exemplo.test',
        enviado: false,
        aberto: false,
        erro: 'Servidor SMTP sem resposta',
      },
    });
    exportando = pagina.exportar();
    await vi.waitFor(() =>
      expect(modal()?.querySelector('[data-testid="secao-envio"]')).not.toBeNull(),
    );
    modal().querySelector<HTMLInputElement>('[data-testid="enviar-email"] input')!.click();
    await vi.waitFor(() => expect(botao('Exportar e enviar')).toBeDefined());
    botao('Exportar e enviar')!.click();
    await exportando;
    await vi.waitFor(() =>
      expect(document.body.textContent).toContain(
        'Exportado; o e-mail não foi enviado: Servidor SMTP sem resposta',
      ),
    );

    // Sem marcar o checkbox, só exporta.
    exportando = pagina.exportar();
    await confirmarExportacao();
    await exportando;
    expect(api.exportarPlanilha).toHaveBeenLastCalledWith(1, false, 0);
  });

  it('cliente de e-mail: abre o e-mail e Marcar como enviada grava (RN50, P45); motivo desabilita', async () => {
    const api = apiFalsa();
    api.opcaoExportacao.mockResolvedValueOnce({
      exportarAno: false,
      abas: ['16-10-2026 a 15-11-2026'],
      envio: {
        encerrado: true,
        modo: 'cliente',
        motivo: '',
        destinatarios: [{ id: 7, nome: 'Ana', email: 'ana@exemplo.test', principal: false }],
      },
    });
    api.exportarPlanilha.mockResolvedValueOnce({
      cancelado: false,
      caminho: 'C:/Docs/ts.xlsx',
      arquivo: 'ts.xlsx',
      envio: { para: 'ana@exemplo.test', enviado: false, aberto: true, erro: '' },
    });
    const { fixture } = await montar(api);
    const pagina = fixture.componentInstance as unknown as { exportar(): Promise<void> };
    const modal = () => document.querySelector<HTMLElement>('app-export-dialog')!;
    let exportando = pagina.exportar();
    await vi.waitFor(() => expect(modal()?.textContent).toContain('Abrir e-mail para'));
    modal().querySelector<HTMLInputElement>('[data-testid="enviar-email"] input')!.click();
    await vi.waitFor(() => expect(modal().textContent).toContain('Exportar e abrir e-mail'));
    Array.from(modal().querySelectorAll('button'))
      .find((b) => b.textContent?.trim() === 'Exportar e abrir e-mail')!
      .click();
    await exportando;
    expect(api.exportarPlanilha).toHaveBeenLastCalledWith(1, false, 7);
    await vi.waitFor(() =>
      expect(document.body.textContent).toContain('E-mail aberto no seu programa de e-mail'),
    );
    Array.from(document.querySelectorAll('button'))
      .find((b) => b.textContent?.includes('Marcar como enviada'))!
      .click();
    await vi.waitFor(() => expect(api.marcarEnviada).toHaveBeenCalledWith(1, 'ana@exemplo.test'));
    await vi.waitFor(() =>
      expect(document.body.textContent).toContain('Marcada como enviada para ana@exemplo.test'),
    );

    // Faltando algo: checkbox desabilitado com o motivo.
    api.opcaoExportacao.mockResolvedValueOnce({
      exportarAno: false,
      abas: ['16-10-2026 a 15-11-2026'],
      envio: {
        encerrado: true,
        modo: 'cliente',
        motivo: 'Este cliente não tem destinatário',
        destinatarios: [],
      },
    });
    exportando = pagina.exportar();
    await vi.waitFor(() =>
      expect(modal()?.querySelector('[data-testid="motivo-envio"]')?.textContent).toContain(
        'Este cliente não tem destinatário',
      ),
    );
    expect(
      modal().querySelector<HTMLInputElement>('[data-testid="enviar-email"] input')!.disabled,
    ).toBe(true);
    api.marcarEnviada.mockRejectedValueOnce(new Error('falhou'));
    Array.from(modal().querySelectorAll('button'))
      .find((b) => b.textContent?.trim() === 'Cancelar')!
      .click();
    await exportando;
  });

  it('planilha enviada mostra ✅ no título e no combobox; Só marcar como enviada grava e recarrega (RF38, P45)', async () => {
    const api = apiFalsa();
    const enviada = {
      ...planilhaOutubro,
      enviadaPara: 'ana@exemplo.test',
      enviadaEm: '16/12/2026 09:10',
    };
    api.opcaoExportacao.mockResolvedValueOnce({
      exportarAno: false,
      abas: ['16-10-2026 a 15-11-2026'],
      envio: {
        encerrado: true,
        modo: 'cliente',
        motivo: 'Este cliente não tem modelo de e-mail',
        destinatarios: [{ id: 7, nome: 'Ana', email: 'ana@exemplo.test', principal: true }],
      },
    });
    const { fixture, el } = await montar(api);
    expect(el.querySelector('[data-testid="enviada"]')).toBeNull();
    const pagina = fixture.componentInstance as unknown as { exportar(): Promise<void> };
    const modal = () => document.querySelector<HTMLElement>('app-export-dialog')!;

    // Sem modelo não envia, mas dá para marcar o que foi enviado por fora.
    const exportando = pagina.exportar();
    await vi.waitFor(() =>
      expect(modal()?.querySelector('[data-testid="so-marcar"]')).not.toBeNull(),
    );
    api.planilhas.mockResolvedValue([enviada]);
    api.painel.mockResolvedValue(painel({ planilha: enviada }));
    modal().querySelector<HTMLButtonElement>('[data-testid="so-marcar"]')!.click();
    await exportando;
    expect(api.marcarEnviada).toHaveBeenCalledWith(1, 'ana@exemplo.test');
    expect(api.exportarPlanilha).not.toHaveBeenCalled();
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(el.querySelector('[data-testid="enviada"]')?.getAttribute('title')).toBe(
        'enviado para ana@exemplo.test em 16/12/2026 09:10',
      );
    });
    expect(el.querySelector('app-period-select [data-testid="enviada"]')).not.toBeNull();
  });

  it('Aplicar feriados e férias só aparece em período atual ou futuro e mostra o resumo (RF26, RN42)', async () => {
    vi.useFakeTimers({ toFake: ['Date'], now: new Date(2026, 9, 20, 9, 0) });
    try {
      const api = apiFalsa();
      api.aplicarFeriados.mockResolvedValueOnce({
        preenchidos: 2,
        limpos: 0,
        naoAlterados: ['02/11/2026'],
      });
      const { fixture, el } = await montar(api);
      const botao = () => el.querySelector<HTMLButtonElement>('[data-testid="aplicar-feriados"]');
      expect(botao()).not.toBeNull(); // 16-10 a 15-11-2026, hoje 20/10/2026
      botao()!.click();
      await vi.waitFor(() =>
        expect(document.body.textContent).toContain(
          '2 dias preenchidos; 1 dia com lançamento não alterado (02/11/2026)',
        ),
      );
      expect(api.painel).toHaveBeenCalledTimes(2); // painel recarregado

      vi.setSystemTime(new Date(2026, 11, 16, 9, 0)); // o período virou passado
      api.painel.mockResolvedValueOnce({ ...(await api.painel(1)) });
      const pagina = fixture.componentInstance as unknown as {
        store: { recarregarPainel(): Promise<void> };
      };
      await pagina.store.recarregarPainel();
      fixture.detectChanges();
      expect(botao()).toBeNull();
    } finally {
      vi.useRealTimers();
    }
  });

  it('aviso do padrão diz se a planilha em aberto recebeu o cabeçalho (RN05)', () => {
    expect(avisoDoPadrao(0)).toBe('Padrão salvo');
    expect(avisoDoPadrao(1)).toBe('Padrão salvo e aplicado à planilha em aberto');
    expect(avisoDoPadrao(2)).toBe('Padrão salvo e aplicado às 2 planilhas em aberto');
  });

  it('clique no lembrete abre a tela de edição de hoje com o aviso do Go (RF14, RN14)', async () => {
    const api = apiFalsa();
    const { fixture } = await montar(api);
    expect(api.aoPedido).toHaveBeenCalled();
    const aoPedir = api.aoPedido.mock.calls[0][0] as (pedido: string) => void;
    const aoClicar = () => aoPedir('abrir-dia');
    api.abrirHoje.mockResolvedValueOnce({
      planilha: {
        id: 1,
        titulo: '16-10-2026 a 15-11-2026',
        inicio: '2026-10-16',
        fim: '2026-11-15',
      },
      linhaId: 4,
      criada: true,
      aviso: 'Dia já tem 1 lançamento(s). Use Dividir dia para incluir outra task',
    });
    aoClicar();
    await vi.waitFor(() => expect(document.querySelector('app-entry-dialog')).not.toBeNull());
    fixture.detectChanges();
    expect(api.planilhas).toHaveBeenCalledTimes(2); // planilha criada: combobox recarregado
    expect(document.body.textContent).toContain('Dia já tem 1 lançamento(s)');
    expect(document.querySelector('app-entry-dialog')?.textContent).toContain('20/10/2026');

    api.abrirHoje.mockRejectedValueOnce(new Error('banco fechado'));
    await (fixture.componentInstance as unknown as { abrirHoje(): Promise<void> }).abrirHoje();
    await esperar(0);
    expect(document.body.textContent).toContain('banco fechado');
  });

  it('busca da feriadosapi em segundo plano recarrega o painel e avisa (RN35)', async () => {
    const api = apiFalsa();
    await montar(api);
    const aoCarregar = api.aoCarregarFeriados.mock.calls[0][0] as (r: unknown) => void;
    const recargas = api.painel.mock.calls.length;
    aoCarregar({ preenchidos: 2, limpos: 0, naoAlterados: [] });
    await vi.waitFor(() =>
      expect(document.body.textContent).toContain('Feriados da API: 2 dias preenchidos'),
    );
    expect(api.painel.mock.calls.length).toBeGreaterThan(recargas);
  });

  it('menu da bandeja: Configurações de notificação e Exportar xlsx do último período fechado (RF16)', async () => {
    const api = apiFalsa();
    const { fixture } = await montar(api);
    const aoPedir = api.aoPedido.mock.calls[0][0] as (pedido: string) => void;

    aoPedir('configuracoes:notificacoes');
    await vi.waitFor(() => expect(document.querySelector('app-settings-dialog')).not.toBeNull());
    aoPedir('configuracoes:notificacoes'); // repetido: não abre outro
    await esperar(0);
    expect(document.querySelectorAll('app-settings-dialog').length).toBe(1);
    fixture.detectChanges();
    await fixture.whenStable();
    expect(document.querySelector('[role=tab][aria-selected=true]')?.textContent).toContain(
      'Notificações',
    );

    aoPedir('exportar-fechado');
    await vi.waitFor(() =>
      expect(document.body.textContent).toContain('Planilha exportada: fechado.xlsx'),
    );
    expect(api.exportarUltimoFechado).toHaveBeenCalled();

    api.exportarUltimoFechado.mockRejectedValueOnce(
      new Error('nenhum período fechado para exportar'),
    );
    aoPedir('exportar-fechado');
    await vi.waitFor(() =>
      expect(document.body.textContent).toContain('nenhum período fechado para exportar'),
    );
  });

  it('pedido feito antes de a tela abrir é atendido depois de carregar (RF14)', async () => {
    const api = apiFalsa();
    api.proximoPedido.mockResolvedValueOnce('abrir-dia');
    await montar(api);
    await vi.waitFor(() => expect(document.querySelector('app-entry-dialog')).not.toBeNull());
    expect(api.abrirHoje).toHaveBeenCalledTimes(1);
  });

  it('Importar xlsx: analisa, abre o relatório e abre a planilha importada (RF12)', async () => {
    const api = apiFalsa([]);
    const resultado = {
      importadas: 1,
      mescladas: 0,
      diasDoXlsx: 0,
      mantidas: 0,
      projetosIncluidos: [],
      padraoDe: '',
      planilhaId: 2,
      aviso: '',
    };
    const abrir = vi.fn(() => ({ afterClosed: () => of(resultado) }));
    TestBed.configureTestingModule({
      imports: [DashboardPage],
      providers: [{ provide: TimesheetApi, useValue: api }],
    });
    TestBed.overrideProvider(MatDialog, { useValue: { open: abrir, openDialogs: [] } });
    const fixture = TestBed.createComponent(DashboardPage);
    await fixture.whenStable();
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const botao = () =>
      [...el.querySelectorAll('button')].find((b) => b.textContent?.trim() === 'Importar xlsx')!;

    api.planilhas.mockResolvedValue([
      { id: 2, titulo: '16-02-2026 a 15-03-2026', inicio: '', fim: '' },
    ]);
    botao().click();
    await vi.waitFor(() => expect(api.painel).toHaveBeenCalledWith(2));
    expect(abrir).toHaveBeenCalledWith(
      ImportDialogComponent,
      expect.objectContaining({ data: analiseImportacao() }),
    );
    fixture.detectChanges();
    expect(el.textContent).not.toContain('Nenhuma planilha ainda');

    // Só merge em período existente (RN26): nenhuma nova, mas a tela recarrega a planilha.
    api.planilhas.mockResolvedValue([
      { id: 3, titulo: '16-10-2026 a 15-11-2026', inicio: '', fim: '' },
      { id: 2, titulo: '16-02-2026 a 15-03-2026', inicio: '', fim: '' },
    ]);
    abrir.mockReturnValueOnce({
      afterClosed: () =>
        of({ ...resultado, importadas: 0, mescladas: 1, diasDoXlsx: 1, planilhaId: 3 }),
    });
    botao().click();
    await vi.waitFor(() => expect(api.painel).toHaveBeenCalledWith(3));

    // Cancelado no diálogo do sistema: nada abre; erro do Go vira aviso.
    abrir.mockClear();
    api.analisarImportacao.mockResolvedValueOnce(analiseImportacao({ cancelado: true }));
    botao().click();
    await fixture.whenStable();
    expect(abrir).not.toHaveBeenCalled();
    api.analisarImportacao.mockRejectedValueOnce(
      new Error('o arquivo não é uma planilha xlsx válida'),
    );
    botao().click();
    await vi.waitFor(() =>
      expect(document.body.textContent).toContain('não é uma planilha xlsx válida'),
    );
  });
});
