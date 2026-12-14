import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatDialog, MatDialogModule } from '@angular/material/dialog';
import { firstValueFrom } from 'rxjs';

import { Destinatario, TimesheetApi, mensagemDeErro } from '../../core/timesheet-api';
import { confirmar } from '../../shared/ui/ts-confirm-dialog';
import { TsCellDef, TsColumn, TsDataTableComponent } from '../../shared/ui/ts-data-table';
import { TsEmptyStateComponent } from '../../shared/ui/ts-empty-state';
import { TsStatusChipComponent } from '../../shared/ui/ts-status-chip';
import { DestinatarioFormDialogComponent } from './destinatario-form-dialog';

/**
 * Editar > Destinatários (RF07): lista paginada com nome, e-mail e principal;
 * inserir, editar (botão, duplo clique ou Enter) e excluir com confirmação.
 * Envio por e-mail fica para depois (DT-06); RN07 só vira aviso.
 */
@Component({
  selector: 'app-destinatarios-dialog',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    MatDialogModule,
    MatButtonModule,
    TsDataTableComponent,
    TsCellDef,
    TsEmptyStateComponent,
    TsStatusChipComponent,
  ],
  template: `
    <h2 mat-dialog-title>Destinatários</h2>
    <mat-dialog-content class="corpo">
      @if (!carregando() && lista().length === 0) {
        <ts-empty-state
          titulo="Nenhum destinatário"
          texto="Cadastre quem recebe o timesheet; o envio por e-mail virá depois."
        >
          <button mat-flat-button type="button" (click)="inserir()">Inserir novo</button>
        </ts-empty-state>
      } @else {
        <ts-data-table
          [dados]="lista()"
          [colunas]="colunas"
          [chaveLinha]="chave"
          [carregando]="carregando()"
          [tamanhos]="[5, 10, 20]"
          [tamanhoInicial]="10"
          [rotuloTotal]="total()"
          (rowActivate)="editar($event)"
        >
          <div tsTableTitle>
            @if (semPrincipal()) {
              <ts-status-chip tipo="idle" data-testid="sem-principal"
                >Nenhum destinatário principal</ts-status-chip
              >
            }
          </div>
          <div tsTableActions>
            <button mat-flat-button type="button" (click)="inserir()">Inserir novo</button>
          </div>
          <ng-template tsCell="principal" let-d>
            @if (d.principal) {
              <ts-status-chip tipo="info">Principal</ts-status-chip>
            }
          </ng-template>
          <ng-template tsCell="acoes" let-d>
            <button
              mat-button
              type="button"
              [attr.aria-label]="'Editar ' + d.nome"
              (click)="editar(d)"
            >
              Editar
            </button>
            <button
              mat-button
              type="button"
              class="perigo"
              [attr.aria-label]="'Excluir ' + d.nome"
              (click)="excluir(d)"
            >
              Excluir
            </button>
          </ng-template>
        </ts-data-table>
      }
      @if (erro()) {
        <p class="erro" role="alert">{{ erro() }}</p>
      }
    </mat-dialog-content>
    <mat-dialog-actions align="end">
      <button mat-button type="button" mat-dialog-close>Fechar</button>
    </mat-dialog-actions>
  `,
  styles: `
    .corpo {
      min-height: 320px;
    }
    .perigo {
      color: #b3261e;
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
export class DestinatariosDialogComponent {
  private readonly api = inject(TimesheetApi);
  private readonly dialog = inject(MatDialog);

  protected readonly colunas: TsColumn<Destinatario>[] = [
    { chave: 'nome', rotulo: 'Nome', largura: '30%' },
    { chave: 'email', rotulo: 'E-mail', largura: '38%' },
    { chave: 'principal', rotulo: 'Principal', largura: '12%' },
    { chave: 'acoes', rotulo: '', largura: '20%', alinhamento: 'direita' },
  ];
  protected readonly chave = (d: Destinatario) => d.id;

  protected readonly lista = signal<Destinatario[]>([]);
  protected readonly carregando = signal(true);
  protected readonly erro = signal('');
  protected readonly semPrincipal = computed(
    () => this.lista().length > 0 && !this.lista().some((d) => d.principal),
  );
  protected readonly total = computed(() => {
    const n = this.lista().length;
    return `${n} ${n === 1 ? 'destinatário' : 'destinatários'}`;
  });

  constructor() {
    void this.recarregar();
  }

  protected inserir(): Promise<void> {
    return this.abrirFormulario(null);
  }

  protected editar(d: Destinatario): Promise<void> {
    return this.abrirFormulario(d);
  }

  protected async excluir(d: Destinatario): Promise<void> {
    const ok = await confirmar(this.dialog, {
      titulo: 'Excluir destinatário',
      mensagem: `Excluir ${d.nome} (${d.email})?`,
      confirmar: 'Excluir',
      perigo: true,
    });
    if (!ok) {
      return;
    }
    try {
      await this.api.excluirDestinatario(d.id);
      await this.recarregar();
    } catch (e) {
      this.erro.set(mensagemDeErro(e));
    }
  }

  private async abrirFormulario(d: Destinatario | null): Promise<void> {
    const ref = this.dialog.open<
      DestinatarioFormDialogComponent,
      Destinatario | null,
      Destinatario
    >(DestinatarioFormDialogComponent, { data: d, width: '460px' });
    if (await firstValueFrom(ref.afterClosed())) {
      await this.recarregar();
    }
  }

  private async recarregar(): Promise<void> {
    try {
      this.lista.set(await this.api.destinatarios());
      this.erro.set('');
    } catch (e) {
      this.erro.set(mensagemDeErro(e));
    } finally {
      this.carregando.set(false);
    }
  }
}
