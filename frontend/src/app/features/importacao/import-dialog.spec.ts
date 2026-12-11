import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';

import { AnaliseImportacao, TimesheetApi } from '../../core/timesheet-api';
import { analiseImportacao, apiFalsa } from '../../testing/painel-fixture';
import { ImportDialogComponent, resumoDaImportacao } from './import-dialog';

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
  const confirmar = () => el.querySelector('[data-testid="confirmar-importacao"]') as HTMLButtonElement;
  return { fixture, el, api, ref, confirmar };
}

describe('ImportDialogComponent', () => {
  it('mostra abas, descartes e o que muda na lista; só a aba nova entra sem marcar (RN09)', () => {
    const { el, confirmar } = montar();
    expect(el.querySelector('[data-testid="arquivo-importado"]')?.textContent).toBe('timesheet antigo.xlsx');
    const existente = el.querySelector('[data-testid="aba-16-10-2026 a 15-11-2026"]')!.textContent;
    expect(existente).toContain('32');
    expect(existente).toContain('Período já existe: substituir');
    expect(el.querySelector('[data-testid="aba-16-02-2026 a 15-03-2026"]')?.textContent).toContain('+1 dia vazio');
    expect(el.querySelector('[data-testid="aba-Resumo"]')?.textContent).toContain('Fica de fora');
    const ocorrencias = el.querySelector('[data-testid="ocorrencias"]')!.textContent;
    expect(ocorrencias).toContain('linha 39 · 16/11/2026');
    expect(ocorrencias).toContain('data fora do período da aba');
    expect(ocorrencias).toContain('Ajustada');
    expect(el.textContent).toContain('Projetos/Sistemas novos entram na lista: DEF');
    expect(confirmar().textContent).toContain('Importar (1)');
  });

  it('marcar substituir conta a aba e manda o título; depois mostra o resultado e fecha com ele', async () => {
    const { fixture, el, api, ref, confirmar } = montar();
    (el.querySelector('[data-testid="substituir-16-10-2026 a 15-11-2026"] input') as HTMLInputElement).click();
    fixture.detectChanges();
    expect(confirmar().textContent).toContain('Importar (2)');

    api.importar.mockResolvedValueOnce({
      importadas: 2,
      substituidas: 1,
      mantidas: 0,
      projetosIncluidos: ['DEF'],
      padraoDe: '16-10-2026 a 15-11-2026',
      planilhaId: 7,
      aviso: 'padrão da planilha não preenchido: x',
    });
    confirmar().click();
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(el.querySelector('[data-testid="resultado-importacao"]')).not.toBeNull();
    });
    expect(api.importar).toHaveBeenCalledWith(['16-10-2026 a 15-11-2026']);
    const resultado = el.querySelector('[data-testid="resultado-importacao"]')!.textContent;
    expect(resultado).toContain('2 planilhas importadas (1 substituída)');
    expect(resultado).toContain('incluídos na lista: DEF');
    expect(resultado).toContain('cabeçalho de 16-10-2026 a 15-11-2026');
    expect(resultado).toContain('padrão da planilha não preenchido');
    expect(ref.disableClose).toBe(true);

    [...el.querySelectorAll('button')].find((b) => b.textContent?.trim() === 'Fechar')!.click();
    expect(ref.close).toHaveBeenCalledWith(expect.objectContaining({ planilhaId: 7 }));
  });

  it('desmarcar volta a contagem; erro do Go aparece e permite tentar de novo', async () => {
    const api = apiFalsa();
    api.importar.mockRejectedValueOnce(new Error('banco fechado'));
    const { fixture, el, confirmar } = montar(analiseImportacao(), api);
    const caixa = el.querySelector('[data-testid="substituir-16-10-2026 a 15-11-2026"] input') as HTMLInputElement;
    caixa.click();
    fixture.detectChanges();
    caixa.click();
    fixture.detectChanges();
    expect(confirmar().textContent).toContain('Importar (1)');
    confirmar().click();
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(el.querySelector('[role="alert"]')?.textContent).toContain('banco fechado');
    });
    expect(confirmar().disabled).toBe(false);
  });

  it('sem nada importável o botão fica desabilitado; padrão vazio é avisado', () => {
    const { el, confirmar } = montar(
      analiseImportacao({
        abas: [{ titulo: 'Resumo', linhas: 0, descartadas: 0, completados: 0, existe: false, ignorada: 'x' }],
        ocorrencias: [],
        projetosNovos: [],
        padraoDe: '16-10-2026 a 15-11-2026',
      }),
    );
    expect(confirmar().disabled).toBe(true);
    expect(el.querySelector('[data-testid="ocorrencias"]')).toBeNull();
    expect(el.textContent).toContain('recebe o cabeçalho de 16-10-2026 a 15-11-2026');
  });

  it('resumoDaImportacao', () => {
    const r = { importadas: 0, substituidas: 0, mantidas: 0, projetosIncluidos: [], padraoDe: '', planilhaId: 0, aviso: '' };
    expect(resumoDaImportacao(r)).toBe('Nenhuma planilha importada');
    expect(resumoDaImportacao({ ...r, importadas: 1 })).toBe('1 planilha importada');
    expect(resumoDaImportacao({ ...r, importadas: 3, substituidas: 2 })).toBe('3 planilhas importadas (2 substituídas)');
  });
});
