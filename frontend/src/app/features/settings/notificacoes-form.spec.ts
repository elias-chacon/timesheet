import { TestBed } from '@angular/core/testing';

import { NomeDoSistema, SISTEMA } from '../../core/sistema';
import { TimesheetApi } from '../../core/timesheet-api';
import { apiFalsa } from '../../testing/painel-fixture';
import { NotificacoesFormComponent } from './notificacoes-form';

const esperar = (ms = 0) => new Promise((r) => setTimeout(r, ms));

interface Acesso {
  modo: { setValue(v: string): void };
  horario: { setValue(v: string): void };
  valido(): boolean;
  salvar(): Promise<void>;
}

async function montar(api = apiFalsa(), sistema: NomeDoSistema = 'Windows') {
  TestBed.configureTestingModule({
    imports: [NotificacoesFormComponent],
    providers: [
      { provide: TimesheetApi, useValue: api },
      { provide: SISTEMA, useValue: sistema },
    ],
  });
  const fixture = TestBed.createComponent(NotificacoesFormComponent);
  fixture.detectChanges();
  await esperar();
  await fixture.whenStable();
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  const comp = fixture.componentInstance as unknown as Acesso;
  const atualizar = () => {
    fixture.detectChanges();
    return el;
  };
  return { fixture, el, api, comp, atualizar };
}

describe('NotificacoesFormComponent', () => {
  it('modo Horário exige HH:MM válido e avisa que depende do app aberto (RF13, RN12)', async () => {
    const { comp, api, atualizar } = await montar();
    expect(api.notificacoes).toHaveBeenCalled();
    expect(atualizar().querySelector('[data-testid="lembrete-horario"]')).toBeNull();
    expect(comp.valido()).toBe(true);

    comp.modo.setValue('horario');
    expect(atualizar().querySelector('[data-testid="lembrete-horario"]')).not.toBeNull();
    expect(comp.valido()).toBe(false); // vazio
    for (const ruim of ['24:00', '9:3', '09h30', '12:30:00']) {
      comp.horario.setValue(ruim);
      expect(comp.valido()).toBe(false);
    }
    expect(atualizar().textContent).toContain('Use HH:MM');
    comp.horario.setValue('9:30');
    expect(comp.valido()).toBe(true);
    expect(atualizar().querySelector('[data-testid="aviso-app-aberto"]')).not.toBeNull();

    await comp.salvar();
    expect(api.salvarNotificacoes).toHaveBeenCalledWith({
      modo: 'horario',
      horario: '9:30',
      iniciarComSistema: false,
      adiarMin: 30,
    });
  });

  it('modo Ao entrar no Windows marca e trava Iniciar com o Windows (RN11)', async () => {
    const { comp, api, atualizar } = await montar();
    comp.modo.setValue('logon');
    const caixa = atualizar().querySelector(
      '[data-testid="iniciar-com-sistema"] input',
    ) as HTMLInputElement;
    expect(caixa.checked).toBe(true);
    expect(caixa.disabled).toBe(true);
    await comp.salvar();
    expect(api.salvarNotificacoes).toHaveBeenCalledWith(
      expect.objectContaining({ modo: 'logon', iniciarComSistema: true }),
    );
    // Horário inválido digitado antes não vai fora do modo Horário.
    comp.horario.setValue('99:99');
    comp.modo.setValue('desligado');
    await comp.salvar();
    expect(api.salvarNotificacoes).toHaveBeenLastCalledWith(
      expect.objectContaining({ modo: 'desligado', horario: '' }),
    );
  });

  it('Testar notificação mostra o resultado ou o erro do Go', async () => {
    const api = apiFalsa();
    const { el, atualizar } = await montar(api);
    const botao = [...el.querySelectorAll('button')].find((b) =>
      b.textContent?.includes('Testar notificação'),
    )!;
    botao.click();
    await vi.waitFor(() =>
      expect(atualizar().querySelector('[role="status"]')?.textContent).toContain(
        'Notificação enviada',
      ),
    );
    api.testarNotificacao.mockRejectedValueOnce(new Error('notificações desativadas no Windows'));
    botao.click();
    await vi.waitFor(() =>
      expect(atualizar().querySelector('[role="status"]')?.textContent).toContain('desativadas'),
    );
  });

  it('no macOS os textos e o resultado do teste citam o macOS', async () => {
    const { el, atualizar } = await montar(apiFalsa(), 'macOS');
    expect(el.textContent).toContain('Ao entrar no macOS');
    expect(el.textContent).toContain('Iniciar com o macOS');
    expect(el.textContent).not.toContain('Windows');
    [...el.querySelectorAll('button')]
      .find((b) => b.textContent?.includes('Testar notificação'))!
      .click();
    await vi.waitFor(() =>
      expect(atualizar().querySelector('[role="status"]')?.textContent).toContain(
        'confira as notificações do macOS',
      ),
    );
  });
});
