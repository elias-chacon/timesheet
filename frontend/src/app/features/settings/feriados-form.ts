import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  signal,
  viewChild,
} from '@angular/core';
import { FormsModule } from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { MatCheckboxModule } from '@angular/material/checkbox';
import { MatDialog } from '@angular/material/dialog';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';
import { MatSelectModule } from '@angular/material/select';

import {
  AbaFeriados,
  FeriadoTela,
  FeriasTela,
  ResultadoFeriados,
  TimesheetApi,
  avisoDeFeriados,
  mensagemDeErro,
} from '../../core/timesheet-api';
import { Toast } from '../../core/toast';
import { dataBr } from '../../shared/ui/date-br.pipe';
import { confirmar } from '../../shared/ui/ts-confirm-dialog';
import { PeriodStore } from '../dashboard/period-store';
import { FeriadosChaveComponent } from './feriados-chave';
import { FeriadosClienteComponent } from './feriados-cliente';
import { Alteracao } from './feriados-secoes';
import { LocalizacaoColaboradorComponent } from './localizacao-colaborador';

/** Quantos anos à frente o seletor oferece. */
const ANOS_A_FRENTE = 3;

/** Férias acima disso pedem confirmação (P34: protege de erro de digitação). */
const DIAS_SEM_CONFIRMAR = 30;

const DIAS_DA_SEMANA = ['dom', 'seg', 'ter', 'qua', 'qui', 'sex', 'sáb'];

/** "2026-11-02" → "seg". */
export function diaDaSemana(data: string): string {
  const [a, m, d] = data.split('-').map(Number);
  return DIAS_DA_SEMANA[new Date(Date.UTC(a, m - 1, d)).getUTCDay()];
}

/** Dias corridos do intervalo, contando início e fim. */
export function diasCorridos(inicio: string, fim: string): number {
  const ms = (t: string) => {
    const [a, m, d] = t.split('-').map(Number);
    return Date.UTC(a, m - 1, d);
  };
  return Math.round((ms(fim) - ms(inicio)) / 86_400_000) + 1;
}

/** Dias de segunda a sexta do intervalo (P34). */
export function diasUteis(inicio: string, fim: string): number {
  let n = 0;
  const [a, m, d] = inicio.split('-').map(Number);
  const dia = new Date(Date.UTC(a, m - 1, d));
  for (let i = 0; i < diasCorridos(inicio, fim); i++) {
    const w = dia.getUTCDay();
    if (w !== 0 && w !== 6) {
      n++;
    }
    dia.setUTCDate(dia.getUTCDate() + 1);
  }
  return n;
}

const FERIADO_VAZIO: FeriadoTela = {
  id: 0,
  data: '',
  motivo: '',
  repete: false,
  origem: 'manual',
  facultativo: false,
};
const FERIAS_VAZIAS: FeriasTela = { id: 0, inicio: '', fim: '', observacao: '', diasUteis: 0 };

/**
 * Configurações > Feriados (RF23, RF25): feriados nacionais do ano (calculados
 * pelo app, RN39, e os incluídos à mão) e férias da pessoa. Cada inclusão,
 * edição ou exclusão grava na hora e reaplica o preenchimento das planilhas
 * atuais e futuras de todos os clientes (RF26, RN33, RN42), com o resumo no aviso.
 */
@Component({
  selector: 'app-feriados-form',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    FormsModule,
    MatButtonModule,
    MatCheckboxModule,
    MatFormFieldModule,
    MatInputModule,
    MatSelectModule,
    LocalizacaoColaboradorComponent,
    FeriadosClienteComponent,
    FeriadosChaveComponent,
  ],
  template: `
    <app-feriados-chave (mudou)="chaveSalva.set($event)" />
    @if (aba(); as a) {
      <p class="dica">
        Nacionais e férias valem para todos os clientes; estaduais e municipais são de cada cliente.
        Incluir, editar ou excluir preenche ou limpa na hora os dias livres das planilhas atuais e
        futuras; dias com lançamento seu não mudam.
      </p>
      @if (erro()) {
        <p class="erro" role="alert">{{ erro() }}</p>
      }

      <app-localizacao-colaborador [aba]="a" (alterar)="alterar($event)" />

      <section aria-labelledby="sec-nacionais">
        <div class="titulo-secao">
          <h3 id="sec-nacionais">Nacionais</h3>
          <mat-select
            class="ano"
            data-testid="ano-feriados"
            aria-label="Ano dos feriados"
            panelWidth="auto"
            [value]="a.ano"
            (selectionChange)="carregar($event.value)"
          >
            @for (ano of anos(); track ano) {
              <mat-option [value]="ano">{{ ano }}</mat-option>
            }
          </mat-select>
        </div>

        <form class="linha-form" (ngSubmit)="salvarFeriado()" data-testid="form-feriado">
          <mat-form-field subscriptSizing="dynamic">
            <mat-label>Data</mat-label>
            <input
              matInput
              type="date"
              name="data"
              data-testid="feriado-data"
              [min]="a.anoAtual + '-01-01'"
              [ngModel]="feriado().data"
              (ngModelChange)="mudarFeriado({ data: $event })"
              required
            />
          </mat-form-field>
          <mat-form-field class="motivo" subscriptSizing="dynamic">
            <mat-label>Motivo</mat-label>
            <input
              matInput
              name="motivo"
              maxlength="100"
              data-testid="feriado-motivo"
              [ngModel]="feriado().motivo"
              (ngModelChange)="mudarFeriado({ motivo: $event })"
              required
            />
          </mat-form-field>
          <mat-checkbox
            name="repete"
            [ngModel]="feriado().repete"
            (ngModelChange)="mudarFeriado({ repete: $event })"
          >
            Repete?
          </mat-checkbox>
          <button mat-flat-button type="submit" [disabled]="ocupado()">
            {{ feriado().id ? 'Salvar' : 'Incluir' }}
          </button>
          @if (feriado().id) {
            <button mat-button type="button" (click)="feriado.set(feriadoVazio())">Cancelar</button>
          }
        </form>

        <table class="lista" aria-label="Feriados nacionais">
          <thead>
            <tr>
              <th scope="col">Data</th>
              <th scope="col">Motivo</th>
              <th scope="col">Repete</th>
              <th scope="col">Origem</th>
              <th scope="col"><span class="cdk-visually-hidden">Ações</span></th>
            </tr>
          </thead>
          <tbody>
            @for (f of a.nacionais; track f.id) {
              <tr [class.facultativo]="f.facultativo" [attr.data-testid]="'feriado-' + f.data">
                <td class="data">{{ dataBr(f.data) }} {{ diaDaSemana(f.data) }}</td>
                <td>
                  {{ f.motivo }}
                  @if (f.facultativo) {
                    <span class="chip">Ponto facultativo</span>
                  }
                </td>
                <td>{{ f.repete ? 'Sim' : '' }}</td>
                <td>{{ f.origem === 'calculado' ? 'Calculado' : 'Manual' }}</td>
                <td class="acoes">
                  <button
                    mat-button
                    type="button"
                    [attr.aria-label]="'Editar ' + f.motivo"
                    (click)="feriado.set({ ...f })"
                  >
                    Editar
                  </button>
                  <button
                    mat-button
                    type="button"
                    [attr.aria-label]="'Excluir ' + f.motivo"
                    (click)="excluirFeriado(f)"
                  >
                    Excluir
                  </button>
                </td>
              </tr>
            } @empty {
              <tr>
                <td colspan="5" class="vazio">Nenhum feriado nacional neste ano.</td>
              </tr>
            }
          </tbody>
        </table>
        <p class="hint">
          Pontos facultativos (Carnaval, Quarta-feira de Cinzas, Corpus Christi) não preenchem as
          planilhas. Excluir um feriado calculado vale só para aquele ano.
        </p>
      </section>

      <app-feriados-cliente [aba]="a" [chaveSalva]="chaveSalva()" (alterar)="alterar($event)" />

      <section aria-labelledby="sec-ferias">
        <h3 id="sec-ferias">Férias</h3>
        <form class="linha-form" (ngSubmit)="salvarFerias()" data-testid="form-ferias">
          <mat-form-field subscriptSizing="dynamic">
            <mat-label>Início</mat-label>
            <input
              matInput
              type="date"
              name="inicio"
              data-testid="ferias-inicio"
              [ngModel]="ferias().inicio"
              (ngModelChange)="mudarFerias({ inicio: $event })"
              required
            />
          </mat-form-field>
          <mat-form-field subscriptSizing="dynamic">
            <mat-label>Fim</mat-label>
            <input
              matInput
              type="date"
              name="fim"
              data-testid="ferias-fim"
              [ngModel]="ferias().fim"
              (ngModelChange)="mudarFerias({ fim: $event })"
              required
            />
          </mat-form-field>
          <mat-form-field class="motivo" subscriptSizing="dynamic">
            <mat-label>Observação</mat-label>
            <input
              matInput
              name="observacao"
              maxlength="100"
              data-testid="ferias-observacao"
              [ngModel]="ferias().observacao"
              (ngModelChange)="mudarFerias({ observacao: $event })"
            />
          </mat-form-field>
          <button mat-flat-button type="submit" [disabled]="ocupado()">
            {{ ferias().id ? 'Salvar' : 'Incluir' }}
          </button>
          @if (ferias().id) {
            <button mat-button type="button" (click)="ferias.set(feriasVazias())">Cancelar</button>
          }
        </form>
        <table class="lista" aria-label="Férias">
          <thead>
            <tr>
              <th scope="col">Período</th>
              <th scope="col">Dias úteis</th>
              <th scope="col">Observação</th>
              <th scope="col"><span class="cdk-visually-hidden">Ações</span></th>
            </tr>
          </thead>
          <tbody>
            @for (f of a.ferias; track f.id) {
              <tr [attr.data-testid]="'ferias-' + f.inicio">
                <td class="data">{{ dataBr(f.inicio) }} a {{ dataBr(f.fim) }}</td>
                <td>{{ f.diasUteis }}</td>
                <td>{{ f.observacao }}</td>
                <td class="acoes">
                  <button
                    mat-button
                    type="button"
                    [attr.aria-label]="'Editar férias de ' + dataBr(f.inicio)"
                    (click)="ferias.set({ ...f })"
                  >
                    Editar
                  </button>
                  <button
                    mat-button
                    type="button"
                    [attr.aria-label]="'Excluir férias de ' + dataBr(f.inicio)"
                    (click)="excluirFerias(f)"
                  >
                    Excluir
                  </button>
                </td>
              </tr>
            } @empty {
              <tr>
                <td colspan="4" class="vazio">Nenhuma férias cadastrada.</td>
              </tr>
            }
          </tbody>
        </table>
      </section>
    } @else if (erro()) {
      <p class="erro" role="alert">{{ erro() }}</p>
    } @else {
      <p class="carregando">Carregando…</p>
    }
  `,
  styles: `
    :host {
      display: block;
    }
    .dica,
    .hint {
      margin: 8px 0;
      color: var(--ts-text-muted);
      font-size: 13px;
    }
    h3 {
      margin: 16px 0 12px;
      color: var(--ts-navy-900);
      font-size: 14px;
      font-weight: 600;
    }
    /* Ano compacto logo depois do título, na mesma linha e no mesmo centro
       (como o combo de períodos do painel), sem a caixa alta do mat-form-field. */
    .titulo-secao {
      display: flex;
      align-items: center;
      gap: 12px;
      margin: 16px 0 12px;
    }
    .titulo-secao h3 {
      margin: 0;
    }
    .ano {
      box-sizing: border-box;
      width: 96px;
      padding: 4px 10px;
      border: 1px solid var(--ts-border);
      border-radius: var(--ts-radius-sm);
      background: var(--ts-surface);
      font-size: 14px;
      font-variant-numeric: tabular-nums;
    }
    .linha-form {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: 8px 12px;
      margin-bottom: 8px;
    }
    .motivo {
      flex: 1 1 200px;
    }
    .lista {
      width: 100%;
      border-collapse: collapse;
      font-size: 13px;
    }
    .lista th {
      text-align: left;
      font-weight: 600;
      color: var(--ts-text-muted);
      border-bottom: 1px solid var(--ts-border, #dde1e6);
      padding: 4px 8px;
    }
    .lista td {
      padding: 2px 8px;
      border-bottom: 1px solid var(--ts-border, #eef0f3);
    }
    .data {
      white-space: nowrap;
      font-variant-numeric: tabular-nums;
    }
    .acoes {
      text-align: right;
      white-space: nowrap;
    }
    .facultativo td {
      color: var(--ts-text-muted);
    }
    .chip {
      margin-left: 6px;
      padding: 1px 6px;
      border-radius: 8px;
      background: var(--ts-idle-bg);
      font-size: 11px;
    }
    .vazio {
      color: var(--ts-text-muted);
      padding: 8px;
    }
    .erro {
      margin: 12px 0 0;
      padding: 8px 12px;
      border-radius: var(--ts-radius-sm);
      background: var(--ts-idle-bg);
      color: var(--ts-idle-fg);
    }
  `,
})
export class FeriadosFormComponent {
  private readonly api = inject(TimesheetApi);
  private readonly toast = inject(Toast);
  private readonly store = inject(PeriodStore);
  private readonly dialog = inject(MatDialog);

  private readonly chave = viewChild(FeriadosChaveComponent);

  protected readonly aba = signal<AbaFeriados | null>(null);
  /** Há chave da feriadosapi no cofre (RF24, RF28). */
  protected readonly chaveSalva = signal(false);
  protected readonly feriado = signal<FeriadoTela>({ ...FERIADO_VAZIO });
  protected readonly ferias = signal<FeriasTela>({ ...FERIAS_VAZIAS });
  protected readonly ocupado = signal(false);
  protected readonly erro = signal('');
  protected readonly anos = computed(() => {
    const atual = this.aba()?.anoAtual ?? new Date().getFullYear();
    return Array.from({ length: ANOS_A_FRENTE + 1 }, (_, i) => atual + i);
  });
  protected readonly dataBr = dataBr;
  protected readonly diaDaSemana = diaDaSemana;
  protected readonly feriadoVazio = () => ({ ...FERIADO_VAZIO });
  protected readonly feriasVazias = () => ({ ...FERIAS_VAZIAS });

  constructor() {
    void this.carregar(new Date().getFullYear());
  }

  /** O diálogo chama ao Salvar: a chave digitada vai ao cofre (RF28). */
  async salvar(): Promise<void> {
    await this.chave()?.salvar();
  }

  protected async carregar(ano: number): Promise<void> {
    try {
      this.aba.set(await this.api.abaFeriados(ano));
    } catch (e) {
      this.erro.set(mensagemDeErro(e));
    }
  }

  protected mudarFeriado(parte: Partial<FeriadoTela>): void {
    this.feriado.update((f) => ({ ...f, ...parte }));
  }

  protected mudarFerias(parte: Partial<FeriasTela>): void {
    this.ferias.update((f) => ({ ...f, ...parte }));
  }

  protected async salvarFeriado(): Promise<void> {
    const f = this.feriado();
    const ok = await this.executar(
      () => this.api.salvarFeriado(f),
      f.id ? 'Feriado salvo' : 'Feriado incluído',
    );
    if (ok) {
      this.feriado.set({ ...FERIADO_VAZIO });
    }
  }

  protected async excluirFeriado(f: FeriadoTela): Promise<void> {
    const ok = await confirmar(this.dialog, {
      titulo: 'Excluir feriado',
      mensagem:
        f.origem === 'calculado'
          ? `${f.motivo} (${dataBr(f.data)}) deixa de valer em ${f.data.slice(0, 4)}. Os dias preenchidos com ele são limpos.`
          : `Excluir ${f.motivo} (${dataBr(f.data)})? Os dias preenchidos com ele são limpos.`,
      confirmar: 'Excluir',
      perigo: true,
    });
    if (ok) {
      await this.executar(() => this.api.excluirFeriado(f.id), 'Feriado excluído');
    }
  }

  protected async salvarFerias(): Promise<void> {
    const f = this.ferias();
    if (
      f.inicio &&
      f.fim &&
      f.fim >= f.inicio &&
      diasCorridos(f.inicio, f.fim) > DIAS_SEM_CONFIRMAR
    ) {
      const ok = await confirmar(this.dialog, {
        titulo: 'Férias longas',
        mensagem: `Férias de ${diasUteis(f.inicio, f.fim)} dias úteis (${dataBr(f.inicio)} a ${dataBr(f.fim)}). Confirmar?`,
        confirmar: 'Confirmar',
      });
      if (!ok) {
        return;
      }
    }
    const ok = await this.executar(
      () => this.api.salvarFerias(f),
      f.id ? 'Férias salvas' : 'Férias incluídas',
    );
    if (ok) {
      this.ferias.set({ ...FERIAS_VAZIAS });
    }
  }

  protected async excluirFerias(f: FeriasTela): Promise<void> {
    const ok = await confirmar(this.dialog, {
      titulo: 'Excluir férias',
      mensagem: `Excluir as férias de ${dataBr(f.inicio)} a ${dataBr(f.fim)}? Os dias preenchidos com elas são limpos.`,
      confirmar: 'Excluir',
      perigo: true,
    });
    if (ok) {
      await this.executar(() => this.api.excluirFerias(f.id), 'Férias excluídas');
    }
  }

  /** Pedido de uma seção (localização, feriados do cliente). */
  protected alterar(a: Alteracao): void {
    void this.executar(a.acao, a.feito, a.depois);
  }

  /**
   * Grava, recarrega a lista e o painel aberto e mostra o resumo (RF26);
   * ação que devolve null foi cancelada numa janela: nada muda.
   */
  private async executar(
    acao: () => Promise<ResultadoFeriados | null>,
    feito: Alteracao['feito'],
    depois?: () => void,
  ): Promise<boolean> {
    this.ocupado.set(true);
    this.erro.set('');
    try {
      const r = await acao();
      if (r === null) {
        return false;
      }
      depois?.();
      const inicio = typeof feito === 'function' ? feito() : feito;
      this.toast.sucesso(avisoDeFeriados(r, inicio));
      await Promise.all([
        this.carregar(this.aba()?.ano ?? new Date().getFullYear()),
        this.store.recarregarPainel(),
      ]);
      return true;
    } catch (e) {
      this.toast.erro(e);
      return false;
    } finally {
      this.ocupado.set(false);
    }
  }
}
