import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatChipsModule } from '@angular/material/chips';
import { MatDialog } from '@angular/material/dialog';
import { firstValueFrom } from 'rxjs';

import { Cliente, Destinatario, TimesheetApi, mensagemDeErro } from '../../core/timesheet-api';
import { Toast } from '../../core/toast';
import { confirmar } from '../../shared/ui/ts-confirm-dialog';
import { TsCellDef, TsColumn, TsDataTableComponent } from '../../shared/ui/ts-data-table';
import { TsEmptyStateComponent } from '../../shared/ui/ts-empty-state';
import { TsStatusChipComponent } from '../../shared/ui/ts-status-chip';
import { DadosDestinatario, DestinatarioFormDialogComponent } from './destinatario-form-dialog';

/** Chip de um cliente amarrado ao destinatário. */
interface ChipCliente {
  id: number;
  nome: string;
  principal: boolean;
}

/**
 * Aba Destinatários de Configurações (RF07, DT-24): cadastro do app, não do
 * cliente selecionado. Cada destinatário mostra em chips os clientes amarrados
 * (★ = principal naquele cliente). Inserir, editar (botão, duplo clique ou
 * Enter) e excluir gravam na hora, sem o Salvar do diálogo. Envio por e-mail
 * fica para depois (DT-06); RN07 só vira aviso, por cliente.
 */
@Component({
  selector: 'app-destinatarios-form',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    MatButtonModule,
    MatChipsModule,
    TsDataTableComponent,
    TsCellDef,
    TsEmptyStateComponent,
    TsStatusChipComponent,
  ],
  template: `
    <p class="dica">
      Quem recebe o timesheet, de todos os clientes. Amarre cada pessoa a um ou mais clientes; ★ =
      principal naquele cliente. Cada ação grava na hora.
    </p>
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
        [tamanhoInicial]="5"
        [rotuloTotal]="total()"
        (rowActivate)="editar($event)"
      >
        <div tsTableTitle>
          @if (semPrincipal().length > 0) {
            <ts-status-chip tipo="idle" data-testid="sem-principal"
              >Sem destinatário principal: {{ semPrincipal().join(', ') }}</ts-status-chip
            >
          }
        </div>
        <div tsTableActions>
          <button mat-flat-button type="button" (click)="inserir()">Inserir novo</button>
        </div>
        <ng-template tsCell="clientes" let-d>
          @let chips = chipsDe(d);
          @if (chips.length === 0) {
            <span class="nenhum">Nenhum cliente</span>
          } @else {
            <mat-chip-set [attr.aria-label]="'Clientes de ' + d.nome">
              @for (c of chips; track c.id) {
                <mat-chip
                  data-testid="chip-cliente"
                  [class.principal]="c.principal"
                  [attr.title]="c.principal ? 'Principal em ' + c.nome : c.nome"
                  >{{ c.principal ? '★ ' : '' }}{{ c.nome }}</mat-chip
                >
              }
            </mat-chip-set>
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
  `,
  styles: `
    :host {
      display: block;
      padding-top: 12px;
      min-height: 320px;
    }
    .dica {
      margin: 0 0 8px;
      color: var(--ts-text-muted);
      font-size: 12px;
    }
    .nenhum {
      color: var(--ts-text-muted);
      font-size: 12px;
    }
    mat-chip.principal {
      font-weight: 600;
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
export class DestinatariosFormComponent {
  private readonly api = inject(TimesheetApi);
  private readonly toast = inject(Toast);
  private readonly dialog = inject(MatDialog);

  protected readonly colunas: TsColumn<Destinatario>[] = [
    { chave: 'nome', rotulo: 'Nome', largura: '22%' },
    { chave: 'email', rotulo: 'E-mail', largura: '28%' },
    { chave: 'clientes', rotulo: 'Clientes', largura: '32%' },
    { chave: 'acoes', rotulo: '', largura: '18%', alinhamento: 'direita' },
  ];
  protected readonly chave = (d: Destinatario) => d.id;

  protected readonly lista = signal<Destinatario[]>([]);
  protected readonly clientes = signal<Cliente[]>([]);
  protected readonly carregando = signal(true);
  protected readonly erro = signal('');
  private readonly nomes = computed(() => new Map(this.clientes().map((c) => [c.id, c.nome])));
  /** Clientes sem nenhum destinatário principal (RN07, por cliente). */
  protected readonly semPrincipal = computed(() => {
    if (this.lista().length === 0) {
      return [];
    }
    const comPrincipal = new Set(
      this.lista().flatMap((d) => d.clientes.filter((v) => v.principal).map((v) => v.clienteId)),
    );
    return this.clientes()
      .filter((c) => !comPrincipal.has(c.id))
      .map((c) => c.nome);
  });
  protected readonly total = computed(() => {
    const n = this.lista().length;
    return `${n} ${n === 1 ? 'destinatário' : 'destinatários'}`;
  });

  constructor() {
    void this.recarregar();
  }

  protected chipsDe(d: Destinatario): ChipCliente[] {
    return d.clientes.map((v) => ({
      id: v.clienteId,
      nome: this.nomes().get(v.clienteId) ?? `Cliente ${v.clienteId}`,
      principal: v.principal,
    }));
  }

  protected inserir(): Promise<void> {
    return this.abrirFormulario(null);
  }

  protected editar(d: Destinatario): Promise<void> {
    return this.abrirFormulario(d);
  }

  protected async excluir(d: Destinatario): Promise<void> {
    const n = d.clientes.length;
    const de = n === 0 ? '' : n === 1 ? ' Sai de 1 cliente.' : ` Sai de todos os ${n} clientes.`;
    const ok = await confirmar(this.dialog, {
      titulo: 'Excluir destinatário',
      mensagem: `Excluir ${d.nome} (${d.email})?${de}`,
      confirmar: 'Excluir',
      perigo: true,
    });
    if (!ok) {
      return;
    }
    try {
      await this.api.excluirDestinatario(d.id);
      this.toast.sucesso(`${d.nome} excluído`);
      await this.recarregar();
    } catch (e) {
      this.toast.erro(e);
    }
  }

  private async abrirFormulario(d: Destinatario | null): Promise<void> {
    const ref = this.dialog.open<DestinatarioFormDialogComponent, DadosDestinatario, Destinatario>(
      DestinatarioFormDialogComponent,
      { data: { destinatario: d, clientes: this.clientes() }, width: '520px' },
    );
    if (await firstValueFrom(ref.afterClosed())) {
      await this.recarregar();
    }
  }

  private async recarregar(): Promise<void> {
    try {
      const [lista, clientes] = await Promise.all([this.api.destinatarios(), this.api.clientes()]);
      this.lista.set(lista);
      this.clientes.set(clientes.clientes);
      this.erro.set('');
    } catch (e) {
      this.erro.set(mensagemDeErro(e));
    } finally {
      this.carregando.set(false);
    }
  }
}
