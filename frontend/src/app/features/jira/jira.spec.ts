import { TestBed } from '@angular/core/testing';
import { MatDialog } from '@angular/material/dialog';

import { TimesheetApi } from '../../core/timesheet-api';
import { apiFalsa, situacaoJira } from '../../testing/painel-fixture';
import { JiraStatusBadgeComponent, quando, textoDaSituacao } from './jira-status-badge';
import { JiraTokenHelpDialogComponent } from './jira-token-help-dialog';

describe('situação do Jira (RN22)', () => {
  const hoje = new Date(2026, 9, 20, 15, 0);

  it('quando: hora se for hoje, dia/mês e hora se não; vazio se não houver data', () => {
    expect(quando(new Date(2026, 9, 20, 9, 5).toISOString(), hoje)).toBe('09:05');
    expect(quando(new Date(2026, 9, 2, 14, 30).toISOString(), hoje)).toBe('02/10 14:30');
    expect(quando('', hoje)).toBe('');
    expect(quando('não é data', hoje)).toBe('');
  });

  it('texto, cor e ajuda de cada situação', () => {
    expect(textoDaSituacao(situacaoJira({ estado: 'conectado', em: '' }))).toEqual({
      texto: 'Conectado',
      tipo: 'success',
      ajuda: false,
    });
    expect(
      textoDaSituacao(situacaoJira({ estado: 'conectado', em: new Date().toISOString() })).texto,
    ).toMatch(/^Conectado \d\d:\d\d$/);
    expect(textoDaSituacao(situacaoJira({ estado: 'token-invalido' }))).toEqual({
      texto: 'Token inválido ou expirado',
      tipo: 'idle',
      ajuda: true,
    });
    expect(textoDaSituacao(situacaoJira({ estado: 'sem-acesso' })).texto).toBe(
      'Sem acesso ao site',
    );
    expect(textoDaSituacao(situacaoJira({ estado: 'sem-resposta' })).texto).toBe(
      'Jira sem resposta',
    );
    expect(
      textoDaSituacao(situacaoJira({ estado: 'sem-resposta', ultimaBoa: new Date().toISOString() }))
        .texto,
    ).toMatch(/^Jira sem resposta · última consulta \d\d:\d\d$/);
    expect(textoDaSituacao(situacaoJira({ estado: 'consultando' })).texto).toBe(
      'Consultando o Jira…',
    );
    expect(textoDaSituacao(situacaoJira())).toEqual({
      texto: 'Não configurado',
      tipo: 'weekend',
      ajuda: true,
    });
  });
});

describe('JiraStatusBadgeComponent', () => {
  function montar(estado: string) {
    const abrir = vi.fn();
    TestBed.configureTestingModule({ imports: [JiraStatusBadgeComponent] });
    TestBed.overrideProvider(MatDialog, { useValue: { open: abrir } });
    const fixture = TestBed.createComponent(JiraStatusBadgeComponent);
    fixture.componentRef.setInput('situacao', situacaoJira({ estado, detalhe: 'HTTP 401' }));
    fixture.detectChanges();
    return { el: fixture.nativeElement as HTMLElement, abrir };
  }

  it('token inválido é botão que abre a ajuda do token (RF20)', () => {
    const { el, abrir } = montar('token-invalido');
    const botao = el.querySelector('button[data-testid="situacao-jira"]') as HTMLButtonElement;
    expect(botao.title).toBe('HTTP 401');
    botao.click();
    expect(abrir).toHaveBeenCalledWith(JiraTokenHelpDialogComponent, expect.anything());
  });

  it('sem acesso não é clicável', () => {
    const { el } = montar('sem-acesso');
    expect(el.querySelector('button')).toBeNull();
    expect(el.querySelector('[data-testid="situacao-jira"]')?.textContent).toContain(
      'Sem acesso ao site',
    );
  });
});

describe('JiraTokenHelpDialogComponent', () => {
  it('mostra os passos e o link; o botão abre a página no navegador (RN24)', async () => {
    const api = apiFalsa();
    TestBed.configureTestingModule({
      imports: [JiraTokenHelpDialogComponent],
      providers: [{ provide: TimesheetApi, useValue: api }],
    });
    const fixture = TestBed.createComponent(JiraTokenHelpDialogComponent);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    expect(el.textContent).toContain('Create API token');
    expect(el.querySelector('[data-testid="link-tokens"]')?.textContent).toBe(
      'https://id.atlassian.com/manage-profile/security/api-tokens',
    );

    (el.querySelector('[data-testid="abrir-pagina-tokens"]') as HTMLButtonElement).click();
    await vi.waitFor(() => expect(api.abrirPaginaTokens).toHaveBeenCalled());

    api.abrirPaginaTokens.mockRejectedValueOnce(new Error('sem navegador'));
    (el.querySelector('[data-testid="abrir-pagina-tokens"]') as HTMLButtonElement).click();
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(el.querySelector('[role="alert"]')?.textContent).toContain('sem navegador');
    });
  });
});
