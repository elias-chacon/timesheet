import { TestBed } from '@angular/core/testing';
import { MatDialogRef } from '@angular/material/dialog';

import { TimesheetApi } from '../../core/timesheet-api';
import { apiFalsa } from '../../testing/painel-fixture';
import { PeriodStore } from './period-store';
import { ProjetosDialogComponent } from './projetos-dialog';
import { textoDoToast } from '../../testing/toast';

async function montar(api = apiFalsa()) {
  const ref = { close: vi.fn() };
  TestBed.configureTestingModule({
    imports: [ProjetosDialogComponent],
    providers: [
      { provide: TimesheetApi, useValue: api },
      { provide: MatDialogRef, useValue: ref },
    ],
  });
  const store = TestBed.inject(PeriodStore);
  await store.carregar();
  const fixture = TestBed.createComponent(ProjetosDialogComponent);
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  const botao = (texto: string) =>
    [...el.querySelectorAll('button')].find((b) => b.textContent?.trim() === texto)!;
  return { fixture, el, api, ref, store, botao };
}

describe('ProjetosDialogComponent', () => {
  it('edita a lista do store e grava no Go ao salvar', async () => {
    const { fixture, el, api, ref, store, botao } = await montar();
    expect([...el.querySelectorAll<HTMLInputElement>('.nome')].map((i) => i.value)).toEqual([
      'ABC',
      'XYZ',
    ]);
    el.querySelector<HTMLButtonElement>('button[aria-label="Remover ABC"]')!.click();
    fixture.detectChanges();
    expect(store.projetosSistemas()).toEqual(['ABC', 'XYZ']); // só muda ao salvar

    botao('Salvar lista').click();
    await vi.waitFor(() => expect(ref.close).toHaveBeenCalledWith(true));
    expect(api.salvarProjetosSistemas).toHaveBeenCalledWith(['XYZ']);
    expect(store.projetosSistemas()).toEqual(['XYZ']);
  });

  it('mostra a recusa do Go sem fechar', async () => {
    const api = apiFalsa();
    api.salvarProjetosSistemas.mockRejectedValue(new Error('Projeto/Sistema repetido'));
    const { fixture, el, ref, botao } = await montar(api);
    botao('Salvar lista').click();
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(textoDoToast()).toContain('repetido');
    });
    expect(ref.close).not.toHaveBeenCalled();
  });
});
