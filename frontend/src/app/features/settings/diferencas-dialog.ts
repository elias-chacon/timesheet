import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatCheckboxModule } from '@angular/material/checkbox';
import {
  MAT_DIALOG_DATA,
  MatDialog,
  MatDialogModule,
  MatDialogRef,
} from '@angular/material/dialog';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatSelectModule } from '@angular/material/select';
import { firstValueFrom } from 'rxjs';

import {
  DiferencasLocalizacao,
  FeriadoDiferenca,
  PedidoLocalizacao,
  ResultadoFeriados,
  TimesheetApi,
  mensagemDeErro,
} from '../../core/timesheet-api';
import { dataBr } from '../../shared/ui/date-br.pipe';

/** Quantos anos à frente o seletor oferece. */
const ANOS_A_FRENTE = 3;

export interface DadosDiferencas {
  pedido: PedidoLocalizacao;
  diferencas: DiferencasLocalizacao;
}

/**
 * Janela "Feriados de <antiga> → <nova>" (RF30): o que sai, entra e fica no
 * ano escolhido, com "Manter" nos manuais que saem e o efeito nas planilhas.
 * Fecha com os IDs mantidos ao Confirmar; sem valor ao Cancelar.
 */
@Component({
  selector: 'app-diferencas-dialog',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    MatButtonModule,
    MatCheckboxModule,
    MatDialogModule,
    MatFormFieldModule,
    MatSelectModule,
  ],
  template: `
    <h2 mat-dialog-title>Feriados de {{ d().de }} → {{ d().para }}</h2>
    <mat-dialog-content>
      <mat-form-field class="ano" subscriptSizing="dynamic">
        <mat-label>Ano</mat-label>
        <mat-select
          data-testid="diferencas-ano"
          [value]="d().ano"
          (selectionChange)="trocarAno($event.value)"
        >
          @for (ano of anos(); track ano) {
            <mat-option [value]="ano">{{ ano }}</mat-option>
          }
        </mat-select>
      </mat-form-field>

      <h3>Saem ({{ d().saem.length }})</h3>
      @for (f of d().saem; track f.id) {
        <div class="linha" [attr.data-testid]="'sai-' + f.id">
          <span class="data">{{ dataBr(f.data) }}</span>
          <span class="motivo">{{ f.motivo }}</span>
          <span class="onde">{{ descricao(f) }}</span>
          @if (f.origem === 'manual') {
            <mat-checkbox [checked]="manter().has(f.id)" (change)="alternar(f.id, $event.checked)">
              Manter
            </mat-checkbox>
          }
        </div>
      } @empty {
        <p class="vazio">Nenhum.</p>
      }

      <h3>Entram ({{ d().entram.length }})</h3>
      @for (f of d().entram; track f.id) {
        <div class="linha">
          <span class="data">{{ dataBr(f.data) }}</span>
          <span class="motivo">{{ f.motivo }}</span>
          <span class="onde">{{ descricao(f) }}</span>
        </div>
      } @empty {
        <p class="vazio">Nenhum.</p>
      }
      @for (a of d().avisos; track a) {
        <p class="aviso" role="note" data-testid="diferencas-aviso">{{ a }}</p>
      }

      <details>
        <summary>Ficam ({{ d().ficam.length }})</summary>
        @for (f of d().ficam; track f.id) {
          <div class="linha">
            <span class="data">{{ dataBr(f.data) }}</span>
            <span class="motivo">{{ f.motivo }}</span>
            <span class="onde">{{ descricao(f) }}</span>
          </div>
        }
      </details>

      <p class="efeito" data-testid="diferencas-efeito">
        {{ d().limpos }} {{ d().limpos === 1 ? 'dia será limpo' : 'dias serão limpos' }} e
        {{ d().preenchidos }}
        {{ d().preenchidos === 1 ? 'preenchido' : 'preenchidos' }} nos períodos atual e futuros.
        @if (d().clientes.length) {
          Clientes afetados: {{ d().clientes.join(', ') }}.
        }
      </p>
      @if (erro()) {
        <p class="erro" role="alert">{{ erro() }}</p>
      }
    </mat-dialog-content>
    <mat-dialog-actions align="end">
      <button mat-button type="button" (click)="ref.close()">Cancelar</button>
      <button mat-flat-button type="button" cdkFocusInitial (click)="confirmar()">Confirmar</button>
    </mat-dialog-actions>
  `,
  styles: `
    h3 {
      margin: 12px 0 4px;
      font-size: 14px;
      font-weight: 600;
    }
    .ano {
      width: 110px;
    }
    .linha {
      display: flex;
      gap: 12px;
      align-items: center;
      font-size: 13px;
      min-height: 32px;
    }
    .data {
      width: 84px;
      font-variant-numeric: tabular-nums;
    }
    .motivo {
      flex: 1;
    }
    .onde,
    .vazio {
      color: var(--ts-text-muted);
      font-size: 12px;
    }
    .efeito {
      margin-top: 12px;
      font-weight: 500;
    }
    .erro {
      color: var(--ts-idle-fg);
    }
    .aviso {
      padding: 8px 12px;
      border-radius: var(--ts-radius-sm);
      background: var(--ts-idle-bg);
      color: var(--ts-idle-fg);
      font-size: 13px;
    }
  `,
})
export class DiferencasDialogComponent {
  private readonly api = inject(TimesheetApi);
  private readonly dados = inject<DadosDiferencas>(MAT_DIALOG_DATA);
  protected readonly ref = inject<MatDialogRef<DiferencasDialogComponent, number[]>>(MatDialogRef);

  protected readonly d = signal(this.dados.diferencas);
  protected readonly manter = signal(new Set<number>());
  protected readonly erro = signal('');
  protected readonly anos = computed(() =>
    Array.from({ length: ANOS_A_FRENTE + 1 }, (_, i) => this.d().anoAtual + i),
  );
  protected readonly dataBr = dataBr;

  protected descricao(f: FeriadoDiferenca): string {
    const tipo = f.abrangencia === 'estadual' ? 'Estadual' : 'Municipal';
    const origem = f.origem === 'manual' ? 'manual' : 'referência';
    return `${tipo} · ${f.local} · ${origem}`;
  }

  protected alternar(id: number, marcado: boolean): void {
    this.manter.update((s) => {
      const novo = new Set(s);
      if (marcado) {
        novo.add(id);
      } else {
        novo.delete(id);
      }
      return novo;
    });
  }

  protected async trocarAno(ano: number): Promise<void> {
    try {
      this.d.set(await this.api.preverLocalizacao(this.dados.pedido, ano));
    } catch (e) {
      this.erro.set(mensagemDeErro(e));
    }
  }

  protected confirmar(): void {
    this.ref.close([...this.manter()]);
  }
}

/**
 * Grava a localização do pedido (RF22, RF31): sem mudança de cidade ou na
 * primeira, direto; senão, depois de confirmar a janela de diferenças
 * (RF30). Devolve null se o usuário cancelou.
 */
export async function salvarComDiferencas(
  api: TimesheetApi,
  dialog: MatDialog,
  pedido: PedidoLocalizacao,
  ano: number,
): Promise<ResultadoFeriados | null> {
  const diferencas = await api.preverLocalizacao(pedido, ano);
  let manter: number[] = [];
  if (diferencas.abre) {
    const ref = dialog.open<DiferencasDialogComponent, DadosDiferencas, number[]>(
      DiferencasDialogComponent,
      { data: { pedido, diferencas }, width: '620px' },
    );
    const escolha = await firstValueFrom(ref.afterClosed());
    if (!Array.isArray(escolha)) {
      return null;
    }
    manter = escolha;
  }
  return api.salvarLocalizacao(pedido, manter);
}
