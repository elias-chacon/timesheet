import { Injectable, computed, inject, signal } from '@angular/core';

import {
  ConfigPadrao,
  Linha,
  Painel,
  ResumoPlanilha,
  TimesheetApi,
} from '../../core/timesheet-api';

/** Campos que o dashboard edita inline (RF06). */
export type CampoInline = 'projetoSistema' | 'ticket' | 'atividade';

/**
 * Estado do dashboard: lista de períodos, planilha selecionada e seu painel.
 * Horas, situação do dia e indicadores vêm prontos do Go (DT-05).
 */
@Injectable({ providedIn: 'root' })
export class PeriodStore {
  private readonly api = inject(TimesheetApi);

  readonly planilhas = signal<ResumoPlanilha[]>([]);
  readonly painel = signal<Painel | null>(null);
  readonly projetosSistemas = signal<string[]>([]);
  readonly ausencias = signal<string[]>([]);
  readonly carregando = signal(true);
  readonly selecionadaId = computed(() => this.painel()?.planilha.id ?? null);
  readonly semPlanilha = computed(() => !this.carregando() && this.planilhas().length === 0);

  /** Carrega períodos e abre o mais recente (estado Padrão). */
  async carregar(): Promise<void> {
    this.carregando.set(true);
    try {
      const [planilhas, projetos, ausencias] = await Promise.all([
        this.api.planilhas(),
        this.api.projetosSistemas(),
        this.api.ausencias(),
      ]);
      this.planilhas.set(planilhas);
      this.projetosSistemas.set(projetos);
      this.ausencias.set(ausencias);
      this.painel.set(planilhas.length > 0 ? await this.api.painel(planilhas[0].id) : null);
    } finally {
      this.carregando.set(false);
    }
  }

  /** Recarrega o painel aberto (feriados e férias mudaram as linhas, RF26). */
  async recarregarPainel(): Promise<void> {
    const id = this.selecionadaId();
    if (id !== null) {
      this.painel.set(await this.api.painel(id));
    }
  }

  /** Depois de enviar ou marcar como enviada: ✅ no título e no combobox (RF38). */
  async recarregarEnvio(): Promise<void> {
    this.planilhas.set(await this.api.planilhas());
    await this.recarregarPainel();
  }

  /** Troca o período pelo combobox (RF05). */
  async selecionar(id: number): Promise<void> {
    if (id === this.selecionadaId()) {
      return;
    }
    this.carregando.set(true);
    try {
      this.painel.set(await this.api.painel(id));
    } finally {
      this.carregando.set(false);
    }
  }

  /** Abre a planilha pelo ID; recarrega o combobox se ela é nova (lembrete, RN14). */
  async irPara(id: number, recarregarLista = false): Promise<void> {
    if (recarregarLista || !this.planilhas().some((p) => p.id === id)) {
      this.planilhas.set(await this.api.planilhas());
    }
    this.painel.set(await this.api.painel(id));
  }

  /** Cria a planilha do próximo período e a abre (RF02). */
  async novaPlanilha(): Promise<void> {
    const nova = await this.api.novaPlanilha();
    this.planilhas.set(await this.api.planilhas());
    this.painel.set(await this.api.painel(nova.id));
  }

  /** Depois de importar: recarrega períodos e lista e abre a planilha importada mais recente (RF12). */
  async importado(planilhaId: number): Promise<void> {
    const [planilhas, projetos] = await Promise.all([
      this.api.planilhas(),
      this.api.projetosSistemas(),
    ]);
    this.planilhas.set(planilhas);
    this.projetosSistemas.set(projetos);
    this.painel.set(await this.api.painel(planilhaId));
  }

  /** Grava um campo editado inline; o painel volta recalculado. */
  async salvarCampo(linha: Linha, campo: CampoInline, valor: string): Promise<void> {
    this.painel.set(await this.api.salvarLinha({ ...linha, [campo]: valor }));
  }

  /** Grava a linha inteira (tela detalhada). */
  async salvarLinha(linha: Linha): Promise<void> {
    this.painel.set(await this.api.salvarLinha(linha));
  }

  async dividirDia(linhaId: number): Promise<void> {
    this.painel.set(await this.api.dividirDia(linhaId));
  }

  async excluirLinha(linhaId: number): Promise<void> {
    this.painel.set(await this.api.excluirLinha(linhaId));
  }

  /** Grava a lista de Projetos/Sistemas (editor da tela de edição). */
  async salvarProjetosSistemas(nomes: string[]): Promise<void> {
    this.projetosSistemas.set(await this.api.salvarProjetosSistemas(nomes));
  }

  /** Padrão salvo: atualiza a lista e recalcula o painel (a jornada vale para todas as planilhas). */
  async padraoSalvo(config: ConfigPadrao): Promise<void> {
    this.projetosSistemas.set(config.projetosSistemas);
    const id = this.selecionadaId();
    if (id !== null) {
      this.painel.set(await this.api.painel(id));
    }
  }
}
