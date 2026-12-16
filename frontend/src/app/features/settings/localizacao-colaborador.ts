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
import { MatButtonModule } from '@angular/material/button';
import { MatDialog } from '@angular/material/dialog';

import { AbaFeriados, TimesheetApi, mensagemDeErro } from '../../core/timesheet-api';
import { salvarComDiferencas } from './diferencas-dialog';
import { Alteracao } from './feriados-secoes';
import { MunicipioCamposComponent, SEM_MUNICIPIO } from './municipio-campos';

/**
 * Localização do colaborador (RF22, RN31, RN40): UF e município da lista do
 * IBGE, sempre editáveis. Detectar só pré-preenche; Salvar com cidade nova
 * abre a janela de diferenças (RF30).
 */
@Component({
  selector: 'app-localizacao-colaborador',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MatButtonModule, MunicipioCamposComponent],
  template: `
    <section aria-labelledby="sec-localizacao">
      <h3 id="sec-localizacao">Localização do colaborador</h3>
      <div class="linha-form">
        <app-municipio-campos
          prefixo="localizacao"
          [estados]="aba().estados"
          [(municipio)]="escolhido"
        />
        <button
          mat-stroked-button
          type="button"
          data-testid="detectar-localizacao"
          [disabled]="detectando()"
          (click)="detectar()"
        >
          {{ detectando() ? 'Detectando…' : 'Detectar localização' }}
        </button>
        <button
          mat-flat-button
          type="button"
          data-testid="salvar-localizacao"
          [disabled]="!mudou()"
          (click)="salvar()"
        >
          Salvar
        </button>
      </div>
      @if (aviso()) {
        <p class="hint" data-testid="aviso-deteccao">{{ aviso() }}</p>
      }
      <p class="hint">
        @if (aba().localizacao.ibge) {
          Clientes com "Localização do colaborador" recebem os feriados estaduais e municipais de
          {{ aba().localizacao.nome }}/{{ aba().localizacao.uf }}.
        } @else {
          Informe a localização para feriados estaduais e municipais.
        }
      </p>
    </section>
  `,
  styles: `
    .linha-form {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: 8px 12px;
    }
    app-municipio-campos {
      flex: 1 1 420px;
    }
    .hint {
      margin: 8px 0;
      color: var(--ts-text-muted);
      font-size: 13px;
    }
  `,
})
export class LocalizacaoColaboradorComponent {
  private readonly api = inject(TimesheetApi);
  private readonly dialog = inject(MatDialog);

  readonly aba = input.required<AbaFeriados>();
  readonly alterar = output<Alteracao>();

  protected readonly escolhido = linkedSignal(() => this.aba().localizacao);
  protected readonly mudou = computed(
    () => this.escolhido().ibge !== 0 && this.escolhido().ibge !== this.aba().localizacao.ibge,
  );
  protected readonly detectando = signal(false);
  protected readonly aviso = signal('');

  protected async detectar(): Promise<void> {
    this.detectando.set(true);
    this.aviso.set('');
    try {
      const d = await this.api.detectarLocalizacao();
      if (d.municipio.ibge) {
        this.escolhido.set(d.municipio);
      } else if (d.uf) {
        this.escolhido.set({ ...SEM_MUNICIPIO, uf: d.uf });
      }
      this.aviso.set(d.mensagem);
    } catch (e) {
      this.aviso.set(mensagemDeErro(e));
    } finally {
      this.detectando.set(false);
    }
  }

  protected salvar(): void {
    const pedido = {
      alvo: 'colaborador',
      ibge: this.escolhido().ibge,
      fonte: '',
      incluirFacultativos: false,
    };
    this.alterar.emit({
      feito: 'Localização salva',
      acao: async () => {
        const r = await salvarComDiferencas(this.api, this.dialog, pedido, this.aba().ano);
        if (r === null) {
          this.escolhido.set(this.aba().localizacao); // Cancelar volta à cidade gravada
        }
        return r;
      },
      depois: () => this.aviso.set(''),
    });
  }
}
