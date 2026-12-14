import { TestBed } from '@angular/core/testing';

import { mensagemDeErro, painelDoGo } from '../../core/timesheet-api';
import { DateBrPipe, dataBr } from './date-br.pipe';
import { PaginatorIntlPtBr } from './paginator-intl';
import { TsStatTileComponent } from './ts-stat-tile';

describe('utilitários de UI', () => {
  it('formata datas AAAA-MM-DD como dd/MM/aaaa', () => {
    expect(dataBr('2026-10-16')).toBe('16/10/2026');
    expect(dataBr('inválida')).toBe('inválida');
    expect(new DateBrPipe().transform(null)).toBe('');
  });

  it('extrai a mensagem dos erros do Wails', () => {
    expect(mensagemDeErro(new Error('a'))).toBe('a');
    expect(mensagemDeErro({ message: 'b' })).toBe('b');
    expect(mensagemDeErro('c')).toBe('c');
  });

  it('troca listas nulas do Go por listas vazias', () => {
    const p = painelDoGo({ dias: null, linhas: null } as unknown as Parameters<
      typeof painelDoGo
    >[0]);
    expect(p.dias).toEqual([]);
    expect(p.linhas).toEqual([]);
  });

  it('descreve o intervalo da página em português', () => {
    const intl = new PaginatorIntlPtBr();
    expect(intl.getRangeLabel(1, 10, 25)).toBe('11–20 de 25');
    expect(intl.getRangeLabel(0, 10, 0)).toBe('0 de 0');
  });

  it('limita a barra do indicador entre 0 e 100%', async () => {
    const fixture = TestBed.createComponent(TsStatTileComponent);
    fixture.componentRef.setInput('rotulo', 'Horas');
    fixture.componentRef.setInput('valor', '10:00');
    fixture.componentRef.setInput('progresso', 1.4);
    fixture.detectChanges();
    const barra = (fixture.nativeElement as HTMLElement).querySelector('[role="progressbar"]');
    expect(barra?.getAttribute('aria-valuenow')).toBe('100');

    fixture.componentRef.setInput('progresso', null);
    fixture.detectChanges();
    expect((fixture.nativeElement as HTMLElement).querySelector('[role="progressbar"]')).toBeNull();
  });
});
