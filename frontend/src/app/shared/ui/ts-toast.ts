import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { MAT_SNACK_BAR_DATA, MatSnackBarRef } from '@angular/material/snack-bar';

/** Tipo do aviso: cor e ícone do toast. */
export type TsToastTipo = 'sucesso' | 'info' | 'aviso' | 'erro';

/** O que o toast mostra; acao = botão de texto (ex.: "Mostrar na pasta"). */
export interface TsToastDados {
  tipo: TsToastTipo;
  mensagem: string;
  acao?: string;
}

const ICONES: Record<TsToastTipo, string> = { sucesso: '✓', info: 'i', aviso: '!', erro: '✕' };
const ROTULOS: Record<TsToastTipo, string> = {
  sucesso: 'Sucesso',
  info: 'Informação',
  aviso: 'Atenção',
  erro: 'Erro',
};

/**
 * Toast do app (DT-29): cartão flutuante no canto superior direito, com ícone
 * e cor do tipo; o Toast (core/toast.ts) abre e fecha. Com ação, o botão
 * fecha o toast e avisa quem abriu.
 */
@Component({
  selector: 'ts-toast',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '[class]': '"ts-toast " + dados.tipo', 'data-testid': 'toast' },
  template: `
    <span class="icone" role="img" [attr.aria-label]="rotulo">{{ icone }}</span>
    <span class="mensagem">{{ dados.mensagem }}</span>
    @if (dados.acao) {
      <button type="button" class="acao" (click)="ref.dismissWithAction()">
        {{ dados.acao }}
      </button>
    }
    <button type="button" class="fechar" aria-label="Fechar aviso" (click)="ref.dismiss()">
      ×
    </button>
  `,
  styles: `
    :host {
      display: flex;
      align-items: center;
      gap: 10px;
      padding: 10px 8px 10px 12px;
      border-left: 4px solid var(--cor);
      border-radius: var(--ts-radius-sm);
      color: var(--ts-text);
      font-size: 13px;
      line-height: 1.4;
    }
    :host(.sucesso) {
      --cor: var(--ts-absence);
      --fundo: var(--ts-absence-bg);
    }
    :host(.info) {
      --cor: var(--ts-blue-600);
      --fundo: var(--ts-blue-50);
    }
    :host(.aviso) {
      --cor: var(--ts-warn-fg);
      --fundo: var(--ts-warn-bg);
    }
    :host(.erro) {
      --cor: var(--ts-idle-fg);
      --fundo: var(--ts-idle-bg);
    }
    .icone {
      flex: none;
      display: grid;
      place-items: center;
      width: 22px;
      height: 22px;
      border-radius: 50%;
      background: var(--fundo);
      color: var(--cor);
      font-weight: 700;
      font-size: 12px;
    }
    .mensagem {
      flex: 1;
      overflow-wrap: anywhere;
    }
    button {
      flex: none;
      border: 0;
      background: none;
      cursor: pointer;
      font: inherit;
    }
    .acao {
      padding: 4px 8px;
      border-radius: var(--ts-radius-sm);
      color: var(--ts-blue-600);
      font-weight: 600;
    }
    .acao:hover,
    .fechar:hover {
      background: var(--ts-canvas);
    }
    .fechar {
      width: 24px;
      height: 24px;
      border-radius: 50%;
      color: var(--ts-text-muted);
      font-size: 16px;
      line-height: 1;
    }
  `,
})
export class TsToastComponent {
  protected readonly dados = inject<TsToastDados>(MAT_SNACK_BAR_DATA);
  protected readonly ref = inject<MatSnackBarRef<TsToastComponent>>(MatSnackBarRef);
  protected readonly icone = ICONES[this.dados.tipo];
  protected readonly rotulo = ROTULOS[this.dados.tipo];
}
