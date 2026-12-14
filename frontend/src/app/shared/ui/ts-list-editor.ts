import { ChangeDetectionStrategy, Component, computed, input, model, signal } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';

/**
 * Lista de textos editável: incluir, renomear, mudar a ordem e remover.
 * Sem regra de negócio; quem salva valida (ex.: Projetos/Sistemas no Go).
 */
@Component({
  selector: 'ts-list-editor',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MatButtonModule, MatFormFieldModule, MatInputModule],
  template: `
    <div class="novo">
      <mat-form-field appearance="outline" subscriptSizing="dynamic">
        <mat-label>{{ rotuloNovo() }}</mat-label>
        <input
          matInput
          data-testid="novo-item"
          autocomplete="off"
          [value]="novo()"
          [attr.maxlength]="maximo() ?? null"
          (input)="novo.set(valorDe($event))"
          (keydown.enter)="$event.preventDefault(); adicionar()"
        />
        @if (repetido()) {
          <mat-hint class="aviso">Já está na lista</mat-hint>
        }
      </mat-form-field>
      <button mat-stroked-button type="button" [disabled]="!podeAdicionar()" (click)="adicionar()">
        Adicionar
      </button>
    </div>

    <ol class="lista" [attr.aria-label]="rotuloLista()">
      @for (item of itens(); track $index; let i = $index, primeiro = $first, ultimo = $last) {
        <li>
          <span class="ordem">{{ i + 1 }}</span>
          <input
            class="nome"
            autocomplete="off"
            [value]="item"
            [attr.maxlength]="maximo() ?? null"
            [attr.aria-label]="'Nome do item ' + (i + 1)"
            (change)="renomear(i, $event)"
            (keydown.enter)="$event.preventDefault(); renomear(i, $event)"
          />
          <button
            mat-icon-button
            type="button"
            [disabled]="primeiro"
            [attr.aria-label]="'Subir ' + item"
            (click)="mover(i, -1)"
          >
            ↑
          </button>
          <button
            mat-icon-button
            type="button"
            [disabled]="ultimo"
            [attr.aria-label]="'Descer ' + item"
            (click)="mover(i, 1)"
          >
            ↓
          </button>
          <button
            mat-icon-button
            type="button"
            class="remover"
            [attr.aria-label]="'Remover ' + item"
            (click)="remover(i)"
          >
            ✕
          </button>
        </li>
      } @empty {
        <li class="vazio">{{ textoVazio() }}</li>
      }
    </ol>
  `,
  styles: `
    :host {
      display: block;
    }
    .novo {
      display: flex;
      align-items: flex-start;
      gap: 12px;
    }
    .novo mat-form-field {
      flex: 1;
    }
    .novo button {
      margin-top: 10px;
    }
    .aviso {
      color: var(--ts-idle-fg);
    }
    .lista {
      margin: 12px 0 0;
      padding: 0;
      list-style: none;
      border: 1px solid var(--ts-border);
      border-radius: var(--ts-radius-sm);
      max-height: 280px;
      overflow-x: hidden;
      overflow-y: auto;
    }
    .lista button {
      --mat-icon-button-touch-target-display: none;
    }
    li {
      display: flex;
      align-items: center;
      gap: 4px;
      padding: 2px 8px;
      border-bottom: 1px solid var(--ts-border);
    }
    li:last-child {
      border-bottom: 0;
    }
    .ordem {
      width: 28px;
      color: var(--ts-text-muted);
      font-size: 12px;
      font-variant-numeric: tabular-nums;
    }
    .nome {
      flex: 1;
      min-width: 0;
      padding: 6px 8px;
      border: 1px solid transparent;
      border-radius: var(--ts-radius-sm);
      background: transparent;
      font: inherit;
      color: inherit;
    }
    .nome:hover {
      border-color: var(--ts-border);
    }
    .nome:focus {
      border-color: var(--ts-blue-600);
      outline: none;
      background: #fff;
    }
    .remover {
      color: #b3261e;
    }
    .vazio {
      padding: 16px;
      color: var(--ts-text-muted);
      justify-content: center;
    }
  `,
})
export class TsListEditorComponent {
  /** Itens na ordem; alterado no lugar (two-way: [(itens)]). */
  readonly itens = model.required<string[]>();
  readonly rotuloNovo = input('Novo item');
  readonly rotuloLista = input('Itens');
  readonly textoVazio = input('Nenhum item.');
  readonly maximo = input<number>();

  protected readonly novo = signal('');
  protected readonly repetido = computed(() => this.existe(this.novo()));
  protected readonly podeAdicionar = computed(() => this.novo().trim() !== '' && !this.repetido());

  protected adicionar(): void {
    const texto = this.novo().trim();
    if (texto && !this.existe(texto)) {
      this.itens.update((lista) => [...lista, texto]);
      this.novo.set('');
    }
  }

  /** Nome vazio ou repetido volta ao anterior. */
  protected renomear(indice: number, evento: Event): void {
    const campo = evento.target as HTMLInputElement;
    const atual = this.itens()[indice];
    const novo = campo.value.trim();
    const repetido = this.itens().some(
      (item, i) => i !== indice && item.toLowerCase() === novo.toLowerCase(),
    );
    if (!novo || repetido) {
      campo.value = atual;
    } else if (novo !== atual) {
      this.itens.update((lista) => lista.map((item, i) => (i === indice ? novo : item)));
    }
  }

  protected mover(indice: number, delta: number): void {
    this.itens.update((lista) => {
      const copia = [...lista];
      const [item] = copia.splice(indice, 1);
      copia.splice(indice + delta, 0, item);
      return copia;
    });
  }

  protected remover(indice: number): void {
    this.itens.update((lista) => lista.filter((_, i) => i !== indice));
  }

  protected valorDe(evento: Event): string {
    return (evento.target as HTMLInputElement).value;
  }

  private existe(texto: string): boolean {
    const chave = texto.trim().toLowerCase();
    return chave !== '' && this.itens().some((item) => item.toLowerCase() === chave);
  }
}
