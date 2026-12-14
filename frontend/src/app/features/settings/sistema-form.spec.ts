import { TestBed } from '@angular/core/testing';

import { NomeDoSistema, SISTEMA } from '../../core/sistema';
import { TimesheetApi } from '../../core/timesheet-api';
import { apiFalsa } from '../../testing/painel-fixture';
import { SistemaFormComponent } from './sistema-form';

const esperar = (ms = 0) => new Promise((r) => setTimeout(r, ms));

async function montar(api = apiFalsa(), travarInicio = false, sistema: NomeDoSistema = 'Windows') {
  TestBed.configureTestingModule({
    imports: [SistemaFormComponent],
    providers: [
      { provide: TimesheetApi, useValue: api },
      { provide: SISTEMA, useValue: sistema },
    ],
  });
  const fixture = TestBed.createComponent(SistemaFormComponent);
  fixture.componentRef.setInput('travarInicio', travarInicio);
  fixture.detectChanges();
  await esperar();
  await fixture.whenStable();
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  const chave = (id: string) =>
    el.querySelector(`[data-testid="${id}"] button[role="switch"]`) as HTMLButtonElement;
  const clicar = (id: string) => {
    chave(id).click();
    fixture.detectChanges();
  };
  return { fixture, el, api, chave, clicar };
}

describe('SistemaFormComponent', () => {
  it('os textos usam o nome do sistema em que o app roda', async () => {
    const { el } = await montar(apiFalsa(), false, 'Linux');
    expect(el.textContent).toContain('Iniciar com o Linux');
    expect(el.textContent).toContain('ao entrar no Linux');
    expect(el.textContent).not.toContain('Windows');
  });

  it('mostra o que está gravado e salva as três opções (RF17)', async () => {
    const { fixture, chave, clicar, api } = await montar();
    expect(chave('iniciar-sistema').getAttribute('aria-checked')).toBe('false');
    expect(chave('mostrar-bandeja').getAttribute('aria-checked')).toBe('true');
    expect(chave('minimizar-bandeja').getAttribute('aria-checked')).toBe('true');

    clicar('iniciar-sistema');
    clicar('minimizar-bandeja');
    await fixture.componentInstance.salvar();
    expect(api.salvarSistema).toHaveBeenCalledWith({
      iniciarComSistema: true,
      mostrarBandeja: true,
      minimizarParaBandeja: false,
    });
  });

  it('sem ícone na bandeja, Minimizar para a bandeja fica desligado e travado (RN16)', async () => {
    const { fixture, el, chave, clicar, api } = await montar();
    clicar('mostrar-bandeja');
    expect(chave('minimizar-bandeja').disabled).toBe(true);
    expect(chave('minimizar-bandeja').getAttribute('aria-checked')).toBe('false');
    expect(el.textContent).toContain('Exige o ícone na bandeja');
    await fixture.componentInstance.salvar();
    expect(api.salvarSistema).toHaveBeenCalledWith({
      iniciarComSistema: false,
      mostrarBandeja: false,
      minimizarParaBandeja: false,
    });
  });

  it('modo logon na aba Notificações liga e trava Iniciar com o Windows (RN11)', async () => {
    const { fixture, el, chave } = await montar(apiFalsa(), true);
    expect(chave('iniciar-sistema').disabled).toBe(true);
    expect(chave('iniciar-sistema').getAttribute('aria-checked')).toBe('true');
    expect(fixture.componentInstance.iniciarAtual()).toBe(true);
    expect(el.textContent).toContain('Obrigatório com o lembrete');
    // Trocou de modo sem salvar: volta ao que está gravado.
    fixture.componentRef.setInput('travarInicio', false);
    fixture.detectChanges();
    expect(fixture.componentInstance.iniciarAtual()).toBe(false);
  });

  it('erro ao carregar ou salvar aparece', async () => {
    const api = apiFalsa();
    api.sistema.mockRejectedValueOnce(new Error('banco fechado'));
    const { el, fixture } = await montar(api);
    expect(el.querySelector('[role="alert"]')?.textContent).toContain('banco fechado');
    api.salvarSistema.mockRejectedValueOnce(new Error('sem acesso'));
    await expect(fixture.componentInstance.salvar()).rejects.toThrow('sem acesso');
  });
});
