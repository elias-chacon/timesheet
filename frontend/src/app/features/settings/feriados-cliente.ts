import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  input,
  linkedSignal,
  output,
  signal,
} from '@angular/core';
import { FormsModule } from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { MatCheckboxModule } from '@angular/material/checkbox';
import { MatDialog } from '@angular/material/dialog';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';
import { MatRadioModule } from '@angular/material/radio';
import { MatSelectModule } from '@angular/material/select';

import { AbaFeriados, FeriadoLocalTela, TimesheetApi } from '../../core/timesheet-api';
import { dataBr } from '../../shared/ui/date-br.pipe';
import { confirmar } from '../../shared/ui/ts-confirm-dialog';
import { salvarComDiferencas } from './diferencas-dialog';
import { Alteracao } from './feriados-secoes';
import { MunicipioCamposComponent } from './municipio-campos';
import { escolherReplicacao } from './replicar-dialog';

const LOCAL_VAZIO: FeriadoLocalTela = {
  id: 0,
  data: '',
  motivo: '',
  repete: false,
  abrangencia: 'municipal',
  origem: 'manual',
  facultativo: false,
  local: '',
  clientes: [],
};

/**
 * Feriados estaduais e municipais do cliente selecionado (RF23, RF31, RF32,
 * RN41): de onde vêm (localização do colaborador ou do cliente), pontos
 * facultativos e a lista do ano com inclusão, edição e exclusão. Salvar um
 * local com vários clientes abre a replicação; excluir tira só deste cliente.
 */
@Component({
  selector: 'app-feriados-cliente',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    FormsModule,
    MatButtonModule,
    MatCheckboxModule,
    MatFormFieldModule,
    MatInputModule,
    MatRadioModule,
    MatSelectModule,
    MunicipioCamposComponent,
  ],
  template: `
    <section aria-labelledby="sec-locais">
      <h3 id="sec-locais">Estaduais e municipais · {{ aba().cliente.nome }}</h3>

      <div class="config">
        <span id="fonte-rotulo" class="rotulo">Feriados estaduais e municipais de</span>
        <mat-radio-group
          aria-labelledby="fonte-rotulo"
          [value]="fonte()"
          (change)="fonte.set($event.value)"
        >
          <mat-radio-button value="colaborador" data-testid="fonte-colaborador">
            Localização do colaborador
          </mat-radio-button>
          <mat-radio-button value="cliente" data-testid="fonte-cliente">
            Localização do cliente
          </mat-radio-button>
        </mat-radio-group>
        @if (fonte() === 'cliente') {
          <app-municipio-campos
            prefixo="cliente"
            [estados]="aba().estados"
            [(municipio)]="municipioCliente"
          />
        }
        <div class="linha-form">
          <mat-checkbox
            data-testid="incluir-facultativos"
            [checked]="facultativos()"
            (change)="facultativos.set($event.checked)"
          >
            Incluir pontos facultativos
          </mat-checkbox>
          <button
            mat-stroked-button
            type="button"
            data-testid="salvar-feriados-cliente"
            [disabled]="!configMudou() || (fonte() === 'cliente' && !municipioCliente().ibge)"
            (click)="salvarConfig()"
          >
            Salvar
          </button>
        </div>
      </div>

      @if (semLocalizacao()) {
        <p class="aviso" role="note">Informe a localização para feriados estaduais e municipais.</p>
      } @else {
        <p class="hint">
          Feriados de {{ aba().cliente.efetiva.nome }}/{{ aba().cliente.efetiva.uf }}. Excluir tira
          só deste cliente.
        </p>
      }
      @if (aba().pendentes.length && !semLocalizacao()) {
        <p class="aviso" role="note" data-testid="feriados-pendentes">
          Feriados de {{ aba().ano }} ({{ aba().pendentes.join(', ') }}) não carregados:
          {{ chaveSalva() ? 'use Buscar na API' : 'informe a chave da API acima' }} ou cadastre à
          mão.
        </p>
      }
      <div class="linha-form">
        <button
          mat-stroked-button
          type="button"
          data-testid="buscar-na-api"
          [disabled]="!!dicaBuscar()"
          [title]="dicaBuscar()"
          (click)="buscar()"
        >
          Buscar na API
        </button>
        @if (dicaBuscar()) {
          <span class="hint" data-testid="dica-buscar">{{ dicaBuscar() }}</span>
        }
      </div>
      @for (a of avisosBusca(); track a) {
        <p class="aviso" role="note" data-testid="aviso-busca">{{ a }}</p>
      }

      <form class="linha-form" data-testid="form-local" (ngSubmit)="salvarLocal()">
        <mat-form-field subscriptSizing="dynamic">
          <mat-label>Data</mat-label>
          <input
            matInput
            type="date"
            name="data"
            data-testid="local-data"
            [min]="aba().anoAtual + '-01-01'"
            [disabled]="semLocalizacao()"
            [ngModel]="local().data"
            (ngModelChange)="mudar({ data: $event })"
            required
          />
        </mat-form-field>
        <mat-form-field class="motivo" subscriptSizing="dynamic">
          <mat-label>Motivo</mat-label>
          <input
            matInput
            name="motivo"
            maxlength="100"
            data-testid="local-motivo"
            [disabled]="semLocalizacao()"
            [ngModel]="local().motivo"
            (ngModelChange)="mudar({ motivo: $event })"
            required
          />
        </mat-form-field>
        <mat-form-field class="abrangencia" subscriptSizing="dynamic">
          <mat-label>Abrangência</mat-label>
          <mat-select
            name="abrangencia"
            data-testid="local-abrangencia"
            [disabled]="semLocalizacao()"
            [ngModel]="local().abrangencia"
            (ngModelChange)="mudar({ abrangencia: $event })"
          >
            <mat-option value="municipal">Municipal</mat-option>
            <mat-option value="estadual">Estadual</mat-option>
          </mat-select>
        </mat-form-field>
        <mat-checkbox
          name="repete"
          [disabled]="semLocalizacao()"
          [ngModel]="local().repete"
          (ngModelChange)="mudar({ repete: $event })"
        >
          Repete?
        </mat-checkbox>
        <button mat-flat-button type="submit" [disabled]="semLocalizacao()">
          {{ local().id ? 'Salvar' : 'Incluir' }}
        </button>
        @if (local().id) {
          <button mat-button type="button" (click)="local.set(vazio())">Cancelar</button>
        }
      </form>

      <table class="lista" aria-label="Feriados estaduais e municipais">
        <thead>
          <tr>
            <th scope="col">Data</th>
            <th scope="col">Motivo</th>
            <th scope="col">Abrangência</th>
            <th scope="col">Repete</th>
            <th scope="col">Origem</th>
            <th scope="col"><span class="cdk-visually-hidden">Ações</span></th>
          </tr>
        </thead>
        <tbody>
          @for (f of aba().locais; track f.id) {
            <tr [class.facultativo]="f.facultativo" [attr.data-testid]="'local-' + f.data">
              <td class="data">{{ dataBr(f.data) }}</td>
              <td>
                {{ f.motivo }}
                @if (f.facultativo) {
                  <span class="chip">Ponto facultativo</span>
                }
              </td>
              <td>{{ f.abrangencia === 'estadual' ? 'Estadual' : 'Municipal' }} · {{ f.local }}</td>
              <td>{{ f.repete ? 'Sim' : '' }}</td>
              <td>{{ f.origem === 'referencia' ? 'Referência' : 'Manual' }}</td>
              <td class="acoes">
                <button
                  mat-button
                  type="button"
                  [attr.aria-label]="'Editar ' + f.motivo"
                  (click)="local.set({ ...f })"
                >
                  Editar
                </button>
                <button
                  mat-button
                  type="button"
                  [attr.aria-label]="'Excluir ' + f.motivo"
                  (click)="excluir(f)"
                >
                  Excluir
                </button>
              </td>
            </tr>
          } @empty {
            <tr>
              <td colspan="6" class="vazio">Nenhum feriado estadual ou municipal neste ano.</td>
            </tr>
          }
        </tbody>
      </table>
    </section>
  `,
  styles: `
    h3 {
      margin: 16px 0 12px;
      color: var(--ts-navy-900);
      font-size: 14px;
      font-weight: 600;
    }
    .config {
      display: flex;
      flex-direction: column;
      gap: 8px;
      margin-bottom: 8px;
    }
    .rotulo {
      font-size: 13px;
    }
    mat-radio-group {
      display: flex;
      gap: 16px;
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
    .abrangencia {
      width: 140px;
    }
    .hint,
    .vazio {
      color: var(--ts-text-muted);
      font-size: 13px;
    }
    .aviso {
      padding: 8px 12px;
      border-radius: var(--ts-radius-sm);
      background: var(--ts-idle-bg);
      color: var(--ts-idle-fg);
      font-size: 13px;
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
  `,
})
export class FeriadosClienteComponent {
  private readonly api = inject(TimesheetApi);
  private readonly dialog = inject(MatDialog);

  readonly aba = input.required<AbaFeriados>();
  /** Há chave da feriadosapi no cofre (RF24). */
  readonly chaveSalva = input(false);
  readonly alterar = output<Alteracao>();

  protected readonly fonte = linkedSignal(() => this.aba().cliente.fonte);
  protected readonly municipioCliente = linkedSignal(() => this.aba().cliente.municipio);
  protected readonly facultativos = linkedSignal(() => this.aba().cliente.incluirFacultativos);
  protected readonly configMudou = computed(() => {
    const c = this.aba().cliente;
    return (
      this.fonte() !== c.fonte ||
      this.facultativos() !== c.incluirFacultativos ||
      (this.fonte() === 'cliente' && this.municipioCliente().ibge !== c.municipio.ibge)
    );
  });
  protected readonly semLocalizacao = computed(() => !this.aba().cliente.efetiva.ibge);
  /** Por que o Buscar na API está desabilitado (RF24); vazio = habilitado. */
  protected readonly dicaBuscar = computed(() => {
    if (!this.chaveSalva()) {
      return 'Informe a chave da API acima';
    }
    return this.semLocalizacao() ? 'Informe a localização' : '';
  });
  /** O que falhou na última busca (fora do plano, limite…), até a próxima. */
  protected readonly avisosBusca = signal<string[]>([]);
  protected readonly local = signal<FeriadoLocalTela>({ ...LOCAL_VAZIO });
  protected readonly vazio = () => ({ ...LOCAL_VAZIO });
  protected readonly dataBr = dataBr;

  protected mudar(parte: Partial<FeriadoLocalTela>): void {
    this.local.update((f) => ({ ...f, ...parte }));
  }

  protected salvarConfig(): void {
    const pedido = {
      alvo: 'cliente',
      fonte: this.fonte(),
      ibge: this.fonte() === 'cliente' ? this.municipioCliente().ibge : 0,
      incluirFacultativos: this.facultativos(),
    };
    this.alterar.emit({
      feito: 'Feriados do cliente salvos',
      acao: async () => {
        const r = await salvarComDiferencas(this.api, this.dialog, pedido, this.aba().ano);
        if (r === null) {
          const c = this.aba().cliente; // Cancelar volta ao que está gravado
          this.fonte.set(c.fonte);
          this.municipioCliente.set(c.municipio);
          this.facultativos.set(c.incluirFacultativos);
        }
        return r;
      },
    });
  }

  /** Buscar na API (RF24): estaduais e municipais do ano; mostra quantos entraram e o que falhou. */
  protected buscar(): void {
    let entraram = 0;
    this.avisosBusca.set([]);
    this.alterar.emit({
      feito: () =>
        entraram === 1 ? '1 feriado entrou da API' : `${entraram} feriados entraram da API`,
      acao: async () => {
        const r = await this.api.buscarNaAPI(this.aba().ano);
        entraram = r.entraram;
        this.avisosBusca.set(r.avisos);
        return r.preenchido;
      },
    });
  }

  protected salvarLocal(): void {
    const f = this.local();
    this.alterar.emit({
      feito: f.id ? 'Feriado salvo' : 'Feriado incluído',
      acao: async () => {
        let replicar: number[] = [];
        if (this.aba().variosClientes) {
          const opcoes = await this.api.opcoesReplicacao(f);
          if (opcoes.length > 0) {
            const escolha = await escolherReplicacao(this.dialog, {
              motivo: f.motivo,
              edicao: f.id !== 0,
              opcoes,
            });
            if (escolha === null) {
              return null;
            }
            replicar = escolha;
          }
        }
        return this.api.salvarFeriadoLocal(f, replicar);
      },
      depois: () => this.local.set({ ...LOCAL_VAZIO }),
    });
  }

  protected async excluir(f: FeriadoLocalTela): Promise<void> {
    const continua = f.clientes.length ? ` Continua em ${f.clientes.join(', ')}.` : '';
    const ok = await confirmar(this.dialog, {
      titulo: 'Excluir feriado',
      mensagem: `Tirar ${f.motivo} (${dataBr(f.data)}) de ${this.aba().cliente.nome}? Os dias preenchidos com ele neste cliente são limpos.${continua}`,
      confirmar: 'Excluir',
      perigo: true,
    });
    if (ok) {
      this.alterar.emit({
        feito: 'Feriado excluído',
        acao: () => this.api.excluirFeriadoLocal(f.id),
      });
    }
  }
}
