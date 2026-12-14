import { ChangeDetectionStrategy, Component, computed, input, output } from '@angular/core';

import { Painel } from '../../core/timesheet-api';
import { TsStatTileComponent } from '../../shared/ui/ts-stat-tile';
import { PeriodStripComponent } from './period-strip';

/** Cabeçalho navy: identidade da planilha (RN05), indicadores e faixa de dias. */
@Component({
  selector: 'app-period-header',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [TsStatTileComponent, PeriodStripComponent],
  template: `
    <div class="identidade">
      @if (painel().logo) {
        <img
          [src]="painel().logo"
          alt="Logomarca"
          [style.background]="painel().logoFundo || null"
        />
      }
      <div>
        <h1>{{ painel().cabecalho.titulo }}</h1>
        <p>
          {{ painel().cabecalho.colaborador || 'Colaborador não definido' }}
          @if (painel().cabecalho.perfil) {
            · {{ painel().cabecalho.perfil }}
          }
          @if (painel().cabecalho.projeto) {
            · {{ painel().cabecalho.projeto }}
          }
        </p>
      </div>
    </div>
    <div class="indicadores">
      <ts-stat-tile
        rotulo="Horas lançadas"
        [valor]="ind().horasLancadas"
        [sufixo]="'de ' + ind().horasPrevistas"
        [progresso]="progressoHoras()"
      />
      <ts-stat-tile
        rotulo="Dias úteis com lançamento"
        [valor]="ind().diasComTicket"
        [sufixo]="'de ' + ind().diasEsperados"
        [progresso]="progressoDias()"
        [dica]="dicaAusencias()"
      />
      <ts-stat-tile
        rotulo="Pendências"
        [valor]="ind().pendencias"
        dica="dias úteis sem ticket nem ausência"
      />
    </div>
    <app-period-strip [dias]="painel().dias" (daySelect)="daySelect.emit($event)" />
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      gap: 16px;
      padding: 20px 32px 68px;
      background: var(--ts-navy-900);
      color: #fff;
    }
    .identidade {
      display: flex;
      align-items: center;
      gap: 16px;
    }
    img {
      max-height: 44px;
      max-width: 140px;
      padding: 4px 8px;
      border-radius: var(--ts-radius-sm);
      background: #fff;
    }
    h1 {
      margin: 0;
      font-size: 20px;
      font-weight: 600;
    }
    p {
      margin: 2px 0 0;
      font-size: 13px;
      opacity: 0.8;
    }
    .indicadores {
      display: grid;
      grid-template-columns: repeat(3, minmax(0, 1fr));
      gap: 12px;
    }
  `,
})
export class PeriodHeaderComponent {
  readonly painel = input.required<Painel>();
  readonly daySelect = output<string>();

  protected readonly ind = computed(() => this.painel().indicadores);
  protected readonly progressoHoras = computed(() =>
    fracao(this.ind().minutosLancados, this.ind().minutosPrevistos),
  );
  protected readonly progressoDias = computed(() =>
    fracao(this.ind().diasComTicket, this.ind().diasEsperados),
  );
  protected readonly dicaAusencias = computed(() => {
    const n = this.ind().ausencias;
    return n === 0 ? 'sem ausências' : n === 1 ? '1 ausência' : `${n} ausências`;
  });
}

function fracao(parte: number, total: number): number {
  return total > 0 ? parte / total : 0;
}
