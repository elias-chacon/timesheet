import { TestBed } from '@angular/core/testing';

import { EnvioDaPlanilha, TsEnviadaComponent } from './ts-enviada';

function montar(planilha: EnvioDaPlanilha | null) {
  const fixture = TestBed.createComponent(TsEnviadaComponent);
  fixture.componentRef.setInput('planilha', planilha);
  fixture.detectChanges();
  return (fixture.nativeElement as HTMLElement).querySelector<HTMLElement>(
    '[data-testid="enviada"]',
  );
}

describe('TsEnviadaComponent', () => {
  it('mostra ✅ com texto alternativo e dica de para quem e quando (RF38)', () => {
    const selo = montar({ enviadaPara: 'ana@exemplo.test', enviadaEm: '16/12/2026 09:10' })!;
    expect(selo.textContent?.trim()).toBe('✅');
    expect(selo.getAttribute('role')).toBe('img');
    expect(selo.getAttribute('aria-label')).toBe(
      'enviado para ana@exemplo.test em 16/12/2026 09:10',
    );
    expect(selo.getAttribute('title')).toBe(selo.getAttribute('aria-label'));
  });

  it('sem data só diz para quem; nunca enviada não mostra nada', () => {
    expect(montar({ enviadaPara: 'ana@exemplo.test', enviadaEm: '' })?.getAttribute('title')).toBe(
      'enviado para ana@exemplo.test',
    );
    TestBed.resetTestingModule();
    expect(montar({ enviadaPara: '', enviadaEm: '' })).toBeNull();
    TestBed.resetTestingModule();
    expect(montar(null)).toBeNull();
  });
});
