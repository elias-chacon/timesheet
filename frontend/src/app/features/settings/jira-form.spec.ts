import { TestBed } from '@angular/core/testing';
import { MatDialog } from '@angular/material/dialog';
import { of } from 'rxjs';

import { TimesheetApi } from '../../core/timesheet-api';
import { JQL_PADRAO, apiFalsa, configJira, situacaoJira } from '../../testing/painel-fixture';
import { JiraTokenHelpDialogComponent } from '../jira/jira-token-help-dialog';
import { JiraFormComponent } from './jira-form';
import { textoDoToast } from '../../testing/toast';

async function montar(api = apiFalsa(), confirma = true) {
  TestBed.configureTestingModule({
    imports: [JiraFormComponent],
    providers: [{ provide: TimesheetApi, useValue: api }],
  });
  const abrir = vi.fn(() => ({ afterClosed: () => of(confirma) }));
  TestBed.overrideProvider(MatDialog, { useValue: { open: abrir } });
  const fixture = TestBed.createComponent(JiraFormComponent);
  fixture.detectChanges();
  await vi.waitFor(() => {
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[data-testid="jira-url"]')).not.toBeNull();
  });
  const el = fixture.nativeElement as HTMLElement;
  const campo = (id: string) => el.querySelector(`[data-testid="${id}"]`) as HTMLInputElement;
  const digitar = (id: string, valor: string) => {
    campo(id).value = valor;
    campo(id).dispatchEvent(new Event('input'));
  };
  const clicar = (id: string) => {
    (el.querySelector(`[data-testid="${id}"]`) as HTMLElement).click();
    fixture.detectChanges();
  };
  return { fixture, el, api, abrir, campo, digitar, clicar };
}

describe('JiraFormComponent', () => {
  it('banco novo: desligado, URL vazia, filtro padrão e "Não configurado" clicável (RF18, RN22)', async () => {
    const { el, campo, abrir, clicar } = await montar();
    expect(campo('jira-url').value).toBe('');
    expect(campo('jira-jql').value).toBe(JQL_PADRAO);
    expect(campo('jira-token').type).toBe('password');
    expect(el.querySelector('[data-testid="usar-jira"] button')?.getAttribute('aria-checked')).toBe(
      'false',
    );
    expect(el.querySelector('[data-testid="remover-token"]')).toBeNull();
    expect(el.querySelector('[data-testid="situacao-jira"]')?.textContent).toContain(
      'Não configurado',
    );

    clicar('ajuda-token');
    expect(abrir).toHaveBeenCalledWith(JiraTokenHelpDialogComponent, expect.anything());
    clicar('situacao-jira');
    expect(abrir).toHaveBeenCalledTimes(2);
  });

  it('salva o token digitado, que some da tela; depois mostra "Token salvo" (RN20)', async () => {
    const { fixture, api, campo, digitar, el } = await montar();
    (el.querySelector('[data-testid="usar-jira"] button') as HTMLButtonElement).click();
    digitar('jira-url', 'empresa.atlassian.net');
    digitar('jira-email', 'a@b.com');
    digitar('jira-token', 'segredo');
    digitar('jira-jql', 'project = ABC');
    await fixture.componentInstance.salvar();
    fixture.detectChanges();

    expect(api.salvarJira).toHaveBeenCalledWith(
      expect.objectContaining({
        ativo: true,
        url: 'empresa.atlassian.net',
        email: 'a@b.com',
        token: 'segredo',
        jql: 'project = ABC',
      }),
    );
    expect(campo('jira-token').value).toBe('');
    expect(campo('jira-token').placeholder).toBe('Token salvo');
    expect(el.textContent).toContain('Token salvo no cofre do sistema');

    (el.querySelector('[data-testid="restaurar-jql"]') as HTMLElement).click();
    expect(campo('jira-jql').value).toBe(JQL_PADRAO);
  });

  it('Testar conexão mostra a conta ou o erro claro (RF18)', async () => {
    const api = apiFalsa();
    const { fixture, el, clicar, digitar } = await montar(api);
    digitar('jira-token', 'novo');
    clicar('testar-conexao');
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(el.querySelector('[data-testid="resultado-conexao"]')?.textContent).toContain(
        'Conectado como Fulano de Tal',
      );
    });
    expect(api.testarConexao).toHaveBeenCalledWith(expect.objectContaining({ token: 'novo' }));

    api.testarConexao.mockRejectedValueOnce(new Error('Token inválido ou expirado'));
    clicar('testar-conexao');
    await vi.waitFor(() => {
      fixture.detectChanges();
      const r = el.querySelector('[data-testid="resultado-conexao"]');
      expect(r?.textContent).toContain('Token inválido ou expirado');
      expect(r?.classList).toContain('falha');
    });
  });

  it('Remover token pede confirmação e desliga o Jira', async () => {
    const api = apiFalsa();
    api.jira.mockResolvedValue(
      configJira({
        ativo: true,
        url: 'https://x.net',
        email: 'a@b.com',
        tokenSalvo: true,
        situacao: situacaoJira({ estado: 'conectado' }),
      }),
    );
    const { fixture, el, clicar } = await montar(api);
    expect(el.querySelector('[data-testid="situacao-jira"]')?.textContent).toContain('Conectado');
    clicar('remover-token');
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(el.querySelector('[data-testid="remover-token"]')).toBeNull();
    });
    expect(api.removerToken).toHaveBeenCalled();
    expect(el.querySelector('[data-testid="usar-jira"] button')?.getAttribute('aria-checked')).toBe(
      'false',
    );
  });

  it('cancelar a remoção não apaga; falhas aparecem na tela', async () => {
    const api = apiFalsa();
    api.jira.mockResolvedValue(configJira({ tokenSalvo: true }));
    const { clicar } = await montar(api, false);
    clicar('remover-token');
    await new Promise((r) => setTimeout(r));
    expect(api.removerToken).not.toHaveBeenCalled();

    TestBed.resetTestingModule();
    const falha = apiFalsa();
    falha.jira.mockResolvedValue(configJira({ tokenSalvo: true }));
    falha.removerToken.mockRejectedValueOnce(new Error('cofre trancado'));
    const outro = await montar(falha);
    outro.clicar('remover-token');
    await vi.waitFor(() => {
      outro.fixture.detectChanges();
      expect(textoDoToast()).toContain('cofre trancado');
    });
  });

  it('erro ao carregar aparece e salvar não chama o Go', async () => {
    const api = apiFalsa();
    api.jira.mockRejectedValueOnce(new Error('banco fechado'));
    TestBed.configureTestingModule({
      imports: [JiraFormComponent],
      providers: [{ provide: TimesheetApi, useValue: api }],
    });
    const fixture = TestBed.createComponent(JiraFormComponent);
    fixture.detectChanges();
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(
        (fixture.nativeElement as HTMLElement).querySelector('[role="alert"]')?.textContent,
      ).toContain('banco fechado');
    });
    await fixture.componentInstance.salvar();
    expect(api.salvarJira).not.toHaveBeenCalled(); // não apaga a configuração salva
  });
});
