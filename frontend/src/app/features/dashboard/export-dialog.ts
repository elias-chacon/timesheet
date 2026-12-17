import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { MatCheckboxModule } from '@angular/material/checkbox';
import { MAT_DIALOG_DATA, MatDialogModule, MatDialogRef } from '@angular/material/dialog';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatSelectModule } from '@angular/material/select';

import { OpcaoExportacao, TimesheetApi, mensagemDeErro } from '../../core/timesheet-api';

/** Planilha a exportar. */
export interface DadosExportacao {
  planilhaId: number;
}

/**
 * Escolha do modal: abas do ano e, se marcado, para quem vai o e-mail (0 = não
 * envia); marcarPara = "Só marcar como enviada", sem exportar (P45).
 */
export interface EscolhaExportacao {
  ano: boolean;
  destinatarioId: number;
  marcarPara?: string;
}

/**
 * Modal "Exportar xlsx" (RF27): checkbox "Exportar também as abas anteriores
 * do ano" com a escolha gravada do cliente e a lista das abas que irão, a do
 * período aberto primeiro (RN36). Em período encerrado, a seção Enviar por
 * e-mail (RF36): checkbox "Enviar para" (SMTP) ou "Abrir e-mail para"
 * (programa de e-mail do computador) e o destinatário, o principal já
 * escolhido; faltando algo, o checkbox fica desabilitado com o motivo.
 * Fecha com a escolha; cancelar fecha sem nada.
 */
@Component({
  selector: 'app-export-dialog',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    FormsModule,
    MatDialogModule,
    MatButtonModule,
    MatCheckboxModule,
    MatFormFieldModule,
    MatSelectModule,
  ],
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

        @if (o.envio.encerrado) {
          <section class="envio" aria-labelledby="titulo-envio" data-testid="secao-envio">
            <h3 id="titulo-envio">Enviar por e-mail</h3>
            <mat-checkbox
              name="enviar"
              data-testid="enviar-email"
              [disabled]="!!o.envio.motivo"
              [(ngModel)]="enviar"
            >
              {{ smtp() ? 'Enviar para' : 'Abrir e-mail para' }}
            </mat-checkbox>
            @if (o.envio.motivo) {
              <p class="dica" data-testid="motivo-envio">{{ o.envio.motivo }}.</p>
            }
            @if (o.envio.destinatarios.length > 0) {
              <mat-form-field appearance="outline" class="destinatario">
                <mat-label>Destinatário</mat-label>
                <mat-select
                  data-testid="destinatario-envio"
                  name="destinatario"
                  [(ngModel)]="destinatarioId"
                >
                  @for (d of o.envio.destinatarios; track d.id) {
                    <mat-option [value]="d.id"
                      >{{ d.principal ? '★ ' : '' }}{{ d.nome }} &lt;{{ d.email }}&gt;</mat-option
                    >
                  }
                </mat-select>
              </mat-form-field>
              @if (!o.envio.motivo) {
                <p class="dica">
                  @if (smtp()) {
                    Vai do seu e-mail, com o xlsx anexo e o modelo de e-mail do cliente.
                  } @else {
                    O e-mail abre pronto no seu programa de e-mail, com o xlsx anexo; envie por lá.
                  }
                </p>
              }
              <button
                mat-button
                type="button"
                data-testid="so-marcar"
                [disabled]="enviar()"
                (click)="soMarcar()"
              >
                Só marcar como enviada
              </button>
            }
          </section>
        }
      } @else {
        <p class="dica">Carregando…</p>
      }
    </mat-dialog-content>
    <mat-dialog-actions align="end">
      <button mat-button type="button" (click)="cancelar()">Cancelar</button>
      <button mat-flat-button type="button" [disabled]="!opcao()" (click)="exportar()">
        {{ rotuloExportar() }}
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
    .envio {
      margin-top: 16px;
      padding-top: 12px;
      border-top: 1px solid var(--ts-border);
    }
    .envio h3 {
      margin: 0 0 4px;
      font-size: 14px;
    }
    .destinatario {
      width: 100%;
      margin-top: 8px;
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
  private readonly ref =
    inject<MatDialogRef<ExportDialogComponent, EscolhaExportacao>>(MatDialogRef);

  protected readonly opcao = signal<OpcaoExportacao | null>(null);
  protected readonly ano = signal(false);
  protected readonly enviar = signal(false);
  protected readonly destinatarioId = signal(0);
  protected readonly erro = signal('');
  protected readonly smtp = computed(() => this.opcao()?.envio.modo === 'smtp');
  protected readonly rotuloExportar = computed(() => {
    if (!this.enviar()) {
      return 'Exportar';
    }
    return this.smtp() ? 'Exportar e enviar' : 'Exportar e abrir e-mail';
  });

  constructor() {
    this.api.opcaoExportacao(this.dados.planilhaId).then(
      (o) => {
        this.ano.set(o.exportarAno);
        this.destinatarioId.set(o.envio.destinatarios[0]?.id ?? 0);
        this.opcao.set(o);
      },
      (e: unknown) => this.erro.set(mensagemDeErro(e)),
    );
  }

  protected cancelar(): void {
    this.ref.close();
  }

  /** Já enviou por fora: marca para o destinatário escolhido, sem exportar (P45). */
  protected soMarcar(): void {
    const d = this.opcao()?.envio.destinatarios.find((x) => x.id === this.destinatarioId());
    if (d) {
      this.ref.close({ ano: this.ano(), destinatarioId: 0, marcarPara: d.email });
    }
  }

  protected exportar(): void {
    const envio = this.opcao()?.envio;
    const pode = this.enviar() && !!envio?.encerrado && !envio.motivo;
    this.ref.close({ ano: this.ano(), destinatarioId: pode ? this.destinatarioId() : 0 });
  }
}
