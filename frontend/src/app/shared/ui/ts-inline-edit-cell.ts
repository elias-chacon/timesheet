import {
  AfterViewInit,
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  input,
  linkedSignal,
  output,
  viewChild,
} from '@angular/core';
import { MatSelect, MatSelectModule } from '@angular/material/select';

/** Célula em edição: texto ou seleção. Enter/✓ salva, Esc/✕ cancela. */
@Component({
  selector: 'ts-inline-edit-cell',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MatSelectModule],
  template: `
    @if (tipo() === 'selecao') {
      <mat-select
        #selecao
        class="campo"
        [value]="atual()"
        (selectionChange)="salvar.emit($event.value)"
        (keydown.escape)="cancelar.emit()"
        [attr.aria-label]="rotulo()"
        panelWidth="auto"
      >
        <mat-option value="">—</mat-option>
        @for (opcao of opcoesComAtual(); track opcao) {
          <mat-option [value]="opcao">{{ opcao }}</mat-option>
        }
      </mat-select>
    } @else {
      <input
        #texto
        class="campo"
        [value]="atual()"
        (input)="atual.set(texto.value)"
        (keydown.enter)="salvar.emit(atual())"
        (keydown.escape)="cancelar.emit()"
        [attr.aria-label]="rotulo()"
        [attr.maxlength]="maximo()"
      />
    }
    <button
      type="button"
      class="ok"
      (click)="salvar.emit(atual())"
      aria-label="Salvar"
      title="Salvar (Enter)"
    >
      ✓
    </button>
    <button
      type="button"
      class="nao"
      (click)="cancelar.emit()"
      aria-label="Cancelar"
      title="Cancelar (Esc)"
    >
      ✕
    </button>
  `,
  styles: `
    :host {
      display: flex;
      align-items: center;
      gap: 4px;
      min-width: 0;
    }
    .campo {
      flex: 1;
      min-width: 0;
      height: 30px;
      box-sizing: border-box;
      padding: 0 8px;
      border: 1px solid var(--ts-blue-600);
      border-radius: var(--ts-radius-sm);
      background: #fff;
      font: inherit;
      color: inherit;
    }
    mat-select.campo {
      display: flex;
      align-items: center;
    }
    button {
      width: 28px;
      height: 28px;
      border: 0;
      border-radius: var(--ts-radius-sm);
      cursor: pointer;
      font-size: 14px;
    }
    .ok {
      background: var(--ts-blue-600);
      color: #fff;
    }
    .nao {
      background: var(--ts-weekend-bg);
      color: var(--ts-text);
    }
  `,
})
export class TsInlineEditCellComponent implements AfterViewInit {
  readonly tipo = input<'texto' | 'selecao'>('texto');
  readonly valor = input('');
  readonly opcoes = input<readonly string[]>([]);
  readonly rotulo = input('');
  readonly maximo = input<number | null>(null);
  readonly salvar = output<string>();
  readonly cancelar = output<void>();

  protected readonly atual = linkedSignal(() => this.valor());
  private readonly texto = viewChild<ElementRef<HTMLInputElement>>('texto');
  private readonly selecao = viewChild<MatSelect>('selecao');

  /** Valor atual fora da lista continua selecionável (cadastro mudou depois). */
  protected opcoesComAtual(): readonly string[] {
    const v = this.valor();
    return v && !this.opcoes().includes(v) ? [v, ...this.opcoes()] : this.opcoes();
  }

  ngAfterViewInit(): void {
    const texto = this.texto()?.nativeElement;
    if (texto) {
      texto.focus();
      texto.select();
    }
    this.selecao()?.focus();
  }
}
