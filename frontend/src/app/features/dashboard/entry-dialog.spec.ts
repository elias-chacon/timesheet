import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialog, MatDialogRef } from '@angular/material/dialog';
import { of } from 'rxjs';

import { TimesheetApi } from '../../core/timesheet-api';
import { apiFalsa, linha, painel, situacaoJira, sugestoes } from '../../testing/painel-fixture';
import { JiraTokenHelpDialogComponent } from '../jira/jira-token-help-dialog';
import { EntryDialogComponent, filtrarSugestoes } from './entry-dialog';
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
      {
        provide: MAT_DIALOG_DATA,
        useValue: linha({ id: 4, data: '2026-10-20', dia: 'ter', ticket: 'PROJ-7' }),
      },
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
  return [...el.querySelectorAll('button')].find(
    (b) => b.textContent?.trim() === texto,
  ) as HTMLButtonElement;
}

describe('EntryDialogComponent', () => {
  it('mostra data, horas calculadas e o motivo vindos do Go', async () => {
    const { el, api } = await montar();
    expect(api.previaHoras).toHaveBeenCalledWith(
      expect.objectContaining({ id: 4, ticket: 'PROJ-7' }),
    );
    expect(el.querySelector('[data-testid="subtitulo"]')?.textContent).toContain('ter, 20/10/2026');
    const calculo = el.querySelector('[data-testid="horas-calculadas"]')?.textContent ?? '';
    expect(calculo).toContain('08:00');
    expect(calculo).toContain('8h ÷ 1 linha no dia, sem ajuste');
  });

  it('ajuste inválido mostra o erro no campo e bloqueia Salvar (RN03)', async () => {
    const api = apiFalsa();
    const { fixture, el, comp } = await montar({ api });
    api.previaHoras.mockResolvedValue({
      horas: '',
      motivo: '',
      erroAjuste: 'ajuste inválido: use sinal',
    });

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

  it('única linha do dia: confirma como limpar e fecha como limpo (RN25)', async () => {
    const { el, api, ref, abrir } = await montar();
    botao(el, 'Excluir linha').click();
    await vi.waitFor(() => expect(ref.close).toHaveBeenCalledWith('limpo'));
    expect(api.excluirLinha).toHaveBeenCalledWith(4);
    const confirmacao = (abrir.mock.calls[0] as unknown[])[1] as {
      data: { titulo: string; mensagem: string; confirmar: string };
    };
    expect(confirmacao.data.titulo).toBe('Limpar linha');
    expect(confirmacao.data.mensagem).toContain('única linha de 20/10/2026');
    expect(confirmacao.data.confirmar).toBe('Limpar');
  });

  it('dia com mais de uma linha: confirma e fecha como excluído', async () => {
    const api = apiFalsa();
    api.painel.mockResolvedValue(
      painel({
        linhas: [
          linha({ id: 4, data: '2026-10-20', dia: 'ter', ticket: 'PROJ-7' }),
          linha({ id: 5, data: '2026-10-20', dia: 'ter' }),
        ],
      }),
    );
    const { el, ref, abrir } = await montar({ api });
    botao(el, 'Excluir linha').click();
    await vi.waitFor(() => expect(ref.close).toHaveBeenCalledWith('excluido'));
    const confirmacao = (abrir.mock.calls[0] as unknown[])[1] as {
      data: { titulo: string; confirmar: string };
    };
    expect(confirmacao.data.titulo).toBe('Excluir linha');
    expect(confirmacao.data.confirmar).toBe('Excluir');
  });

  it('erro do Go ao excluir mostra o motivo e não fecha', async () => {
    const api = apiFalsa();
    api.excluirLinha.mockRejectedValue(new Error('o dia precisa de ao menos uma linha'));
    const { fixture, el, ref } = await montar({ api });

    botao(el, 'Excluir linha').click();
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(el.querySelector('[role="alert"]')).not.toBeNull();
    });

    expect(el.querySelector('[role="alert"]')?.textContent).toContain(
      'o dia precisa de ao menos uma linha',
    );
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
    expect(el.querySelector('[data-testid="editar-projetos"]')!.textContent).toContain(
      'Editar lista',
    );
  });

  describe('sugestões do Ticket (RF19, RN21)', () => {
    function abrirLista(el: HTMLElement, fixture: { detectChanges(): void }, texto?: string) {
      const campo = el.querySelector('[data-testid="ticket"]') as HTMLInputElement;
      campo.focus();
      if (texto !== undefined) {
        campo.value = texto;
        campo.dispatchEvent(new Event('input'));
      }
      campo.dispatchEvent(new Event('focusin'));
      fixture.detectChanges();
    }
    const opcoes = () => [...document.querySelectorAll<HTMLElement>('mat-option')];
    const grupos = () =>
      [...document.querySelectorAll('mat-optgroup')].map((g) => g.getAttribute('label'));

    it('carrega a guardada na hora e depois pede a consulta sem forçar', async () => {
      const { api, el } = await montar();
      expect(api.sugestoes).toHaveBeenCalled();
      await vi.waitFor(() => expect(api.atualizarSugestoes).toHaveBeenCalledWith(false));
      expect(el.querySelector('[data-testid="situacao-jira"]')?.textContent).toContain('Conectado');
    });

    it('grupos Jira e Recentes; escolher preenche Ticket, Atividade e Projeto/Sistema (RN18, RN19)', async () => {
      const { el, fixture, comp } = await montar();
      await fixture.whenStable();
      comp.form.controls['ticket'].setValue('');
      abrirLista(el, fixture, '');
      await vi.waitFor(() => {
        fixture.detectChanges();
        expect(opcoes().length).toBe(3);
      });
      expect(grupos()).toEqual(['Jira', 'Recentes']);
      expect(opcoes()[0].textContent).toContain('ABC-1');
      expect(opcoes()[0].textContent).toContain('Em andamento');

      opcoes()
        .find((o) => o.textContent?.includes('ABC-2'))!
        .click();
      fixture.detectChanges();
      expect(comp.form.controls['ticket'].value).toBe('ABC-2');
      expect(comp.form.controls['atividade'].value).toBe('Revisar XYZ');
      expect(comp.form.controls['projetoSistema'].value).toBe('XYZ');
    });

    it('digitar filtra; sem sugestão o campo continua livre e salva (RN21)', async () => {
      const { el, fixture, comp, api, ref } = await montar();
      abrirLista(el, fixture, 'relat');
      await vi.waitFor(() => {
        fixture.detectChanges();
        expect(opcoes().map((o) => o.textContent?.trim().slice(0, 5))).toEqual(['ABC-1']);
      });
      abrirLista(el, fixture, 'ABC-999');
      fixture.detectChanges();
      expect(opcoes()).toEqual([]);
      comp.form.controls['atividade'].setValue('Reunião');
      (el.querySelector('form') as HTMLFormElement).dispatchEvent(new Event('submit'));
      await vi.waitFor(() => expect(ref.close).toHaveBeenCalledWith('salvo'));
      expect(api.salvarLinha).toHaveBeenCalledWith(
        expect.objectContaining({ ticket: 'ABC-999', atividade: 'Reunião' }),
      );
    });

    it('filtrarSugestoes busca na chave, no resumo e na atividade', () => {
      const lista = sugestoes().jira;
      expect(filtrarSugestoes(lista, '  ')).toBe(lista);
      expect(filtrarSugestoes(lista, 'abc-2').map((s) => s.ticket)).toEqual(['ABC-2']);
      expect(filtrarSugestoes(lista, 'XYZ').map((s) => s.ticket)).toEqual(['ABC-2']);
    });

    it('Atualizar força a consulta e mostra "Consultando" enquanto espera', async () => {
      const api = apiFalsa();
      const { el, fixture } = await montar({ api });
      await vi.waitFor(() => expect(api.atualizarSugestoes).toHaveBeenCalledTimes(1));
      let responder: (v: unknown) => void = () => undefined;
      api.atualizarSugestoes.mockImplementationOnce(() => new Promise((r) => (responder = r)));
      (el.querySelector('[data-testid="atualizar-sugestoes"]') as HTMLButtonElement).click();
      fixture.detectChanges();
      expect(api.atualizarSugestoes).toHaveBeenLastCalledWith(true);
      expect(el.querySelector('[data-testid="situacao-jira"]')?.textContent).toContain(
        'Consultando',
      );
      expect(
        (el.querySelector('[data-testid="atualizar-sugestoes"]') as HTMLButtonElement).disabled,
      ).toBe(true);
      responder(sugestoes({ situacao: situacaoJira({ estado: 'sem-resposta' }) }));
      await vi.waitFor(() => {
        fixture.detectChanges();
        expect(el.querySelector('[data-testid="situacao-jira"]')?.textContent).toContain(
          'Jira sem resposta',
        );
      });
    });

    it('token expirado na lista abre a ajuda sem fechar a edição (RF20)', async () => {
      const api = apiFalsa();
      const expirado = sugestoes({ situacao: situacaoJira({ estado: 'token-invalido' }) });
      api.sugestoes.mockResolvedValue(expirado);
      api.atualizarSugestoes.mockResolvedValue(expirado);
      const { el, fixture, abrir, ref } = await montar({ api });
      await vi.waitFor(() => {
        fixture.detectChanges();
        expect(el.querySelector('button[data-testid="situacao-jira"]')).not.toBeNull();
      });
      (el.querySelector('button[data-testid="situacao-jira"]') as HTMLButtonElement).click();
      expect(abrir).toHaveBeenCalledWith(JiraTokenHelpDialogComponent, expect.anything());
      expect(ref.close).not.toHaveBeenCalled();
    });

    it('falha do Jira nunca trava a tela (RN21)', async () => {
      const api = apiFalsa();
      api.sugestoes.mockRejectedValueOnce(new Error('banco fechado'));
      const { el } = await montar({ api });
      expect(api.atualizarSugestoes).not.toHaveBeenCalled();
      expect(el.querySelector('[data-testid="situacao-jira"]')?.textContent).toContain(
        'Não configurado',
      );
      expect(el.querySelector('[role="alert"]')).toBeNull();

      TestBed.resetTestingModule();
      const outra = apiFalsa();
      outra.atualizarSugestoes.mockRejectedValueOnce(new Error('rede'));
      const tela = await montar({ api: outra });
      await vi.waitFor(() => expect(outra.atualizarSugestoes).toHaveBeenCalled());
      tela.fixture.detectChanges();
      expect(tela.el.querySelector('[data-testid="situacao-jira"]')?.textContent).toContain(
        'Conectado',
      );
    });
  });
});
