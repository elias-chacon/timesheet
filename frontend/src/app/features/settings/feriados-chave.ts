import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  output,
  signal,
} from '@angular/core';
import { FormControl } from '@angular/forms';
import { MatDialog } from '@angular/material/dialog';

import {
  ChaveFeriados,
  PAGINA_CHAVE_FERIADOS,
  SituacaoChave,
  TimesheetApi,
  URL_FERIADOSAPI,
  mensagemDeErro,
} from '../../core/timesheet-api';
import { Toast } from '../../core/toast';
import { confirmar } from '../../shared/ui/ts-confirm-dialog';
import { AjudaCredencial, CredencialAjudaComponent } from '../credencial/credencial-ajuda';
import {
  ConfigCredencial,
  CredencialApiComponent,
  ResultadoTeste,
} from '../credencial/credencial-api';
import {
  CredencialSituacaoComponent,
  VisaoSituacao,
  quando,
} from '../credencial/credencial-situacao';

/** Bloco da chave da feriadosapi (RF28) no componente comum das credenciais (RF29). */
export const CREDENCIAL_FERIADOS: ConfigCredencial = {
  titulo: 'Chave da feriadosapi',
  tituloId: 'sec-feriadosapi',
  rotuloUrl: 'URL da API',
  placeholderUrl: '',
  dicaUrl: '',
  rotuloToken: 'Chave da API',
  salvo: 'Chave salva',
  dicaSalvo: 'Chave salva no cofre do sistema. Digite outra só para substituir.',
  dicaNova: 'Guardada no cofre de senhas do sistema ao Salvar, nunca em texto.',
  rotuloAjuda: 'Como obter a chave da feriadosapi',
  rotuloRemover: 'Remover chave',
  ids: {
    url: 'feriadosapi-url',
    token: 'feriadosapi-chave',
    ajuda: 'feriadosapi-ajuda',
    remover: 'feriadosapi-remover',
    testar: 'feriadosapi-testar',
    resultado: 'feriadosapi-resultado',
  },
};

/** Passos para obter a chave grátis (RN37). */
export const AJUDA_CHAVE_FERIADOS: AjudaCredencial = {
  titulo: 'Como obter a chave da feriadosapi',
  passos: [
    'Abra o cadastro da feriadosapi (botão abaixo) e crie uma conta grátis.',
    'No <b>Dashboard</b> do site, copie a sua chave de API.',
    'Cole no campo <b>Chave da API</b> da aba Feriados, use <b>Testar conexão</b> e salve.',
  ],
  pagina: PAGINA_CHAVE_FERIADOS,
  botao: 'Abrir cadastro da feriadosapi',
  avisos: [
    'A chave é pessoal: não compartilhe',
    'O plano grátis cobre estaduais e as capitais; municípios do interior exigem plano pago (cadastre à mão)',
    'Nacionais não usam a API: o app calcula',
  ],
  abrir: (api) => api.abrirPaginaChave(),
};

/** Modal "Como obter a chave da feriadosapi" sobre o conteúdo comum (RF29). */
@Component({
  selector: 'app-feriados-chave-ajuda',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [CredencialAjudaComponent],
  template: `<app-credencial-ajuda [ajuda]="ajuda" />`,
})
export class FeriadosChaveAjudaComponent {
  protected readonly ajuda = AJUDA_CHAVE_FERIADOS;
}

/** Texto e cor da situação da chave (RN37). */
export function textoDaSituacaoChave(s: SituacaoChave): VisaoSituacao {
  switch (s.estado) {
    case 'conectado': {
      const em = quando(s.em || s.ultimaBoa);
      return { texto: em ? `Conectado ${em}` : 'Conectado', tipo: 'success', ajuda: false };
    }
    case 'chave-invalida':
      return { texto: 'Chave inválida', tipo: 'idle', ajuda: true };
    case 'limite': {
      const ate = quando(s.ate);
      return {
        texto: ate ? `Limite atingido, tente às ${ate}` : 'Limite atingido',
        tipo: 'weekend',
        ajuda: false,
      };
    }
    case 'sem-resposta': {
      const boa = quando(s.ultimaBoa);
      return {
        texto: boa ? `API sem resposta · última consulta ${boa}` : 'API sem resposta',
        tipo: 'weekend',
        ajuda: false,
      };
    }
    case 'nao-usada':
      return { texto: 'Chave salva', tipo: 'info', ajuda: false };
  }
  return { texto: 'Não configurado', tipo: 'weekend', ajuda: true };
}

/**
 * Configurações > Feriados, no topo (RF28): URL fixa da feriadosapi, chave
 * mascarada com ajuda, Remover chave, Testar conexão e a situação (RN37). A
 * chave é do app (não do cliente) e vai só ao cofre do sistema quando o
 * diálogo chama salvar(); nunca volta do Go.
 */
@Component({
  selector: 'app-feriados-chave',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [CredencialApiComponent, CredencialSituacaoComponent],
  template: `
    <app-credencial-api
      [config]="credencial"
      [urlFixa]="url"
      [token]="chave"
      [tokenSalvo]="chaveSalva()"
      [ocupado]="ocupado()"
      [resultado]="resultado()"
      (ajuda)="ajuda()"
      (testar)="testar()"
      (remover)="remover()"
    >
      <app-credencial-situacao
        selo
        testid="situacao-feriadosapi"
        [visao]="visao()"
        [titulo]="situacao().detalhe"
        (ajuda)="ajuda()"
      />
      <p cabecalho class="hint">
        Busca feriados estaduais e municipais que faltam ao app. Só leitura; sem chave, cadastre à
        mão.
      </p>
    </app-credencial-api>
    @if (erro()) {
      <p class="erro" role="alert">{{ erro() }}</p>
    }
  `,
  styles: `
    :host {
      display: block;
      margin-bottom: 8px;
    }
    .hint {
      margin: 0 0 12px;
      color: var(--ts-text-muted);
      font-size: 13px;
    }
    .erro {
      color: var(--ts-idle-fg);
    }
  `,
})
export class FeriadosChaveComponent {
  private readonly api = inject(TimesheetApi);
  private readonly toast = inject(Toast);
  private readonly dialog = inject(MatDialog);

  /** Se há chave no cofre: o Buscar na API depende dela (RF24). */
  readonly mudou = output<boolean>();

  protected readonly credencial = CREDENCIAL_FERIADOS;
  protected readonly url = URL_FERIADOSAPI;
  protected readonly chave = new FormControl('', { nonNullable: true });
  protected readonly chaveSalva = signal(false);
  protected readonly ocupado = signal(false);
  protected readonly erro = signal('');
  protected readonly resultado = signal<ResultadoTeste | null>(null);
  protected readonly situacao = signal<SituacaoChave>({
    estado: 'nao-configurado',
    em: '',
    ultimaBoa: '',
    ate: '',
    detalhe: '',
  });
  protected readonly visao = computed(() => textoDaSituacaoChave(this.situacao()));

  constructor() {
    this.api
      .chaveFeriados()
      .then((c) => this.preencher(c))
      .catch((e: unknown) => this.erro.set(mensagemDeErro(e)));
  }

  /** Grava a chave digitada no cofre (o diálogo chama ao Salvar); vazia não muda nada. */
  async salvar(): Promise<void> {
    const chave = this.chave.value.trim();
    if (!chave) {
      return;
    }
    this.preencher(await this.api.salvarChaveFeriados(chave));
  }

  protected ajuda(): void {
    this.dialog.open(FeriadosChaveAjudaComponent, {
      width: '560px',
      maxWidth: 'calc(100vw - 32px)',
    });
  }

  /**
   * Testa a chave digitada (sem ela, a salva). Chave digitada que conecta vai
   * já ao cofre e libera o Buscar na API, sem esperar o Salvar (RF28, DT-29).
   */
  protected async testar(): Promise<void> {
    this.ocupado.set(true);
    this.resultado.set(null);
    const digitada = this.chave.value.trim();
    let salva = false;
    try {
      const texto = await this.api.testarChaveFeriados(this.chave.value);
      if (digitada) {
        this.preencher(await this.api.salvarChaveFeriados(digitada));
        salva = true;
      }
      this.resultado.set({ ok: true, texto: salva ? `${texto}; chave salva no cofre` : texto });
    } catch (e) {
      this.resultado.set({ ok: false, texto: mensagemDeErro(e) });
    } finally {
      this.ocupado.set(false);
      // Gravada, a situação já veio do Salvar; senão, relê o resultado do teste.
      if (!salva) {
        this.api
          .chaveFeriados()
          .then((c) => this.situacao.set(c.situacao))
          .catch(() => undefined);
      }
    }
  }

  protected async remover(): Promise<void> {
    const ok = await confirmar(this.dialog, {
      titulo: 'Remover chave',
      mensagem:
        'Apagar a chave da feriadosapi do cofre do sistema? Feriados que faltarem passam a ser cadastrados à mão.',
      confirmar: 'Remover',
      perigo: true,
    });
    if (!ok) {
      return;
    }
    this.ocupado.set(true);
    try {
      this.preencher(await this.api.removerChaveFeriados());
      this.erro.set('');
      this.toast.sucesso('Chave da feriadosapi removida');
    } catch (e) {
      this.toast.erro(e);
    } finally {
      this.ocupado.set(false);
    }
  }

  private preencher(c: ChaveFeriados): void {
    this.chave.setValue('');
    this.chaveSalva.set(c.chaveSalva);
    this.situacao.set(c.situacao);
    this.mudou.emit(c.chaveSalva);
  }
}
