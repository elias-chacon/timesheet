import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatCheckboxModule } from '@angular/material/checkbox';
import { MAT_DIALOG_DATA, MatDialogModule, MatDialogRef } from '@angular/material/dialog';

import { AbaAnalisada, AnaliseImportacao, ResultadoImportacao, TimesheetApi, mensagemDeErro } from '../../core/timesheet-api';
import { TsStatusChipComponent } from '../../shared/ui/ts-status-chip';

/** "1 planilha" / "3 planilhas". */
function contar(n: number, singular: string, plural: string): string {
  return `${n} ${n === 1 ? singular : plural}`;
}

/** Resumo do que foi gravado, para o diálogo e o aviso do dashboard. */
export function resumoDaImportacao(r: ResultadoImportacao): string {
  if (r.importadas === 0) {
    return 'Nenhuma planilha importada';
  }
  let texto = `${contar(r.importadas, 'planilha importada', 'planilhas importadas')}`;
  if (r.substituidas > 0) {
    texto += ` (${contar(r.substituidas, 'substituída', 'substituídas')})`;
  }
  return texto;
}

/**
 * Arquivo > Importar xlsx (RF12, RN09): mostra as abas do arquivo (linhas,
 * descartes, se o período já existe), lista as linhas descartadas ou ajustadas
 * e só grava ao confirmar. Período existente só é substituído se marcado.
 * Fecha com o resultado depois de importar; sem importar, fecha sem nada.
 */
@Component({
  selector: 'app-import-dialog',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MatDialogModule, MatButtonModule, MatCheckboxModule, TsStatusChipComponent],
  template: `
    <h2 mat-dialog-title>Importar xlsx</h2>
    <mat-dialog-content class="corpo">
      <p class="arquivo">
        Arquivo <b data-testid="arquivo-importado">{{ analise.arquivo }}</b>
      </p>

      @if (resultado(); as r) {
        <section class="resultado" role="status" data-testid="resultado-importacao">
          <p class="destaque">{{ resumo() }}</p>
          @if (r.mantidas > 0) {
            <p>{{ r.mantidas === 1 ? '1 período já existente foi mantido' : r.mantidas + ' períodos já existentes foram mantidos' }}.</p>
          }
          @if (r.projetosIncluidos.length) {
            <p>Projetos/Sistemas incluídos na lista: {{ r.projetosIncluidos.join(', ') }}.</p>
          }
          @if (r.padraoDe) {
            <p>Padrão da planilha preenchido com o cabeçalho de {{ r.padraoDe }}.</p>
          }
          @if (r.aviso) {
            <p class="aviso">{{ r.aviso }}</p>
          }
        </section>
      } @else {
        <p class="dica">Nada é gravado até clicar em Importar. Linhas com data fora do período da aba ficam de fora (RN09).</p>
      }

      <table class="abas" aria-label="Abas do arquivo">
        <thead>
          <tr>
            <th scope="col">Aba</th>
            <th scope="col" class="num">Linhas</th>
            <th scope="col" class="num">Descartadas</th>
            <th scope="col">Situação</th>
          </tr>
        </thead>
        <tbody>
          @for (aba of analise.abas; track aba.titulo) {
            <tr [attr.data-testid]="'aba-' + aba.titulo">
              <td class="titulo">{{ aba.titulo }}</td>
              <td class="num">{{ aba.ignorada ? '—' : aba.linhas }}</td>
              <td class="num">{{ aba.ignorada ? '—' : aba.descartadas }}</td>
              <td>
                @if (aba.ignorada) {
                  <ts-status-chip tipo="weekend" [title]="aba.ignorada">Fica de fora</ts-status-chip>
                  <span class="motivo">{{ aba.ignorada }}</span>
                } @else if (aba.existe) {
                  <mat-checkbox
                    [checked]="substituir().has(aba.titulo)"
                    [disabled]="!!resultado() || ocupado()"
                    (change)="marcar(aba, $event.checked)"
                    [attr.data-testid]="'substituir-' + aba.titulo"
                  >
                    Período já existe: substituir
                  </mat-checkbox>
                } @else {
                  <ts-status-chip tipo="info">Nova</ts-status-chip>
                }
                @if (aba.completados > 0) {
                  <span class="motivo">+{{ aba.completados }} {{ aba.completados === 1 ? 'dia vazio' : 'dias vazios' }}</span>
                }
              </td>
            </tr>
          }
        </tbody>
      </table>

      @if (!resultado()) {
        @if (analise.projetosNovos.length) {
          <p class="nota">Projetos/Sistemas novos entram na lista: {{ analise.projetosNovos.join(', ') }}.</p>
        }
        @if (analise.padraoDe) {
          <p class="nota">O padrão da planilha ainda está vazio: recebe o cabeçalho de {{ analise.padraoDe }}.</p>
        }
      }

      @if (analise.ocorrencias.length) {
        <section aria-labelledby="sec-ocorrencias">
          <h3 id="sec-ocorrencias">Linhas descartadas ou ajustadas ({{ analise.ocorrencias.length }})</h3>
          <ul class="ocorrencias" data-testid="ocorrencias">
            @for (o of analise.ocorrencias; track $index) {
              <li>
                <ts-status-chip [tipo]="o.descartada ? 'idle' : 'info'">{{ o.descartada ? 'Descartada' : 'Ajustada' }}</ts-status-chip>
                <span class="onde">{{ o.aba }} · linha {{ o.linha }} · {{ o.data || 'sem data' }}</span>
                <span class="motivo">{{ o.motivo }}</span>
              </li>
            }
          </ul>
        </section>
      }

      @if (erro()) {
        <p class="erro" role="alert">{{ erro() }}</p>
      }
    </mat-dialog-content>
    <mat-dialog-actions align="end">
      @if (resultado()) {
        <button mat-flat-button type="button" (click)="fechar()" cdkFocusInitial>Fechar</button>
      } @else {
        <button mat-button type="button" mat-dialog-close [disabled]="ocupado()">Cancelar</button>
        <button mat-flat-button type="button" data-testid="confirmar-importacao" [disabled]="aImportar() === 0 || ocupado()" (click)="importar()">
          {{ ocupado() ? 'Importando…' : 'Importar (' + aImportar() + ')' }}
        </button>
      }
    </mat-dialog-actions>
  `,
  styles: `
    .corpo {
      display: block;
    }
    .arquivo {
      margin: 0 0 8px;
      color: var(--ts-text-muted);
      word-break: break-all;
    }
    .arquivo b {
      color: var(--ts-navy-900);
    }
    .dica,
    .nota {
      margin: 8px 0;
      color: var(--ts-text-muted);
      font-size: 13px;
    }
    .abas {
      width: 100%;
      border-collapse: collapse;
      font-size: 13px;
    }
    .abas th {
      padding: 6px 8px;
      border-bottom: 1px solid var(--ts-border);
      color: var(--ts-text-muted);
      font-weight: 600;
      text-align: left;
    }
    .abas td {
      padding: 4px 8px;
      border-bottom: 1px solid var(--ts-border);
      vertical-align: middle;
    }
    .num {
      width: 90px;
      text-align: right !important;
      font-variant-numeric: tabular-nums;
    }
    .titulo {
      font-family: var(--ts-font-mono);
      white-space: nowrap;
    }
    .motivo {
      margin-left: 8px;
      color: var(--ts-text-muted);
      font-size: 12px;
    }
    h3 {
      margin: 16px 0 8px;
      color: var(--ts-navy-900);
      font-size: 14px;
      font-weight: 600;
    }
    .ocorrencias {
      max-height: 200px;
      margin: 0;
      padding: 0;
      overflow: auto;
      list-style: none;
    }
    .ocorrencias li {
      display: flex;
      align-items: center;
      gap: 8px;
      padding: 3px 0;
      font-size: 13px;
    }
    .onde {
      font-family: var(--ts-font-mono);
      white-space: nowrap;
    }
    .resultado {
      margin: 8px 0 12px;
      padding: 10px 16px;
      border-radius: var(--ts-radius-sm);
      background: var(--ts-absence-bg);
      color: var(--ts-absence-fg);
    }
    .resultado p {
      margin: 4px 0;
    }
    .destaque {
      font-weight: 600;
    }
    .aviso,
    .erro {
      color: var(--ts-idle-fg);
    }
  `,
})
export class ImportDialogComponent {
  private readonly api = inject(TimesheetApi);
  private readonly ref = inject<MatDialogRef<ImportDialogComponent, ResultadoImportacao>>(MatDialogRef);
  protected readonly analise = inject<AnaliseImportacao>(MAT_DIALOG_DATA);

  protected readonly substituir = signal<ReadonlySet<string>>(new Set());
  protected readonly ocupado = signal(false);
  protected readonly erro = signal('');
  protected readonly resultado = signal<ResultadoImportacao | null>(null);
  protected readonly resumo = computed(() => {
    const r = this.resultado();
    return r ? resumoDaImportacao(r) : '';
  });

  /** Quantas abas entram: as novas e as existentes marcadas para substituir. */
  protected readonly aImportar = computed(
    () => this.analise.abas.filter((a) => !a.ignorada && (!a.existe || this.substituir().has(a.titulo))).length,
  );

  protected marcar(aba: AbaAnalisada, marcado: boolean): void {
    const proximo = new Set(this.substituir());
    if (marcado) {
      proximo.add(aba.titulo);
    } else {
      proximo.delete(aba.titulo);
    }
    this.substituir.set(proximo);
  }

  protected async importar(): Promise<void> {
    this.ocupado.set(true);
    this.erro.set('');
    try {
      this.resultado.set(await this.api.importar([...this.substituir()]));
      this.ref.disableClose = true; // o dashboard precisa do resultado para recarregar
    } catch (e) {
      this.erro.set(mensagemDeErro(e));
    } finally {
      this.ocupado.set(false);
    }
  }

  protected fechar(): void {
    this.ref.close(this.resultado() ?? undefined);
  }
}
