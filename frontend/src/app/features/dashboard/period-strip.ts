import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';

import { DiaPainel } from '../../core/timesheet-api';
import { dataBr } from '../../shared/ui/date-br.pipe';

const DESCRICAO: Record<string, string> = {
  ticket: 'com lançamento',
  ausencia: 'ausência',
  fimDeSemana: 'fim de semana',
  pendente: 'sem lançamento',
};

/** Faixa de dias do período, colorida pela situação; clique leva ao dia. */
@Component({
  selector: 'app-period-strip',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @for (dia of dias(); track dia.data) {
      <button
        type="button"
        [class]="dia.situacao"
        [class.hoje]="dia.hoje"
        [title]="descricao(dia)"
        [attr.aria-label]="descricao(dia)"
        (click)="daySelect.emit(dia.data)"
      >
        <span class="letra">{{ dia.dia.charAt(0).toUpperCase() }}</span>
        <span class="numero">{{ dia.numero }}</span>
      </button>
    }
  `,
  styles: `
    :host {
      display: grid;
      grid-template-columns: repeat(auto-fit, minmax(22px, 1fr));
      gap: 4px;
    }
    button {
      display: flex;
      flex-direction: column;
      align-items: center;
      padding: 4px 0;
      border: 2px solid transparent;
      border-radius: var(--ts-radius-sm);
      background: rgb(255 255 255 / 10%);
      color: #fff;
      font: inherit;
      cursor: pointer;
    }
    button:hover {
      filter: brightness(1.15);
    }
    .letra {
      font-size: 10px;
      opacity: 0.75;
    }
    .numero {
      font-size: 13px;
      font-weight: 600;
      font-variant-numeric: tabular-nums;
    }
    .ticket {
      background: var(--ts-blue-600);
    }
    .ausencia {
      background: var(--ts-absence);
    }
    .fimDeSemana {
      background: rgb(255 255 255 / 6%);
      color: rgb(255 255 255 / 55%);
    }
    .pendente {
      background: var(--ts-idle-bg);
      color: var(--ts-idle-fg);
    }
    .hoje {
      border-color: var(--ts-today);
    }
  `,
})
export class PeriodStripComponent {
  readonly dias = input.required<readonly DiaPainel[]>();
  readonly daySelect = output<string>();

  protected descricao(dia: DiaPainel): string {
    const hoje = dia.hoje ? ', hoje' : '';
    return `${dataBr(dia.data)} (${dia.dia}): ${DESCRICAO[dia.situacao] ?? dia.situacao}${hoje}`;
  }
}
