import { TestBed } from '@angular/core/testing';

import { TimesheetApi } from '../../core/timesheet-api';
import { apiFalsa, linha, painel } from '../../testing/painel-fixture';
import { PeriodStore } from './period-store';

function criar(api = apiFalsa()) {
  TestBed.configureTestingModule({ providers: [{ provide: TimesheetApi, useValue: api }] });
  return { store: TestBed.inject(PeriodStore), api };
}

describe('PeriodStore', () => {
  it('não recarrega o período já selecionado', async () => {
    const { store, api } = criar();
    await store.carregar();
    await store.selecionar(1);
    expect(api.painel).toHaveBeenCalledTimes(1);
    expect(store.selecionadaId()).toBe(1);
  });

  it('salva linha, divide dia e exclui linha com o painel que volta do Go', async () => {
    const { store, api } = criar();
    const dividido = painel({ linhas: [linha({ id: 1 }), linha({ id: 9, ordem: 2 })] });
    api.dividirDia.mockResolvedValue(dividido);
    await store.carregar();

    await store.dividirDia(1);
    expect(store.painel()?.linhas.length).toBe(2);

    await store.excluirLinha(9);
    expect(api.excluirLinha).toHaveBeenCalledWith(9);

    await store.salvarLinha(linha({ id: 1, tarefa: 'x' }));
    expect(api.salvarLinha).toHaveBeenCalledWith(expect.objectContaining({ id: 1, tarefa: 'x' }));
    expect(store.painel()?.linhas.length).toBe(4);
  });

  it('volta a não carregar mesmo se o backend falhar', async () => {
    const api = apiFalsa();
    api.planilhas.mockRejectedValue(new Error('banco fechado'));
    const { store } = criar(api);
    await expect(store.carregar()).rejects.toThrow('banco fechado');
    expect(store.carregando()).toBe(false);
  });
});
