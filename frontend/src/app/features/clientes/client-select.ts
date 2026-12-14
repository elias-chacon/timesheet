import { ChangeDetectionStrategy, Component, input, output, viewChild } from '@angular/core';
import { MatSelect, MatSelectModule } from '@angular/material/select';

import { Cliente } from '../../core/timesheet-api';

/** Valor da opção "Gerenciar clientes…" (IDs do banco começam em 1). */
const GERENCIAR = 0;

/**
 * Combobox do cliente no topo do dashboard (RF21), com "Gerenciar clientes…"
 * no fim, que abre o diálogo Clientes sem trocar a seleção.
 */
@Component({
  selector: 'app-client-select',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MatSelectModule],
  template: `
    <mat-select
      [value]="selecionado()"
      (selectionChange)="escolher($event.value)"
      aria-label="Cliente"
      panelWidth="auto"
      data-testid="cliente"
    >
      @for (c of clientes(); track c.id) {
        <mat-option [value]="c.id">{{ c.nome }}</mat-option>
      }
      <mat-option [value]="gerenciar" class="gerenciar">Gerenciar clientes…</mat-option>
    </mat-select>
  `,
  styles: `
    :host {
      display: block;
      flex: none;
      width: 200px;
    }
    mat-select {
      box-sizing: border-box;
      padding: 6px 12px;
      border: 1px solid var(--ts-border);
      border-radius: var(--ts-radius-sm);
      background: var(--ts-surface);
    }
    .gerenciar {
      border-top: 1px solid var(--ts-border);
      color: var(--ts-blue-600);
    }
  `,
})
export class ClientSelectComponent {
  readonly clientes = input.required<readonly Cliente[]>();
  readonly selecionado = input<number | null>(null);
  readonly selecionar = output<number>();
  readonly gerenciarClientes = output<void>();

  protected readonly gerenciar = GERENCIAR;
  private readonly select = viewChild.required(MatSelect);

  protected escolher(valor: number): void {
    if (valor !== GERENCIAR) {
      this.selecionar.emit(valor);
      return;
    }
    // A opção de gerenciar não é um cliente: o combobox volta ao selecionado.
    this.select().value = this.selecionado();
    this.gerenciarClientes.emit();
  }
}
