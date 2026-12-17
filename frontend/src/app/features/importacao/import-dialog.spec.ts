import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';

import {
  AbaAnalisada,
  AnaliseImportacao,
  ResultadoImportacao,
  TimesheetApi,
} from '../../core/timesheet-api';
import { analiseImportacao, apiFalsa } from '../../testing/painel-fixture';
import {
  ImportDialogComponent,
  resumoDaImportacao,
  situacaoDoExistente,
  textoDaLinha,
} from './import-dialog';
import { textoDoToast } from '../../testing/toast';

const EXISTENTE = '16-10-2026 a 15-11-2026';

function montar(analise: AnaliseImportacao = analiseImportacao(), api = apiFalsa()) {
  const ref = { close: vi.fn(), disableClose: false };
  TestBed.configureTestingModule({
    imports: [ImportDialogComponent],
    providers: [
      { provide: TimesheetApi, useValue: api },
      { provide: MAT_DIALOG_DATA, useValue: analise },
      { provide: MatDialogRef, useValue: ref },
    ],
  });
  const fixture = TestBed.createComponent(ImportDialogComponent);
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  const confirmar = () =>
    el.querySelector('[data-testid="confirmar-importacao"]') as HTMLButtonElement;
  const usarXlsx = (data: string) => {
    (
      el.querySelector(`[data-testid="usar-xlsx-${EXISTENTE}|${data}"] button`) as HTMLButtonElement
    ).click();
    fixture.detectChanges();
  };
  const botao = (texto: string) =>
    [...el.querySelectorAll('button')].find((b) => b.textContent?.trim() === texto)!;
  return { fixture, el, api, ref, confirmar, usarXlsx, botao };
}

function resultado(parcial: Partial<ResultadoImportacao> = {}): ResultadoImportacao {
  return {
    importadas: 0,
    mescladas: 0,
    diasDoXlsx: 0,
    mantidas: 0,
    projetosIncluidos: [],
    padraoDe: '',
    planilhaId: 0,
    aviso: '',
    ...parcial,
  };
}

describe('ImportDialogComponent', () => {
  it('mostra abas, descartes e, no período existente, só os dias diferentes para escolher (RN09, RN26)', () => {
    const { el, confirmar } = montar();
    expect(el.querySelector('[data-testid="arquivo-importado"]')?.textContent).toBe(
      'timesheet antigo.xlsx',
    );
    const existente = el.querySelector(`[data-testid="aba-${EXISTENTE}"]`)!.textContent;
    expect(existente).toContain('32');
    expect(existente).toContain('Já existe');
    expect(el.querySelector(`[data-testid="situacao-${EXISTENTE}"]`)?.textContent).toBe(
      '2 dias vazios recebem o xlsx · 2 dias diferentes',
    );
    expect(el.querySelector('[data-testid="aba-16-02-2026 a 15-03-2026"]')?.textContent).toContain(
      '+1 dia vazio',
    );
    expect(el.querySelector('[data-testid="aba-Resumo"]')?.textContent).toContain('Fica de fora');

    const conflitos = el.querySelector('[data-testid="conflitos"]')!;
    expect(conflitos.textContent).toContain('Dias diferentes no app e no xlsx (2)');
    const dia20 = conflitos.querySelector(
      `[data-testid="conflito-${EXISTENTE}|2026-10-20"]`,
    )!.textContent;
    expect(dia20).toContain('20/10/2026');
    expect(dia20).toContain('ABC · APP-1 · Do app');
    expect(dia20).toContain('+1h · XYZ · 123456 · Suporte');
    expect(dia20).toContain('ABC · ABC-2 · Dev');

    const ocorrencias = el.querySelector('[data-testid="ocorrencias"]')!.textContent;
    expect(ocorrencias).toContain('linha 39 · 16/11/2026');
    expect(ocorrencias).toContain('Ajustada');
    expect(el.textContent).toContain('Projetos/Sistemas novos entram na lista: DEF');
    // Aba nova e a existente (dias vazios no app entram sem perguntar).
    expect(confirmar().textContent).toContain('Importar (2)');
  });

  it('escolher o xlsx num conflito manda o dia; depois mostra o resultado e fecha com ele', async () => {
    const { fixture, el, api, ref, confirmar, usarXlsx, botao } = montar();
    usarXlsx('2026-10-20');
    expect(
      el.querySelector(`[data-testid="conflito-${EXISTENTE}|2026-10-20"] .lado.escolhido`)
        ?.textContent,
    ).toContain('xlsx');

    api.importar.mockResolvedValueOnce(
      resultado({
        importadas: 1,
        mescladas: 1,
        diasDoXlsx: 3,
        mantidas: 1,
        projetosIncluidos: ['DEF'],
        padraoDe: EXISTENTE,
        planilhaId: 7,
        aviso: 'padrão da planilha não preenchido: x',
      }),
    );
    confirmar().click();
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(el.querySelector('[data-testid="resultado-importacao"]')).not.toBeNull();
    });
    expect(api.importar).toHaveBeenCalledWith([{ aba: EXISTENTE, diasDoXlsx: ['2026-10-20'] }]);
    const texto = el.querySelector('[data-testid="resultado-importacao"]')!.textContent;
    expect(texto).toContain(
      '1 planilha importada · 1 período existente atualizado (3 dias do xlsx)',
    );
    expect(texto).toContain('1 período já existente ficou como estava');
    expect(texto).toContain('incluídos na lista: DEF');
    expect(texto).toContain('padrão da planilha não preenchido');
    expect(ref.disableClose).toBe(true);
    expect(el.querySelector('[data-testid="conflitos"] .todos')).toBeNull();

    botao('Fechar').click();
    expect(ref.close).toHaveBeenCalledWith(expect.objectContaining({ planilhaId: 7 }));
  });

  it('período sem dia vazio no app só conta se algum conflito usar o xlsx; todos de uma vez; erro permite tentar de novo', async () => {
    const base = analiseImportacao();
    const existente: AbaAnalisada = { ...base.abas[0], doXlsx: 0 };
    const api = apiFalsa();
    api.importar.mockRejectedValueOnce(new Error('banco fechado'));
    const { fixture, el, confirmar, botao } = montar(
      { ...base, abas: [existente, base.abas[1]] },
      api,
    );
    expect(confirmar().textContent).toContain('Importar (1)');

    botao('Usar xlsx em todos').click();
    fixture.detectChanges();
    expect(confirmar().textContent).toContain('Importar (2)');
    expect(el.querySelectorAll('.lado.escolhido .rotulo')[1].textContent).toBe('xlsx');
    botao('Manter app em todos').click();
    fixture.detectChanges();
    expect(confirmar().textContent).toContain('Importar (1)');

    confirmar().click();
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(textoDoToast()).toContain('banco fechado');
    });
    expect(api.importar).toHaveBeenCalledWith([]);
    expect(confirmar().disabled).toBe(false);
  });

  it('sem nada importável o botão fica desabilitado; padrão vazio é avisado', () => {
    const { el, confirmar } = montar(
      analiseImportacao({
        abas: [
          {
            titulo: 'Resumo',
            linhas: 0,
            descartadas: 0,
            completados: 0,
            ignorada: 'x',
            existe: false,
            iguais: 0,
            soNoApp: 0,
            doXlsx: 0,
            conflitos: [],
          },
        ],
        ocorrencias: [],
        projetosNovos: [],
        padraoDe: EXISTENTE,
      }),
    );
    expect(confirmar().disabled).toBe(true);
    expect(el.querySelector('[data-testid="ocorrencias"]')).toBeNull();
    expect(el.querySelector('[data-testid="conflitos"]')).toBeNull();
    expect(el.textContent).toContain(`recebe o cabeçalho de ${EXISTENTE}`);
  });

  it('textos: resumo, situação do período existente e linha do dia', () => {
    expect(resumoDaImportacao(resultado())).toBe('Nada mudou');
    expect(resumoDaImportacao(resultado({ importadas: 1 }))).toBe('1 planilha importada');
    expect(resumoDaImportacao(resultado({ mescladas: 2, diasDoXlsx: 1 }))).toBe(
      '2 períodos existentes atualizados (1 dia do xlsx)',
    );
    const aba = analiseImportacao().abas[0];
    expect(situacaoDoExistente({ ...aba, doXlsx: 1, conflitos: [aba.conflitos[0]] })).toBe(
      '1 dia vazio recebe o xlsx · 1 dia diferente',
    );
    expect(situacaoDoExistente({ ...aba, doXlsx: 0, conflitos: [] })).toBe('sem diferenças');
    expect(
      textoDaLinha({
        ajuste: ' ',
        projetoSistema: '',
        ticket: 'ABC-1',
        elementoPep: 'PEP',
        atividade: 'Dev',
        tarefa: 'T',
      }),
    ).toBe('ABC-1 · Dev · T · PEP');
  });
});
