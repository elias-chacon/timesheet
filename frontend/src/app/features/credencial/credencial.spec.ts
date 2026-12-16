import { ChangeDetectionStrategy, Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { FormControl } from '@angular/forms';

import { TimesheetApi } from '../../core/timesheet-api';
import { apiFalsa } from '../../testing/painel-fixture';
import { AjudaCredencial, CredencialAjudaComponent } from './credencial-ajuda';
import { ConfigCredencial, CredencialApiComponent, ResultadoTeste } from './credencial-api';
import { CredencialSituacaoComponent, VisaoSituacao } from './credencial-situacao';

const CONFIG: ConfigCredencial = {
  titulo: 'API de exemplo',
  tituloId: 'sec-exemplo',
  rotuloUrl: 'URL da API',
  placeholderUrl: '',
  dicaUrl: '',
  rotuloToken: 'Chave da API',
  salvo: 'Chave salva',
  dicaSalvo: 'Chave salva no cofre.',
  dicaNova: 'Vai para o cofre.',
  rotuloAjuda: 'Como criar a chave',
  rotuloRemover: 'Remover chave',
  ids: {
    url: 'ex-url',
    token: 'ex-chave',
    ajuda: 'ex-ajuda',
    remover: 'ex-remover',
    testar: 'ex-testar',
    resultado: 'ex-resultado',
  },
};

@Component({
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [CredencialApiComponent],
  template: `
    <app-credencial-api
      [config]="config"
      [url]="url"
      [urlFixa]="urlFixa()"
      [token]="token"
      [tokenSalvo]="salvo()"
      [resultado]="resultado()"
      (ajuda)="eventos.push('ajuda')"
      (testar)="eventos.push('testar')"
      (remover)="eventos.push('remover')"
    >
      <span selo data-testid="selo">selo</span>
      <p cabecalho data-testid="cabecalho">cabeçalho</p>
      <span campos data-testid="campo-extra">extra</span>
      <p data-testid="resto">resto</p>
    </app-credencial-api>
  `,
})
class HostComponent {
  readonly config = CONFIG;
  readonly url = new FormControl('https://editavel.exemplo.test', { nonNullable: true });
  readonly token = new FormControl('', { nonNullable: true });
  readonly urlFixa = signal('https://api.exemplo.test/v1');
  readonly salvo = signal(false);
  readonly resultado = signal<ResultadoTeste | null>(null);
  readonly eventos: string[] = [];
}

describe('CredencialApiComponent (RF29)', () => {
  function montar() {
    TestBed.configureTestingModule({ imports: [HostComponent] });
    const fixture = TestBed.createComponent(HostComponent);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const id = <T extends HTMLElement = HTMLElement>(nome: string) =>
      el.querySelector<T>(`[data-testid="${nome}"]`);
    return { fixture, host: fixture.componentInstance, el, id };
  }

  it('URL fixa aparece desabilitada e não usa o controle; sem ela o campo é editável', () => {
    const { fixture, host, id, el } = montar();
    const url = id<HTMLInputElement>('ex-url')!;
    expect(url.disabled).toBe(true);
    expect(url.value).toBe('https://api.exemplo.test/v1');
    expect(el.querySelector('h3#sec-exemplo')?.textContent).toBe('API de exemplo');

    host.urlFixa.set('');
    fixture.detectChanges();
    const editavel = id<HTMLInputElement>('ex-url')!;
    expect(editavel.disabled).toBe(false);
    expect(editavel.value).toBe('https://editavel.exemplo.test');
    editavel.value = 'https://outra.exemplo.test';
    editavel.dispatchEvent(new Event('input'));
    expect(host.url.value).toBe('https://outra.exemplo.test');
  });

  it('chave mascarada no controle; dica e Remover conforme o cofre', () => {
    const { fixture, host, id, el } = montar();
    const chave = id<HTMLInputElement>('ex-chave')!;
    expect(chave.type).toBe('password');
    expect(el.textContent).toContain('Vai para o cofre.');
    expect(id('ex-remover')).toBeNull();
    chave.value = 'segredo-de-teste';
    chave.dispatchEvent(new Event('input'));
    expect(host.token.value).toBe('segredo-de-teste');

    host.salvo.set(true);
    fixture.detectChanges();
    expect(chave.placeholder).toBe('Chave salva');
    expect(el.textContent).toContain('Chave salva no cofre.');
    expect(id('ex-remover')?.textContent?.trim()).toBe('Remover chave');
  });

  it('emite ajuda, testar e remover e mostra o resultado; projeta os campos do serviço', () => {
    const { fixture, host, id } = montar();
    host.salvo.set(true);
    fixture.detectChanges();
    id('ex-ajuda')!.click();
    id('ex-testar')!.click();
    id('ex-remover')!.click();
    expect(host.eventos).toEqual(['ajuda', 'testar', 'remover']);
    expect(id('ex-ajuda')?.getAttribute('aria-label')).toBe('Como criar a chave');

    host.resultado.set({ ok: false, texto: 'Chave inválida' });
    fixture.detectChanges();
    expect(id('ex-resultado')?.textContent).toBe('Chave inválida');
    expect(id('ex-resultado')?.classList).toContain('falha');
    for (const nome of ['selo', 'cabecalho', 'campo-extra', 'resto']) {
      expect(id(nome)).not.toBeNull();
    }
  });
});

describe('CredencialSituacaoComponent', () => {
  function montar(visao: VisaoSituacao, titulo = '') {
    TestBed.configureTestingModule({ imports: [CredencialSituacaoComponent] });
    const fixture = TestBed.createComponent(CredencialSituacaoComponent);
    fixture.componentRef.setInput('visao', visao);
    fixture.componentRef.setInput('titulo', titulo);
    fixture.componentRef.setInput('testid', 'situacao-ex');
    fixture.detectChanges();
    return fixture;
  }

  it('situação que pede ajuda é botão que emite (ajuda)', () => {
    const fixture = montar({ texto: 'Não configurado', tipo: 'weekend', ajuda: true });
    const ajuda = vi.fn();
    fixture.componentInstance.ajuda.subscribe(ajuda);
    const botao = (fixture.nativeElement as HTMLElement).querySelector<HTMLButtonElement>(
      'button[data-testid="situacao-ex"]',
    )!;
    expect(botao.title).toBe('Não configurado');
    botao.click();
    expect(ajuda).toHaveBeenCalled();
  });

  it('as demais são só o selo, com o motivo no título', () => {
    const fixture = montar({ texto: 'Conectado', tipo: 'success', ajuda: false }, 'HTTP 200');
    const el = fixture.nativeElement as HTMLElement;
    expect(el.querySelector('button')).toBeNull();
    expect(el.querySelector('[data-testid="situacao-ex"]')?.getAttribute('title')).toBe('HTTP 200');
  });
});

describe('CredencialAjudaComponent', () => {
  it('passos com negrito, link embaixo do primeiro, avisos e o botão que abre a página', async () => {
    const api = apiFalsa();
    const abrir = vi
      .fn()
      .mockRejectedValueOnce(new Error('sem navegador'))
      .mockResolvedValue(undefined);
    const ajuda: AjudaCredencial = {
      titulo: 'Como criar a chave',
      passos: ['Abra a página.', 'Clique em <b>Criar</b>.'],
      pagina: 'https://exemplo.test/chaves',
      botao: 'Abrir página',
      avisos: ['Grátis'],
      abrir,
    };
    TestBed.configureTestingModule({
      imports: [CredencialAjudaComponent],
      providers: [{ provide: TimesheetApi, useValue: api }],
    });
    const fixture = TestBed.createComponent(CredencialAjudaComponent);
    fixture.componentRef.setInput('ajuda', ajuda);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const itens = el.querySelectorAll('li');
    expect(itens[0].querySelector('[data-testid="link-tokens"]')?.textContent).toBe(
      'https://exemplo.test/chaves',
    );
    expect(itens[1].querySelector('b')?.textContent).toBe('Criar');
    expect(el.textContent).toContain('Grátis');

    const botao = el.querySelector<HTMLButtonElement>('[data-testid="abrir-pagina-tokens"]')!;
    expect(botao.textContent?.trim()).toBe('Abrir página');
    botao.click();
    await fixture.whenStable();
    fixture.detectChanges();
    expect(abrir).toHaveBeenCalledWith(api);
    expect(el.querySelector('[role="alert"]')?.textContent).toContain('sem navegador');
    botao.click();
    await fixture.whenStable();
    fixture.detectChanges();
    expect(el.querySelector('[role="alert"]')).toBeNull();
  });
});
