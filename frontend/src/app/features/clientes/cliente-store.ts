import { Injectable, computed, inject, signal } from '@angular/core';

import { Cliente, Clientes, TimesheetApi } from '../../core/timesheet-api';
import { PeriodStore } from '../dashboard/period-store';

/**
 * Cliente selecionado e a lista (RF21). Trocar de cliente recarrega o
 * dashboard: planilhas, Projetos/Sistemas e o resto passam a ser do novo (RN27).
 */
@Injectable({ providedIn: 'root' })
export class ClienteStore {
  private readonly api = inject(TimesheetApi);
  private readonly periodos = inject(PeriodStore);

  readonly clientes = signal<Cliente[]>([]);
  readonly selecionado = signal<number | null>(null);
  readonly nomeSelecionado = computed(
    () => this.clientes().find((c) => c.id === this.selecionado())?.nome ?? '',
  );
  /** Com um cliente só, a tela não precisa dizer de qual cliente é cada coisa. */
  readonly varios = computed(() => this.clientes().length > 1);

  async carregar(): Promise<void> {
    this.aplicar(await this.api.clientes());
  }

  /** Troca o cliente e recarrega o dashboard; o mesmo cliente não faz nada. */
  async selecionar(id: number): Promise<void> {
    if (id === this.selecionado()) {
      return;
    }
    this.aplicar(await this.api.selecionarCliente(id));
    await this.periodos.carregar();
  }

  /** Lista que o Go devolveu depois de incluir, renomear ou excluir; recarrega o dashboard se o selecionado mudou. */
  async atualizado(c: Clientes): Promise<void> {
    const antes = this.selecionado();
    this.aplicar(c);
    if (antes !== c.selecionado) {
      await this.periodos.carregar();
    }
  }

  private aplicar(c: Clientes): void {
    this.clientes.set(c.clientes);
    this.selecionado.set(c.selecionado);
  }
}
