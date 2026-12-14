import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatDialog, MatDialogModule } from '@angular/material/dialog';

import { PAGINA_TOKENS, TimesheetApi, mensagemDeErro } from '../../core/timesheet-api';
import { TsStatusChipComponent } from '../../shared/ui/ts-status-chip';

/**
 * Modal "Como criar o token do Jira" (RF20, RN24): passos, botão que abre a
 * página de tokens no navegador padrão (não dentro do app) e o link em texto.
 * Abre por cima de outro diálogo sem fechá-lo.
 */
@Component({
  selector: 'app-jira-token-help-dialog',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MatDialogModule, MatButtonModule, TsStatusChipComponent],
  template: `
    <h2 mat-dialog-title>Como criar o token do Jira</h2>
    <mat-dialog-content>
      <ol>
        <li>
          Abra a página de tokens da Atlassian (botão abaixo). Se pedir, entre com a conta Atlassian
          da empresa.
          <span class="link mono" data-testid="link-tokens">{{ pagina }}</span>
        </li>
        <li>Clique em <b>Create API token</b>.</li>
        <li>Dê um nome, por exemplo <b>Timesheet</b>.</li>
        <li>
          Escolha a data de validade. O app não consegue ler a validade: ao vencer, a situação vira
          "Token inválido ou expirado".
        </li>
        <li>Clique em <b>Create</b> e depois em <b>Copy</b>. O token aparece uma vez só.</li>
        <li>Cole no campo Token da aba Jira, salve e use <b>Testar conexão</b>.</li>
      </ol>
      <div class="avisos">
        <ts-status-chip tipo="info">O token é pessoal: não compartilhe</ts-status-chip>
        <ts-status-chip tipo="info"
          >Não é preciso criar app em developer.atlassian.com</ts-status-chip
        >
        <ts-status-chip tipo="info"
          >Token vencido: crie outro e substitua na aba Jira</ts-status-chip
        >
      </div>
      @if (erro()) {
        <p class="erro" role="alert">{{ erro() }}</p>
      }
    </mat-dialog-content>
    <mat-dialog-actions align="end">
      <button mat-button type="button" mat-dialog-close>Fechar</button>
      <button
        mat-flat-button
        type="button"
        data-testid="abrir-pagina-tokens"
        (click)="abrir()"
        cdkFocusInitial
      >
        Abrir página de tokens
      </button>
    </mat-dialog-actions>
  `,
  styles: `
    ol {
      margin: 0;
      padding-left: 20px;
      line-height: 1.6;
    }
    li + li {
      margin-top: 4px;
    }
    .link {
      display: block;
      user-select: all;
      color: var(--ts-blue-600);
      font-size: 12px;
      word-break: break-all;
    }
    .mono {
      font-family: var(--ts-font-mono);
    }
    .avisos {
      display: flex;
      flex-wrap: wrap;
      gap: 8px;
      margin-top: 16px;
    }
    .avisos ts-status-chip {
      white-space: normal;
    }
    .erro {
      color: var(--ts-idle-fg);
    }
  `,
})
export class JiraTokenHelpDialogComponent {
  private readonly api = inject(TimesheetApi);
  protected readonly pagina = PAGINA_TOKENS;
  protected readonly erro = signal('');

  protected async abrir(): Promise<void> {
    try {
      await this.api.abrirPaginaTokens();
      this.erro.set('');
    } catch (e) {
      this.erro.set(mensagemDeErro(e));
    }
  }
}

/** Abre a ajuda do token por cima do que estiver aberto (RF20). */
export function abrirAjudaDoToken(dialog: MatDialog): void {
  dialog.open(JiraTokenHelpDialogComponent, { width: '560px', maxWidth: 'calc(100vw - 32px)' });
}
