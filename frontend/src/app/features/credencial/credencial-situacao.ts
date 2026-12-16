import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';

import { TsChipTipo, TsStatusChipComponent } from '../../shared/ui/ts-status-chip';

/** Como a situação de uma credencial aparece (RN22, RN37). */
export interface VisaoSituacao {
  texto: string;
  tipo: TsChipTipo;
  /** Situação que pede a ajuda (credencial inválida ou ausente): vira botão. */
  ajuda: boolean;
}

/** "14:05" se for hoje; senão "02/12 14:05" (hora local). Vazio se não houver data. */
export function quando(rfc3339: string, hoje = new Date()): string {
  if (!rfc3339) {
    return '';
  }
  const d = new Date(rfc3339);
  if (Number.isNaN(d.getTime())) {
    return '';
  }
  const dois = (n: number) => String(n).padStart(2, '0');
  const hora = `${dois(d.getHours())}:${dois(d.getMinutes())}`;
  return d.toDateString() === hoje.toDateString()
    ? hora
    : `${dois(d.getDate())}/${dois(d.getMonth() + 1)} ${hora}`;
}

/**
 * Selo da situação de uma credencial de API (RF29) com TsStatusChip. Quando a
 * situação pede ajuda, o selo é um botão que emite (ajuda).
 */
@Component({
  selector: 'app-credencial-situacao',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [TsStatusChipComponent],
  template: `
    @let v = visao();
    @if (v.ajuda) {
      <button
        type="button"
        class="botao"
        [attr.data-testid]="testid()"
        [title]="titulo() || v.texto"
        (click)="ajuda.emit()"
      >
        <ts-status-chip [tipo]="v.tipo"
          >{{ v.texto }} <span class="icone" aria-hidden="true">?</span></ts-status-chip
        >
      </button>
    } @else {
      <ts-status-chip [attr.data-testid]="testid()" [tipo]="v.tipo" [title]="titulo() || v.texto">{{
        v.texto
      }}</ts-status-chip>
    }
  `,
  styles: `
    :host {
      display: inline-flex;
    }
    .botao {
      padding: 0;
      border: 0;
      background: none;
      cursor: pointer;
      font: inherit;
    }
    .botao ts-status-chip {
      text-decoration: underline;
    }
    .icone {
      display: inline-grid;
      place-items: center;
      width: 16px;
      height: 16px;
      border-radius: 50%;
      box-shadow: inset 0 0 0 1px currentColor;
      font-size: 11px;
    }
  `,
})
export class CredencialSituacaoComponent {
  readonly visao = input.required<VisaoSituacao>();
  /** Motivo técnico curto (sem segredo) para quem passar o mouse. */
  readonly titulo = input('');
  readonly testid = input.required<string>();
  readonly ajuda = output();
}
