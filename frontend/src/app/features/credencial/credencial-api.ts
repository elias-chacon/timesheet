import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';
import { FormControl, ReactiveFormsModule } from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';

/** data-testid de cada parte do bloco, para dois blocos não colidirem nos testes. */
export interface IdsCredencial {
  url: string;
  token: string;
  ajuda: string;
  remover: string;
  testar: string;
  resultado: string;
}

/** Textos e ids de um serviço (Jira, feriadosapi) no bloco de credencial (RF29). */
export interface ConfigCredencial {
  /** Título da seção (h3) e o id dele. */
  titulo: string;
  tituloId: string;
  rotuloUrl: string;
  placeholderUrl: string;
  dicaUrl: string;
  rotuloToken: string;
  /** Placeholder do campo com a credencial já no cofre (ex.: "Token salvo"). */
  salvo: string;
  dicaSalvo: string;
  dicaNova: string;
  /** Rótulo e tooltip do "?" que abre a ajuda. */
  rotuloAjuda: string;
  rotuloRemover: string;
  ids: IdsCredencial;
}

/** Resultado do Testar conexão. */
export interface ResultadoTeste {
  ok: boolean;
  texto: string;
}

/**
 * Bloco reaproveitável de credencial de API (RF29), extraído da aba Jira:
 * título com o selo de situação (projetado em [selo]), URL (editável pelo
 * FormControl ou fixa e desabilitada com urlFixa, sem gravar), credencial
 * mascarada com "?" de ajuda, Remover e Testar conexão com o resultado.
 * Campos próprios do serviço entram por projeção: [cabecalho] antes da grade,
 * [campos] ao lado da credencial e o restante antes do Testar conexão. A
 * credencial nunca volta do Go (RN20): o campo só recebe uma nova.
 */
@Component({
  selector: 'app-credencial-api',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [ReactiveFormsModule, MatButtonModule, MatFormFieldModule, MatInputModule],
  template: `
    @let c = config();
    <section [attr.aria-labelledby]="c.tituloId">
      <div class="titulo">
        <h3 [id]="c.tituloId">{{ c.titulo }}</h3>
        <ng-content select="[selo]" />
      </div>
      <ng-content select="[cabecalho]" />

      <div class="grade">
        <mat-form-field appearance="outline" class="inteira" subscriptSizing="dynamic">
          <mat-label>{{ c.rotuloUrl }}</mat-label>
          @if (urlFixa()) {
            <input
              matInput
              type="url"
              [attr.data-testid]="c.ids.url"
              [value]="urlFixa()"
              disabled
            />
          } @else {
            <input
              matInput
              type="url"
              [formControl]="url()!"
              [attr.data-testid]="c.ids.url"
              [placeholder]="c.placeholderUrl"
              autocomplete="off"
            />
          }
          @if (c.dicaUrl) {
            <mat-hint>{{ c.dicaUrl }}</mat-hint>
          }
        </mat-form-field>
        <ng-content select="[campos]" />
        <div class="token">
          <mat-form-field appearance="outline" subscriptSizing="dynamic">
            <mat-label>{{ c.rotuloToken }}</mat-label>
            <input
              matInput
              type="password"
              [formControl]="token()"
              [attr.data-testid]="c.ids.token"
              autocomplete="new-password"
              [placeholder]="tokenSalvo() ? c.salvo : ''"
            />
            <mat-hint>{{ tokenSalvo() ? c.dicaSalvo : c.dicaNova }}</mat-hint>
          </mat-form-field>
          <button
            mat-icon-button
            type="button"
            class="ajuda"
            [attr.data-testid]="c.ids.ajuda"
            [attr.aria-label]="c.rotuloAjuda"
            [title]="c.rotuloAjuda"
            (click)="ajuda.emit()"
          >
            ?
          </button>
        </div>
      </div>
      @if (tokenSalvo()) {
        <button
          mat-button
          type="button"
          [attr.data-testid]="c.ids.remover"
          [disabled]="ocupado()"
          (click)="remover.emit()"
        >
          {{ c.rotuloRemover }}
        </button>
      }

      <ng-content />

      <div class="teste">
        <button
          mat-stroked-button
          type="button"
          [attr.data-testid]="c.ids.testar"
          [disabled]="ocupado()"
          (click)="testar.emit()"
        >
          Testar conexão
        </button>
        @if (resultado(); as r) {
          <span
            class="resultado"
            [class.falha]="!r.ok"
            [attr.data-testid]="c.ids.resultado"
            role="status"
            >{{ r.texto }}</span
          >
        }
      </div>
    </section>
  `,
  styles: `
    :host {
      display: block;
    }
    .titulo {
      display: flex;
      align-items: center;
      gap: 12px;
      margin: 16px 0 12px;
    }
    h3 {
      margin: 0;
      color: var(--ts-navy-900);
      font-size: 14px;
      font-weight: 600;
    }
    .grade {
      display: grid;
      grid-template-columns: 1fr 1fr;
      column-gap: 16px;
      row-gap: 16px;
    }
    .inteira {
      grid-column: 1 / -1;
      width: 100%;
    }
    .token {
      display: flex;
      align-items: flex-start;
      gap: 4px;
    }
    .token mat-form-field {
      flex: 1;
    }
    .ajuda {
      margin-top: 4px;
      font-weight: 700;
    }
    .teste {
      display: flex;
      align-items: center;
      gap: 12px;
      margin-top: 16px;
    }
    .resultado {
      color: var(--ts-absence-fg);
      font-size: 13px;
    }
    .resultado.falha {
      color: var(--ts-idle-fg);
    }
  `,
})
export class CredencialApiComponent {
  readonly config = input.required<ConfigCredencial>();
  /** URL editável; ignorada quando urlFixa vem preenchida. */
  readonly url = input<FormControl<string>>();
  /** URL fixa do serviço: mostrada desabilitada, nunca gravada (ex.: feriadosapi). */
  readonly urlFixa = input('');
  readonly token = input.required<FormControl<string>>();
  readonly tokenSalvo = input(false);
  readonly ocupado = input(false);
  readonly resultado = input<ResultadoTeste | null>(null);

  readonly ajuda = output();
  readonly testar = output();
  readonly remover = output();
}
