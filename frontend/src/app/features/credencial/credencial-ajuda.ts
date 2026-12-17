import { ChangeDetectionStrategy, Component, inject, input, signal } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatDialogModule } from '@angular/material/dialog';

import { TimesheetApi, mensagemDeErro } from '../../core/timesheet-api';
import { TsStatusChipComponent } from '../../shared/ui/ts-status-chip';

/** Texto do modal "Como criar…" de uma credencial de API (RF29). */
export interface AjudaCredencial {
  titulo: string;
  /** Passos em ordem; aceitam <b>. O link da página vai embaixo do primeiro. */
  passos: string[];
  /** Página onde se cria a credencial, mostrada em texto para copiar; vazia = sem página (SMTP). */
  pagina: string;
  /** Rótulo do botão que abre a página no navegador padrão. */
  botao: string;
  avisos: string[];
  /** Abre a página fora do app (pelo Go, RN24); sem página, não é chamado. */
  abrir: (api: TimesheetApi) => Promise<void>;
}

/**
 * Conteúdo do modal de ajuda de uma credencial de API (RF20, RF29): passos,
 * link em texto, avisos e o botão que abre a página no navegador padrão. Cada
 * serviço tem um diálogo fino que passa o seu texto (ex.: ajuda do token do Jira).
 */
@Component({
  selector: 'app-credencial-ajuda',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MatDialogModule, MatButtonModule, TsStatusChipComponent],
  template: `
    @let a = ajuda();
    <h2 mat-dialog-title>{{ a.titulo }}</h2>
    <mat-dialog-content>
      <ol>
        @for (passo of a.passos; track $index) {
          <li>
            <span [innerHTML]="passo"></span>
            @if ($first && a.pagina) {
              <span class="link mono" data-testid="link-tokens">{{ a.pagina }}</span>
            }
          </li>
        }
      </ol>
      <div class="avisos">
        @for (aviso of a.avisos; track $index) {
          <ts-status-chip tipo="info">{{ aviso }}</ts-status-chip>
        }
      </div>
      @if (erro()) {
        <p class="erro" role="alert">{{ erro() }}</p>
      }
    </mat-dialog-content>
    <mat-dialog-actions align="end">
      <button mat-button type="button" mat-dialog-close>Fechar</button>
      @if (a.pagina) {
        <button
          mat-flat-button
          type="button"
          data-testid="abrir-pagina-tokens"
          (click)="abrir()"
          cdkFocusInitial
        >
          {{ a.botao }}
        </button>
      }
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
export class CredencialAjudaComponent {
  private readonly api = inject(TimesheetApi);
  readonly ajuda = input.required<AjudaCredencial>();
  protected readonly erro = signal('');

  protected async abrir(): Promise<void> {
    try {
      await this.ajuda().abrir(this.api);
      this.erro.set('');
    } catch (e) {
      this.erro.set(mensagemDeErro(e));
    }
  }
}
