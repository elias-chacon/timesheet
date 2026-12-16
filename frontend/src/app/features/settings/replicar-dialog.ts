import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatCheckboxModule } from '@angular/material/checkbox';
import {
  MAT_DIALOG_DATA,
  MatDialog,
  MatDialogModule,
  MatDialogRef,
} from '@angular/material/dialog';
import { firstValueFrom } from 'rxjs';

import { OpcaoReplicacao } from '../../core/timesheet-api';

export interface DadosReplicacao {
  motivo: string;
  edicao: boolean;
  opcoes: OpcaoReplicacao[];
}

/**
 * Modal "Deseja replicar em:" (RF32): um checkbox por outro cliente. Na
 * inclusão vêm desmarcados; na edição, marcados os que já têm o feriado
 * (desmarcar tira dele). Cliente com outro local na data fica desabilitado.
 * Fecha com os IDs marcados (Confirmar), [] (Não replicar) ou sem valor (Esc).
 */
@Component({
  selector: 'app-replicar-dialog',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MatButtonModule, MatCheckboxModule, MatDialogModule],
  template: `
    <h2 mat-dialog-title>Deseja replicar em:</h2>
    <mat-dialog-content>
      <p class="dica">
        {{ dados.motivo }}
        @if (dados.edicao) {
          — a mudança vale em todos os clientes marcados.
        }
      </p>
      @for (o of dados.opcoes; track o.clienteId) {
        <div class="opcao">
          <mat-checkbox
            [attr.data-testid]="'replicar-' + o.clienteId"
            [checked]="marcados().has(o.clienteId)"
            [disabled]="!!o.bloqueio"
            (change)="alternar(o.clienteId, $event.checked)"
          >
            {{ o.nome }}
          </mat-checkbox>
          @if (o.nota) {
            <span class="nota">{{ o.nota }}</span>
          }
          @if (o.bloqueio) {
            <span class="nota">{{ o.bloqueio }}</span>
          }
        </div>
      }
    </mat-dialog-content>
    <mat-dialog-actions align="end">
      <button mat-button type="button" (click)="ref.close([])">Não replicar</button>
      <button mat-flat-button type="button" cdkFocusInitial (click)="confirmar()">Confirmar</button>
    </mat-dialog-actions>
  `,
  styles: `
    .dica,
    .nota {
      color: var(--ts-text-muted);
      font-size: 13px;
    }
    .opcao {
      display: flex;
      align-items: center;
      gap: 8px;
    }
  `,
})
export class ReplicarDialogComponent {
  protected readonly dados = inject<DadosReplicacao>(MAT_DIALOG_DATA);
  protected readonly ref = inject<MatDialogRef<ReplicarDialogComponent, number[]>>(MatDialogRef);
  protected readonly marcados = signal(
    new Set(this.dados.opcoes.filter((o) => o.marcado && !o.bloqueio).map((o) => o.clienteId)),
  );

  protected alternar(id: number, marcado: boolean): void {
    this.marcados.update((s) => {
      const novo = new Set(s);
      if (marcado) {
        novo.add(id);
      } else {
        novo.delete(id);
      }
      return novo;
    });
  }

  protected confirmar(): void {
    this.ref.close([...this.marcados()]);
  }
}

/** Abre a modal; null = cancelou (Esc ou clique fora). */
export async function escolherReplicacao(
  dialog: MatDialog,
  dados: DadosReplicacao,
): Promise<number[] | null> {
  const ref = dialog.open<ReplicarDialogComponent, DadosReplicacao, number[]>(
    ReplicarDialogComponent,
    { data: dados, width: '460px' },
  );
  const escolha = await firstValueFrom(ref.afterClosed());
  return Array.isArray(escolha) ? escolha : null;
}
