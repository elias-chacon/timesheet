import { TestBed } from '@angular/core/testing';

import { TimesheetApi } from '../../core/timesheet-api';
import { apiFalsa } from '../../testing/painel-fixture';
import { PeriodStore } from '../dashboard/period-store';
import { FeriadosFormComponent, diaDaSemana, diasCorridos, diasUteis } from './feriados-form';
import { textoDoToast } from '../../testing/toast';

const esperar = (ms = 0) => new Promise((r) => setTimeout(r, ms));

async function montar(api = apiFalsa()) {
  const store = { recarregarPainel: vi.fn().mockResolvedValue(undefined) };
  TestBed.configureTestingModule({
    imports: [FeriadosFormComponent],
    providers: [
      { provide: TimesheetApi, useValue: api },
      { provide: PeriodStore, useValue: store },
    ],
  });
  const fixture = TestBed.createComponent(FeriadosFormComponent);
  fixture.detectChanges();
  await esperar();
  await fixture.whenStable();
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  const preencher = async (id: string, valor: string) => {
    const campo = el.querySelector<HTMLInputElement>(`[data-testid="${id}"]`)!;
    campo.value = valor;
    campo.dispatchEvent(new Event('input'));
    fixture.detectChanges();
    await fixture.whenStable();
  };
  const enviar = async (form: string) => {
    el.querySelector<HTMLFormElement>(`[data-testid="${form}"]`)!.dispatchEvent(
      new Event('submit'),
    );
    await esperar();
    await fixture.whenStable();
    fixture.detectChanges();
  };
  const botao = (rotulo: string, dentro = 'body') =>
    Array.from(document.querySelectorAll<HTMLButtonElement>(`${dentro} button`)).find(
      (b) => b.getAttribute('aria-label') === rotulo || b.textContent?.trim() === rotulo,
    )!;
  return { fixture, el, api, store, preencher, enviar, botao };
}

describe('FeriadosFormComponent', () => {
  it('lista nacionais com dia da semana, origem e ponto facultativo, e as férias (RF23, RF25)', async () => {
    const { el, api } = await montar();
    expect(api.abaFeriados).toHaveBeenCalled();
    const finados = el.querySelector('[data-testid="feriado-2026-11-02"]')!;
    expect(finados.textContent).toContain('02/11/2026 seg');
    expect(finados.textContent).toContain('Calculado');
    const carnaval = el.querySelector('[data-testid="feriado-2026-02-16"]')!;
    expect(carnaval.textContent).toContain('Ponto facultativo');
    expect(el.querySelector('[data-testid="ferias-2026-12-21"]')?.textContent).toContain(
      '21/12/2026 a 23/12/2026',
    );
  });

  it('incluir feriado grava, mostra o resumo e recarrega lista e painel (RF26)', async () => {
    const { api, store, preencher, enviar } = await montar();
    await preencher('feriado-data', '2026-11-03');
    await preencher('feriado-motivo', 'Ponte');
    await enviar('form-feriado');
    expect(api.salvarFeriado).toHaveBeenCalledWith(
      expect.objectContaining({ id: 0, data: '2026-11-03', motivo: 'Ponte', repete: false }),
    );
    expect(document.body.textContent).toContain('Feriado incluído: 1 dia preenchido');
    expect(store.recarregarPainel).toHaveBeenCalled();
    expect(api.abaFeriados).toHaveBeenCalledTimes(2);
  });

  it('erro do Go aparece na aba e o formulário fica preenchido', async () => {
    const api = apiFalsa();
    api.salvarFeriado.mockRejectedValueOnce(
      new Error('já existe feriado nesta data: Finados (02/11/2026)'),
    );
    const { el, preencher, enviar } = await montar(api);
    await preencher('feriado-data', '2026-11-02');
    await preencher('feriado-motivo', 'Outro');
    await enviar('form-feriado');
    expect(textoDoToast()).toContain('já existe feriado nesta data');
    expect(el.querySelector<HTMLInputElement>('[data-testid="feriado-motivo"]')!.value).toBe(
      'Outro',
    );
  });

  it('editar carrega o feriado no formulário e excluir pede confirmação', async () => {
    const { fixture, el, api, botao } = await montar();
    botao('Editar Finados').click();
    fixture.detectChanges();
    await fixture.whenStable();
    expect(el.querySelector<HTMLInputElement>('[data-testid="feriado-motivo"]')!.value).toBe(
      'Finados',
    );
    botao('Excluir Finados').click();
    await vi.waitFor(() =>
      expect(document.querySelector('ts-confirm-dialog')?.textContent).toContain(
        'deixa de valer em 2026',
      ),
    );
    botao('Excluir', 'ts-confirm-dialog').click();
    await vi.waitFor(() => expect(api.excluirFeriado).toHaveBeenCalledWith(2));
  });

  it('férias com dias não alterados listam as datas no aviso', async () => {
    const { api, preencher, enviar } = await montar();
    await preencher('ferias-inicio', '2026-12-21');
    await preencher('ferias-fim', '2026-12-24');
    await preencher('ferias-observacao', 'Viagem');
    await enviar('form-ferias');
    expect(api.salvarFerias).toHaveBeenCalledWith(
      expect.objectContaining({ inicio: '2026-12-21', fim: '2026-12-24', observacao: 'Viagem' }),
    );
    expect(document.body.textContent).toContain(
      'Férias incluídas: 2 dias preenchidos; 1 dia com lançamento não alterado (22/12/2026)',
    );
  });

  it('férias acima de 30 dias pedem confirmação com os dias úteis (P34)', async () => {
    const { api, preencher, enviar, botao } = await montar();
    await preencher('ferias-inicio', '2027-01-04');
    await preencher('ferias-fim', '2027-02-12');
    void enviar('form-ferias');
    await vi.waitFor(() =>
      expect(document.querySelector('ts-confirm-dialog')?.textContent).toContain(
        'Férias de 30 dias úteis (04/01/2027 a 12/02/2027)',
      ),
    );
    botao('Cancelar', 'ts-confirm-dialog').click();
    await esperar(50);
    expect(api.salvarFerias).not.toHaveBeenCalled();
  });

  it('funções de data', () => {
    expect(diaDaSemana('2026-11-02')).toBe('seg');
    expect(diaDaSemana('2026-11-15')).toBe('dom');
    expect(diasCorridos('2026-12-21', '2026-12-23')).toBe(3);
    expect(diasUteis('2026-12-18', '2026-12-21')).toBe(2);
  });
});
