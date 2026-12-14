import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';

/** Indicador: rótulo, valor, sufixo, barra de progresso opcional e dica. */
@Component({
  selector: 'ts-stat-tile',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <span class="rotulo">{{ rotulo() }}</span>
    <span class="valor">
      {{ valor() }}
      @if (sufixo()) {
        <small>{{ sufixo() }}</small>
      }
    </span>
    @if (percentual() !== null) {
      <span
        class="barra"
        role="progressbar"
        [attr.aria-valuenow]="percentual()"
        aria-valuemin="0"
        aria-valuemax="100"
        [attr.aria-label]="rotulo()"
      >
        <span [style.width.%]="percentual()"></span>
      </span>
    }
    @if (dica()) {
      <span class="dica">{{ dica() }}</span>
    }
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      gap: 6px;
      min-width: 0;
      padding: 14px 18px;
      border-radius: var(--ts-radius-md);
      background: var(--ts-navy-800);
      color: #fff;
    }
    .rotulo {
      font-size: 12px;
      opacity: 0.8;
    }
    .valor {
      font-size: 28px;
      font-weight: 600;
      font-variant-numeric: tabular-nums;
      line-height: 1.1;
    }
    small {
      font-size: 14px;
      font-weight: 400;
      opacity: 0.8;
    }
    .barra {
      height: 4px;
      border-radius: 2px;
      background: rgb(255 255 255 / 18%);
      overflow: hidden;
    }
    .barra span {
      display: block;
      height: 100%;
      background: #fff;
    }
    .dica {
      font-size: 12px;
      opacity: 0.8;
    }
  `,
})
export class TsStatTileComponent {
  readonly rotulo = input.required<string>();
  readonly valor = input.required<string | number>();
  readonly sufixo = input('');
  /** Progresso de 0 a 1; null esconde a barra. */
  readonly progresso = input<number | null>(null);
  readonly dica = input('');

  protected readonly percentual = computed(() => {
    const p = this.progresso();
    return p === null ? null : Math.round(Math.min(Math.max(p, 0), 1) * 100);
  });
}
