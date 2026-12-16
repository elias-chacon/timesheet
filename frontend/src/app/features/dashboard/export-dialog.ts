import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { MatCheckboxModule } from '@angular/material/checkbox';
import { MAT_DIALOG_DATA, MatDialogModule, MatDialogRef } from '@angular/material/dialog';

import { OpcaoExportacao, TimesheetApi, mensagemDeErro } from '../../core/timesheet-api';

/** Planilha a exportar. */
export interface DadosExportacao {
  planilhaId: number;
}

/**
 * Modal "Exportar xlsx" (RF27): checkbox "Exportar também as abas anteriores
 * do ano" com a escolha gravada do cliente e a lista das abas que irão, a do
 * período aberto primeiro (RN36). Fecha com a escolha; cancelar fecha sem nada.
 */
@Component({
  selector: 'app-export-dialog',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [FormsModule, MatDialogModule, MatButtonModule, MatCheckboxModule],
  template: `
    <h2 mat-dialog-title>Exportar xlsx</h2>
    <mat-dialog-content>
      @if (erro()) {
        <p class="erro" role="alert">{{ erro() }}</p>
      } @else if (opcao(); as o) {
        <mat-checkbox name="ano" [(ngModel)]="ano">
          Exportar também as abas anteriores do ano
        </mat-checkbox>
        @if (ano()) {
          <p class="dica">
            {{ o.abas.length }} {{ o.abas.length === 1 ? 'aba' : 'abas' }}, da mais recente para a
            mais antiga:
          </p>
          <ol class="abas" aria-label="Abas que irão no arquivo">
            @for (aba of o.abas; track aba) {
              <li>{{ aba }}</li>
            }
          </ol>
          @if (o.abas.length === 1) {
            <p class="dica">Não há outras planilhas deste ano antes desta.</p>
          }
        } @else {
          <p class="dica">Só a aba {{ o.abas[0] }}.</p>
        }
      } @else {
        <p class="dica">Carregando…</p>
      }
    </mat-dialog-content>
    <mat-dialog-actions align="end">
      <button mat-button type="button" (click)="cancelar()">Cancelar</button>
      <button mat-flat-button type="button" [disabled]="!opcao()" (click)="exportar()">
        Exportar
      </button>
    </mat-dialog-actions>
  `,
  styles: `
    .dica {
      margin: 12px 0 4px;
      color: var(--ts-text-muted);
      font-size: 13px;
    }
    .abas {
      margin: 0;
      padding-left: 24px;
      max-height: 220px;
      overflow-y: auto;
      font-size: 13px;
      font-variant-numeric: tabular-nums;
    }
    .erro {
      margin: 0;
      padding: 8px 12px;
      border-radius: var(--ts-radius-sm);
      background: var(--ts-idle-bg);
      color: var(--ts-idle-fg);
    }
  `,
})
export class ExportDialogComponent {
  private readonly api = inject(TimesheetApi);
  private readonly dados = inject<DadosExportacao>(MAT_DIALOG_DATA);
  private readonly ref = inject<MatDialogRef<ExportDialogComponent, boolean>>(MatDialogRef);

  protected readonly opcao = signal<OpcaoExportacao | null>(null);
  protected readonly ano = signal(false);
  protected readonly erro = signal('');

  constructor() {
    this.api.opcaoExportacao(this.dados.planilhaId).then(
      (o) => {
        this.ano.set(o.exportarAno);
        this.opcao.set(o);
      },
      (e: unknown) => this.erro.set(mensagemDeErro(e)),
    );
  }

  protected cancelar(): void {
    this.ref.close();
  }

  protected exportar(): void {
    this.ref.close(this.ano());
  }
}
