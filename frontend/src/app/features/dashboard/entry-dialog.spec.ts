import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialog, MatDialogRef } from '@angular/material/dialog';
import { of } from 'rxjs';

import { TimesheetApi } from '../../core/timesheet-api';
import { apiFalsa, linha } from '../../testing/painel-fixture';
import { EntryDialogComponent } from './entry-dialog';
import { PeriodStore } from './period-store';
import { ProjetosDialogComponent } from './projetos-dialog';

const esperar = (ms: number) => new Promise((r) => setTimeout(r, ms));

/** Acesso de teste ao formulário protegido do diálogo. */
interface Formulario {
  form: {
    controls: Record<string, { setValue(v: string): void; value: string }>;
    markAsDirty(): void;
  };
}

async function montar(opcoes: { confirma?: boolean; api?: ReturnType<typeof apiFalsa> } = {}) {
  const api = opcoes.api ?? apiFalsa();
  const ref = { close: vi.fn() };
  TestBed.configureTestingModule({
    imports: [EntryDialogComponent],
    providers: [
      { provide: TimesheetApi, useValue: api },
      { provide: MAT_DIALOG_DATA, useValue: linha({ id: 4, data: '2026-10-20', dia: 'ter', ticket: 'PROJ-7' }) },
      { provide: MatDialogRef, useValue: ref },
    ],
  });
  // MatDialogModule do componente fornece o MatDialog real; sobrescreve em todo injetor.
  const abrir = vi.fn(() => ({ afterClosed: () => of(opcoes.confirma ?? true) }));
  TestBed.overrideProvider(MatDialog, { useValue: { open: abrir } });
  await TestBed.inject(PeriodStore).carregar();
  const fixture = TestBed.createComponent(EntryDialogComponent);
  fixture.detectChanges();
  await esperar(0);
  await fixture.whenStable();
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  const comp = fixture.componentInstance as unknown as Formulario;
  return { fixture, api, ref, el, comp, abrir };
}

function botao(el: HTMLElement, texto: string): HTMLButtonElement {
  return [...el.querySelectorAll('button')].find((b) => b.textContent?.trim() === texto) as HTMLButtonElement;
}

describe('EntryDialogComponent', () => {
  it('mostra data, horas calculadas e o motivo vindos do Go', async () => {
    const { el, api } = await montar();
    expect(api.previaHoras).toHaveBeenCalledWith(expect.objectContaining({ id: 4, ticket: 'PROJ-7' }));
    expect(el.querySelector('[data-testid="subtitulo"]')?.textContent).toContain('ter, 20/10/2026');
    const calculo = el.querySelector('[data-testid="horas-calculadas"]')?.textContent ?? '';
    expect(calculo).toContain('08:00');
    expect(calculo).toContain('8h ÷ 1 linha no dia, sem ajuste');
  });

  it('ajuste inválido mostra o erro no campo e bloqueia Salvar (RN03)', async () => {
    const api = apiFalsa();
    const { fixture, el, comp } = await montar({ api });
    api.previaHoras.mockResolvedValue({ horas: '', motivo: '', erroAjuste: 'ajuste inválido: use sinal' });

    comp.form.controls['ajuste'].setValue('1h');
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(el.textContent).toContain('ajuste inválido: use sinal'); // depois do debounce da prévia
    });
    expect(botao(el, 'Salvar').disabled).toBe(true);
  });

  it('escolher ausência preenche a atividade e "Nenhuma" limpa (RN04)', async () => {
    const { comp } = await montar();
    comp.form.controls['ausencia'].setValue('Feriado');
    expect(comp.form.controls['atividade'].value).toBe('Feriado');
    comp.form.controls['ausencia'].setValue('');
    expect(comp.form.controls['atividade'].value).toBe('');

    comp.form.controls['atividade'].setValue('férias');
    expect(comp.form.controls['ausencia'].value).toBe('Férias');
  });

  it('salva todos os campos e fecha como salvo', async () => {
    const { fixture, el, api, ref, comp } = await montar();
    comp.form.controls['elementoPep'].setValue('PEP-1');
    comp.form.controls['tarefa'].setValue('Testes');
    fixture.detectChanges();

    botao(el, 'Salvar').click();
    await vi.waitFor(() => expect(ref.close).toHaveBeenCalled());

    expect(api.salvarLinha).toHaveBeenCalledWith(
      expect.objectContaining({ id: 4, ticket: 'PROJ-7', elementoPep: 'PEP-1', tarefa: 'Testes' }),
    );
    expect(api.salvarLinha.mock.calls[0][0]).toHaveProperty('ausencia', false);
    expect(ref.close).toHaveBeenCalledWith('salvo');
  });

  it('Dividir dia salva o que mudou antes de dividir', async () => {
    const { el, api, ref, comp } = await montar();
    comp.form.controls['tarefa'].setValue('parte 1');
    comp.form.markAsDirty();

    botao(el, 'Dividir dia').click();
    await vi.waitFor(() => expect(ref.close).toHaveBeenCalled());

    expect(api.salvarLinha).toHaveBeenCalled();
    expect(api.dividirDia).toHaveBeenCalledWith(4);
    expect(ref.close).toHaveBeenCalledWith('dividido');
  });

  it('exclusão recusada pelo Go mostra o motivo e não fecha (RN25)', async () => {
    const api = apiFalsa();
    api.excluirLinha.mockRejectedValue(new Error('o dia precisa de ao menos uma linha'));
    const { fixture, el, ref } = await montar({ api });

    botao(el, 'Excluir linha').click();
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(el.querySelector('[role="alert"]')).not.toBeNull();
    });

    expect(el.querySelector('[role="alert"]')?.textContent).toContain('o dia precisa de ao menos uma linha');
    expect(ref.close).not.toHaveBeenCalled();
  });

  it('não exclui sem confirmação', async () => {
    const { fixture, el, api, ref } = await montar({ confirma: false });
    botao(el, 'Excluir linha').click();
    await esperar(10);
    await fixture.whenStable();
    expect(api.excluirLinha).not.toHaveBeenCalled();
    expect(ref.close).not.toHaveBeenCalled();
  });

  it('abre o cadastro de Projetos/Sistemas e mantém o escolhido nas opções se sair da lista', async () => {
    const { fixture, el, comp, abrir } = await montar();
    el.querySelector<HTMLButtonElement>('[data-testid="editar-projetos"]')!.click();
    expect(abrir).toHaveBeenCalledWith(ProjetosDialogComponent, expect.anything());

    comp.form.controls['projetoSistema'].setValue('ABC');
    TestBed.inject(PeriodStore).projetosSistemas.set(['XYZ']);
    fixture.detectChanges();
    const opcoes = (fixture.componentInstance as unknown as { projetos(): string[] }).projetos();
    expect(opcoes).toEqual(['ABC', 'XYZ']);
    expect(el.querySelector('[data-testid="editar-projetos"]')!.textContent).toContain('Editar lista');
  });
});
