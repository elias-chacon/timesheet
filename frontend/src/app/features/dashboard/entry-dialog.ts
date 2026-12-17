import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { takeUntilDestroyed, toSignal } from '@angular/core/rxjs-interop';
import { FormBuilder, ReactiveFormsModule, Validators } from '@angular/forms';
import { MatAutocompleteModule } from '@angular/material/autocomplete';
import { MatOptionSelectionChange } from '@angular/material/core';
import { MatButtonModule } from '@angular/material/button';
import {
  MAT_DIALOG_DATA,
  MatDialog,
  MatDialogModule,
  MatDialogRef,
} from '@angular/material/dialog';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';
import { MatSelectModule } from '@angular/material/select';
import { debounceTime, from, map, merge, startWith, switchMap } from 'rxjs';

import {
  Linha,
  PreviaHoras,
  SugestaoTicket,
  Sugestoes,
  TimesheetApi,
  mensagemDeErro,
} from '../../core/timesheet-api';
import { Toast } from '../../core/toast';
import { dataBr } from '../../shared/ui/date-br.pipe';
import { confirmar } from '../../shared/ui/ts-confirm-dialog';
import { TsStatusChipComponent } from '../../shared/ui/ts-status-chip';
import { JiraStatusBadgeComponent } from '../jira/jira-status-badge';
import { PeriodStore } from './period-store';
import { ProjetosDialogComponent } from './projetos-dialog';

/** Como o diálogo terminou; undefined = cancelado. */
export type ResultadoEdicao = 'salvo' | 'dividido' | 'excluido' | 'limpo';

/** Sugestões do Ticket que contêm o texto digitado (chave, resumo ou atividade). */
export function filtrarSugestoes(lista: SugestaoTicket[], texto: string): SugestaoTicket[] {
  const busca = texto.trim().toLowerCase();
  if (!busca) {
    return lista;
  }
  return lista.filter((s) =>
    `${s.ticket} ${s.resumo} ${s.atividade}`.toLowerCase().includes(busca),
  );
}

/** Atraso para pedir a prévia de horas enquanto digita. */
const ATRASO_PREVIA_MS = 250;

/**
 * Tela detalhada da linha (RF06): todos os campos, horas calculadas com o
 * motivo (vindas do Go, DT-05), Dividir dia e Excluir linha (RN25). Ticket
 * com sugestões do Jira e Recentes (RF19); tudo continua livre para digitar (RN21).
 */
@Component({
  selector: 'app-entry-dialog',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    ReactiveFormsModule,
    MatAutocompleteModule,
    MatDialogModule,
    MatButtonModule,
    MatFormFieldModule,
    MatInputModule,
    MatSelectModule,
    TsStatusChipComponent,
    JiraStatusBadgeComponent,
  ],
  templateUrl: './entry-dialog.html',
  styleUrl: './entry-dialog.scss',
})
export class EntryDialogComponent {
  protected readonly linha = inject<Linha>(MAT_DIALOG_DATA);
  private readonly toast = inject(Toast);
  protected readonly store = inject(PeriodStore);
  private readonly api = inject(TimesheetApi);
  private readonly ref = inject<MatDialogRef<EntryDialogComponent, ResultadoEdicao>>(MatDialogRef);
  private readonly dialog = inject(MatDialog);

  protected readonly form = inject(FormBuilder).nonNullable.group({
    ajuste: [this.linha.ajuste],
    projetoSistema: [this.linha.projetoSistema],
    ticket: [this.linha.ticket, Validators.maxLength(50)],
    elementoPep: [this.linha.elementoPep],
    ausencia: [this.linha.ausencia ? this.linha.atividade : ''],
    atividade: [this.linha.atividade],
    tarefa: [this.linha.tarefa, Validators.maxLength(2000)],
  });

  /** Sugestões do Ticket: a guardada vem na hora; a consulta ao Jira, depois (RN21). */
  protected readonly sugestoes = signal<Sugestoes | null>(null);
  protected readonly consultando = signal(false);
  private readonly ticketAtual = toSignal(this.form.controls.ticket.valueChanges, {
    initialValue: this.linha.ticket,
  });
  protected readonly sugestoesJira = computed(() =>
    filtrarSugestoes(this.sugestoes()?.jira ?? [], this.ticketAtual()),
  );
  protected readonly sugestoesRecentes = computed(() =>
    filtrarSugestoes(this.sugestoes()?.recentes ?? [], this.ticketAtual()),
  );
  protected readonly situacaoJira = computed(() => {
    const s = this.sugestoes()?.situacao ?? {
      estado: 'nao-configurado',
      em: '',
      ultimaBoa: '',
      detalhe: '',
    };
    return this.consultando() ? { ...s, estado: 'consultando' } : s;
  });

  protected readonly previa = signal<PreviaHoras | null>(null);
  protected readonly ocupado = signal(false);
  protected readonly erro = signal('');

  protected readonly data = dataBr(this.linha.data);
  /** Linhas gravadas na data desta linha, na ordem do painel. */
  private readonly doDia = computed(() =>
    (this.store.painel()?.linhas ?? []).filter((l) => l.data === this.linha.data),
  );
  /** Única linha do dia: excluir limpa os campos, porque o dia não some da planilha (RN25). */
  protected readonly unicaDoDia = computed(() => this.doDia().length <= 1);
  protected readonly subtitulo = computed(() => {
    const doDia = this.doDia();
    const posicao = doDia.findIndex((l) => l.id === this.linha.id) + 1;
    const base = `${this.linha.dia}, ${this.data}`;
    return doDia.length > 1 && posicao > 0 ? `${base} · linha ${posicao} de ${doDia.length}` : base;
  });
  private readonly projetoAtual = toSignal(this.form.controls.projetoSistema.valueChanges, {
    initialValue: this.linha.projetoSistema,
  });
  /** Projeto/Sistema escolhido continua na lista mesmo se saiu do cadastro. */
  protected readonly projetos = computed(() => {
    const lista = this.store.projetosSistemas();
    const atual = this.projetoAtual();
    return atual && !lista.includes(atual) ? [atual, ...lista] : lista;
  });

  constructor() {
    const { ticket, ajuste, ausencia, atividade } = this.form.controls;
    void this.carregarSugestoes();

    merge(ticket.valueChanges, ajuste.valueChanges)
      .pipe(
        debounceTime(ATRASO_PREVIA_MS),
        startWith(null),
        map(() => this.linhaDoFormulario()),
        switchMap((linha) => from(this.api.previaHoras(linha))),
        takeUntilDestroyed(),
      )
      .subscribe({
        next: (previa) => this.aplicarPrevia(previa),
        error: (e: unknown) => this.erro.set(mensagemDeErro(e)),
      });

    // Escolher uma ausência preenche a Atividade; "Nenhuma" limpa uma ausência anterior.
    ausencia.valueChanges.pipe(takeUntilDestroyed()).subscribe((valor) => {
      if (valor) {
        atividade.setValue(valor, { emitEvent: false });
      } else if (this.ehAusencia(atividade.value)) {
        atividade.setValue('', { emitEvent: false });
      }
    });
    atividade.valueChanges.pipe(takeUntilDestroyed()).subscribe((valor) => {
      const ausenciaDigitada = this.store
        .ausencias()
        .find((a) => a.toLowerCase() === valor.trim().toLowerCase());
      ausencia.setValue(ausenciaDigitada ?? '', { emitEvent: false });
    });
  }

  /** Guardadas na hora; depois o Go consulta o Jira se a última tem mais de 15 min. Falha não trava (RN21). */
  private async carregarSugestoes(): Promise<void> {
    try {
      this.sugestoes.set(await this.api.sugestoes());
    } catch {
      return;
    }
    await this.atualizarSugestoes(false);
  }

  /** "Atualizar": consulta o Jira agora (limite de 5 s no Go). */
  protected async atualizarSugestoes(forcar = true): Promise<void> {
    if (this.consultando()) {
      return;
    }
    this.consultando.set(true);
    try {
      this.sugestoes.set(await this.api.atualizarSugestoes(forcar));
    } catch {
      // A guardada continua na tela; o Ticket segue livre (RN21).
    } finally {
      this.consultando.set(false);
    }
  }

  /** Escolher uma sugestão preenche Atividade (RN19) e Projeto/Sistema quando houver (RN18). */
  protected escolherSugestao(evento: MatOptionSelectionChange, s: SugestaoTicket): void {
    if (!evento.isUserInput || !evento.source.selected) {
      return;
    }
    const { ticket, atividade, projetoSistema } = this.form.controls;
    ticket.setValue(s.ticket);
    if (s.atividade) {
      atividade.setValue(s.atividade);
    }
    if (s.projetoSistema) {
      projetoSistema.setValue(s.projetoSistema);
    }
    this.form.markAsDirty();
  }

  /** Cadastro de Projetos/Sistemas sem sair da linha; as opções do campo se atualizam. */
  protected editarProjetos(): void {
    this.dialog.open(ProjetosDialogComponent, { width: '520px', maxWidth: 'calc(100vw - 32px)' });
  }

  protected salvarEFechar(): void {
    this.executar(async () => {
      await this.salvar();
      this.ref.close('salvo');
    });
  }

  /** Salva o que mudou e inclui uma linha vazia na mesma data (RF06). */
  protected dividirDia(): void {
    this.executar(async () => {
      if (this.form.dirty) {
        await this.salvar();
      }
      await this.store.dividirDia(this.linha.id);
      this.ref.close('dividido');
    });
  }

  /**
   * Exclui a linha; sendo a única do dia, o Go limpa os campos e salva (RN25),
   * e a confirmação já diz isso.
   */
  protected excluir(): void {
    const unica = this.unicaDoDia();
    this.executar(async () => {
      const ok = await confirmar(this.dialog, {
        titulo: unica ? 'Limpar linha' : 'Excluir linha',
        mensagem: unica
          ? `Esta é a única linha de ${this.data}, e o dia continua na planilha. ` +
            'Limpar os campos e salvar? Não dá para desfazer.'
          : `Excluir esta linha de ${this.data}? Não dá para desfazer.`,
        confirmar: unica ? 'Limpar' : 'Excluir',
        perigo: true,
      });
      if (ok) {
        await this.store.excluirLinha(this.linha.id);
        this.ref.close(unica ? 'limpo' : 'excluido');
      }
    });
  }

  protected readonly podeSalvar = computed(() => !this.ocupado() && !this.previa()?.erroAjuste);

  private async salvar(): Promise<void> {
    if (this.form.invalid || this.previa()?.erroAjuste) {
      this.form.markAllAsTouched();
      throw new Error('Corrija os campos destacados.');
    }
    await this.store.salvarLinha(this.linhaDoFormulario());
    this.form.markAsPristine();
  }

  private async executar(acao: () => Promise<void>): Promise<void> {
    this.ocupado.set(true);
    this.erro.set('');
    try {
      await acao();
    } catch (e) {
      this.toast.erro(e);
    } finally {
      this.ocupado.set(false);
    }
  }

  private aplicarPrevia(previa: PreviaHoras): void {
    this.previa.set(previa);
    const ajuste = this.form.controls.ajuste;
    if (previa.erroAjuste) {
      ajuste.setErrors({ servidor: previa.erroAjuste });
      ajuste.markAsTouched();
    } else if (ajuste.hasError('servidor')) {
      ajuste.setErrors(null);
    }
  }

  private linhaDoFormulario(): Linha {
    const { ausencia: _ausencia, ...campos } = this.form.getRawValue();
    return { ...this.linha, ...campos };
  }

  private ehAusencia(texto: string): boolean {
    return this.store.ausencias().some((a) => a.toLowerCase() === texto.trim().toLowerCase());
  }
}
