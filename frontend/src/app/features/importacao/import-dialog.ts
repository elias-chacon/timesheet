import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatButtonToggleModule } from '@angular/material/button-toggle';
import { MAT_DIALOG_DATA, MatDialogModule, MatDialogRef } from '@angular/material/dialog';

import {
  AbaAnalisada,
  AnaliseImportacao,
  EscolhaImportacao,
  LinhaResumo,
  ResultadoImportacao,
  TimesheetApi,
  mensagemDeErro,
} from '../../core/timesheet-api';
import { TsStatusChipComponent } from '../../shared/ui/ts-status-chip';

/** "1 planilha" / "3 planilhas". */
function contar(n: number, singular: string, plural: string): string {
  return `${n} ${n === 1 ? singular : plural}`;
}

/** Resumo do que foi gravado, para o diálogo e o aviso do dashboard. */
export function resumoDaImportacao(r: ResultadoImportacao): string {
  const partes: string[] = [];
  if (r.importadas > 0) {
    partes.push(contar(r.importadas, 'planilha importada', 'planilhas importadas'));
  }
  if (r.mescladas > 0) {
    partes.push(
      `${contar(r.mescladas, 'período existente atualizado', 'períodos existentes atualizados')} (${contar(r.diasDoXlsx, 'dia', 'dias')} do xlsx)`,
    );
  }
  return partes.length ? partes.join(' · ') : 'Nada mudou';
}

/** "2026-10-20" → "20/10/2026". */
function dataBr(iso: string): string {
  const [ano, mes, dia] = iso.split('-');
  return `${dia}/${mes}/${ano}`;
}

/** Uma linha do dia em texto curto: ajuste · projeto · ticket · atividade · tarefa · PEP. */
export function textoDaLinha(l: LinhaResumo): string {
  return [l.ajuste, l.projetoSistema, l.ticket, l.atividade, l.tarefa, l.elementoPep]
    .filter((c) => c.trim())
    .join(' · ');
}

/** Situação de um período que já existe: o que muda e o que espera escolha (RN26). */
export function situacaoDoExistente(aba: AbaAnalisada): string {
  const partes: string[] = [];
  if (aba.doXlsx > 0) {
    partes.push(`${contar(aba.doXlsx, 'dia vazio recebe', 'dias vazios recebem')} o xlsx`);
  }
  if (aba.conflitos.length > 0) {
    partes.push(contar(aba.conflitos.length, 'dia diferente', 'dias diferentes'));
  }
  return partes.length ? partes.join(' · ') : 'sem diferenças';
}

/**
 * Arquivo > Importar xlsx (RF12, RN09, RN26): mostra as abas do arquivo
 * (linhas, descartes, se o período já existe), lista as linhas descartadas ou
 * ajustadas e só grava ao confirmar. Em período que já existe a comparação é
 * por dia: só os dias preenchidos e diferentes nos dois lados pedem escolha
 * (padrão: fica o app). Fecha com o resultado depois de importar.
 */
@Component({
  selector: 'app-import-dialog',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MatDialogModule, MatButtonModule, MatButtonToggleModule, TsStatusChipComponent],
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
            <p>
              {{
                r.mantidas === 1
                  ? '1 período já existente ficou como estava'
                  : r.mantidas + ' períodos já existentes ficaram como estavam'
              }}.
            </p>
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
        <p class="dica">
          Nada é gravado até clicar em Importar. Linhas com data fora do período da aba ficam de
          fora (RN09). Em período que já existe, dias vazios no app recebem o xlsx e só os dias
          diferentes nos dois lados esperam sua escolha.
        </p>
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
                  <ts-status-chip tipo="weekend" [title]="aba.ignorada"
                    >Fica de fora</ts-status-chip
                  >
                  <span class="motivo">{{ aba.ignorada }}</span>
                } @else if (aba.existe) {
                  <ts-status-chip tipo="weekend">Já existe</ts-status-chip>
                  <span class="motivo" [attr.data-testid]="'situacao-' + aba.titulo">{{
                    situacao(aba)
                  }}</span>
                } @else {
                  <ts-status-chip tipo="info">Nova</ts-status-chip>
                }
                @if (aba.completados > 0) {
                  <span class="motivo"
                    >+{{ aba.completados }}
                    {{ aba.completados === 1 ? 'dia vazio' : 'dias vazios' }}</span
                  >
                }
              </td>
            </tr>
          }
        </tbody>
      </table>

      @if (!resultado()) {
        @if (analise.projetosNovos.length) {
          <p class="nota">
            Projetos/Sistemas novos entram na lista: {{ analise.projetosNovos.join(', ') }}.
          </p>
        }
        @if (analise.padraoDe) {
          <p class="nota">
            O padrão da planilha ainda está vazio: recebe o cabeçalho de {{ analise.padraoDe }}.
          </p>
        }
      }

      @if (conflitos().length) {
        <section aria-labelledby="sec-conflitos" data-testid="conflitos">
          <div class="cab-conflitos">
            <h3 id="sec-conflitos">Dias diferentes no app e no xlsx ({{ conflitos().length }})</h3>
            @if (conflitos().length > 1 && !resultado()) {
              <span class="todos">
                <button
                  mat-button
                  type="button"
                  [disabled]="ocupado()"
                  (click)="escolherTodos(false)"
                >
                  Manter app em todos
                </button>
                <button
                  mat-button
                  type="button"
                  [disabled]="ocupado()"
                  (click)="escolherTodos(true)"
                >
                  Usar xlsx em todos
                </button>
              </span>
            }
          </div>
          <ul class="conflitos">
            @for (c of conflitos(); track c.chave) {
              <li [attr.data-testid]="'conflito-' + c.chave">
                <span class="onde"
                  >{{ c.dataBr }}<small>{{ c.aba }}</small></span
                >
                <div class="lado" [class.escolhido]="!usarXlsx().has(c.chave)">
                  <span class="rotulo">App</span>
                  @for (l of c.app; track $index) {
                    <span class="linha" [title]="l">{{ l }}</span>
                  }
                </div>
                <div class="lado" [class.escolhido]="usarXlsx().has(c.chave)">
                  <span class="rotulo">xlsx</span>
                  @for (l of c.xlsx; track $index) {
                    <span class="linha" [title]="l">{{ l }}</span>
                  }
                </div>
                <mat-button-toggle-group
                  hideSingleSelectionIndicator
                  [attr.aria-label]="'Qual fica em ' + c.dataBr"
                  [value]="usarXlsx().has(c.chave) ? 'xlsx' : 'app'"
                  [disabled]="!!resultado() || ocupado()"
                  (change)="escolher(c.chave, $event.value === 'xlsx')"
                >
                  <mat-button-toggle value="app">App</mat-button-toggle>
                  <mat-button-toggle value="xlsx" [attr.data-testid]="'usar-xlsx-' + c.chave"
                    >xlsx</mat-button-toggle
                  >
                </mat-button-toggle-group>
              </li>
            }
          </ul>
        </section>
      }

      @if (analise.ocorrencias.length) {
        <section aria-labelledby="sec-ocorrencias">
          <h3 id="sec-ocorrencias">
            Linhas descartadas ou ajustadas ({{ analise.ocorrencias.length }})
          </h3>
          <ul class="ocorrencias" data-testid="ocorrencias">
            @for (o of analise.ocorrencias; track $index) {
              <li>
                <ts-status-chip [tipo]="o.descartada ? 'idle' : 'info'">{{
                  o.descartada ? 'Descartada' : 'Ajustada'
                }}</ts-status-chip>
                <span class="onde"
                  >{{ o.aba }} · linha {{ o.linha }} · {{ o.data || 'sem data' }}</span
                >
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
        <button
          mat-flat-button
          type="button"
          data-testid="confirmar-importacao"
          [disabled]="aImportar() === 0 || ocupado()"
          (click)="importar()"
        >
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
    .cab-conflitos {
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: 8px;
    }
    .conflitos {
      max-height: 280px;
      margin: 0;
      padding: 0;
      overflow: auto;
      list-style: none;
    }
    .conflitos li {
      display: grid;
      grid-template-columns: 96px minmax(0, 1fr) minmax(0, 1fr) auto;
      align-items: center;
      gap: 8px;
      padding: 6px 0;
      border-bottom: 1px solid var(--ts-border);
      font-size: 13px;
    }
    .conflitos .onde {
      display: flex;
      flex-direction: column;
    }
    .conflitos .onde small {
      color: var(--ts-text-muted);
      font-family: var(--ts-font);
      font-size: 11px;
      white-space: normal;
    }
    .lado {
      display: flex;
      flex-direction: column;
      min-width: 0;
      padding: 4px 8px;
      border: 1px solid transparent;
      border-radius: var(--ts-radius-sm);
      color: var(--ts-text-muted);
    }
    .lado.escolhido {
      border-color: var(--ts-blue-500);
      color: var(--ts-text);
      background: var(--ts-blue-50);
    }
    .rotulo {
      font-size: 11px;
      font-weight: 600;
      text-transform: uppercase;
      letter-spacing: 0.04em;
    }
    .linha {
      overflow: hidden;
      white-space: nowrap;
      text-overflow: ellipsis;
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
  private readonly ref =
    inject<MatDialogRef<ImportDialogComponent, ResultadoImportacao>>(MatDialogRef);
  protected readonly analise = inject<AnaliseImportacao>(MAT_DIALOG_DATA);

  /** Conflitos em que o usuário escolheu o xlsx, como "aba|aaaa-mm-dd"; os demais ficam com o app. */
  protected readonly usarXlsx = signal<ReadonlySet<string>>(new Set());
  protected readonly ocupado = signal(false);
  protected readonly erro = signal('');
  protected readonly resultado = signal<ResultadoImportacao | null>(null);
  protected readonly resumo = computed(() => {
    const r = this.resultado();
    return r ? resumoDaImportacao(r) : '';
  });

  /** Conflitos de todas as abas, em texto pronto para a tela. */
  protected readonly conflitos = computed(() =>
    this.analise.abas
      .filter((a) => !a.ignorada)
      .flatMap((a) =>
        a.conflitos.map((c) => ({
          chave: `${a.titulo}|${c.data}`,
          aba: a.titulo,
          data: c.data,
          dataBr: dataBr(c.data),
          app: c.app.map(textoDaLinha),
          xlsx: c.xlsx.map(textoDaLinha),
        })),
      ),
  );

  /** Quantas abas mudam algo: as novas e as existentes com dia vazio no app ou conflito escolhido. */
  protected readonly aImportar = computed(
    () =>
      this.analise.abas.filter(
        (a) =>
          !a.ignorada &&
          (!a.existe ||
            a.doXlsx > 0 ||
            a.conflitos.some((c) => this.usarXlsx().has(`${a.titulo}|${c.data}`))),
      ).length,
  );

  protected situacao(aba: AbaAnalisada): string {
    return situacaoDoExistente(aba);
  }

  protected escolher(chave: string, xlsx: boolean): void {
    const proximo = new Set(this.usarXlsx());
    if (xlsx) {
      proximo.add(chave);
    } else {
      proximo.delete(chave);
    }
    this.usarXlsx.set(proximo);
  }

  protected escolherTodos(xlsx: boolean): void {
    this.usarXlsx.set(new Set(xlsx ? this.conflitos().map((c) => c.chave) : []));
  }

  /** Escolhas por aba para o Go: só os dias em que o xlsx foi escolhido. */
  private escolhas(): EscolhaImportacao[] {
    const porAba = new Map<string, string[]>();
    for (const c of this.conflitos()) {
      if (this.usarXlsx().has(c.chave)) {
        porAba.set(c.aba, [...(porAba.get(c.aba) ?? []), c.data]);
      }
    }
    return [...porAba].map(([aba, diasDoXlsx]) => ({ aba, diasDoXlsx }));
  }

  protected async importar(): Promise<void> {
    this.ocupado.set(true);
    this.erro.set('');
    try {
      this.resultado.set(await this.api.importar(this.escolhas()));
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
