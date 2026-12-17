import { TestBed } from '@angular/core/testing';
import { MatSnackBar } from '@angular/material/snack-bar';

import { textoDoToast } from '../testing/toast';
import { DURACAO_TOAST, Toast } from './toast';

function toast(): HTMLElement {
  return document.querySelector<HTMLElement>('[data-testid="toast"]')!;
}

describe('Toast', () => {
  let servico: Toast;

  beforeEach(() => {
    servico = TestBed.inject(Toast);
  });

  it('abre no canto superior direito por 2 s, com ícone e cor do tipo (RNF17)', async () => {
    const abrir = vi.spyOn(TestBed.inject(MatSnackBar), 'openFromComponent');
    servico.sucesso('Modelo Padrão salvo');
    await vi.waitFor(() => expect(textoDoToast()).toContain('Modelo Padrão salvo'));
    expect(toast().classList).toContain('sucesso');
    expect(toast().querySelector('[role="img"]')?.getAttribute('aria-label')).toBe('Sucesso');
    const config = abrir.mock.calls[0][1]!;
    expect(config.duration).toBe(DURACAO_TOAST);
    expect(config.horizontalPosition).toBe('end');
    expect(config.verticalPosition).toBe('top');
    expect(config.politeness).toBe('polite');
  });

  it('erro traduz o erro do Go e é anunciado na hora; info e aviso têm a cor deles', async () => {
    const abrir = vi.spyOn(TestBed.inject(MatSnackBar), 'openFromComponent');
    servico.erro(new Error('banco fechado'));
    await vi.waitFor(() => expect(textoDoToast()).toContain('banco fechado'));
    expect(toast().classList).toContain('erro');
    expect(abrir.mock.calls[0][1]!.politeness).toBe('assertive');

    servico.aviso('Corrija os campos destacados.');
    await vi.waitFor(() => expect(document.querySelector('.ts-toast.aviso')).not.toBeNull());
    servico.info('Cliente: XYZ');
    await vi.waitFor(() => expect(document.querySelector('.ts-toast.info')).not.toBeNull());
  });

  it('tempo configurável (RNF17): definirTempo vale para os próximos; inválido volta ao padrão; testar usa o escolhido', async () => {
    const abrir = vi.spyOn(TestBed.inject(MatSnackBar), 'openFromComponent');
    servico.definirTempo(5);
    servico.sucesso('a');
    expect(abrir.mock.calls.at(-1)![1]!.duration).toBe(5000);
    servico.comAcao('b', 'Mostrar na pasta');
    expect(abrir.mock.calls.at(-1)![1]!.duration).toBe(10000);
    servico.definirTempo(20);
    servico.comAcao('c', 'Mostrar na pasta');
    expect(abrir.mock.calls.at(-1)![1]!.duration).toBe(20000);
    for (const ruim of [0, 31, 2.5]) {
      servico.definirTempo(ruim);
      servico.info('d');
      expect(abrir.mock.calls.at(-1)![1]!.duration).toBe(DURACAO_TOAST);
    }
    servico.testar(8);
    expect(abrir.mock.calls.at(-1)![1]!.duration).toBe(8000);
    await vi.waitFor(() => expect(textoDoToast()).toContain('8 s na tela'));
  });

  it('com ação, o botão avisa quem abriu; o × fecha sem ação', async () => {
    const clicou = vi.fn();
    servico.comAcao('Planilha exportada: a.xlsx', 'Mostrar na pasta').subscribe(clicou);
    await vi.waitFor(() => expect(toast().querySelector('.acao')).not.toBeNull());
    toast().querySelector<HTMLButtonElement>('.acao')!.click();
    expect(clicou).toHaveBeenCalledOnce();

    const outro = vi.fn();
    servico.comAcao('E-mail aberto', 'Marcar como enviada', 'info', 30000).subscribe(outro);
    await vi.waitFor(() => expect(textoDoToast()).toContain('E-mail aberto'));
    document.querySelector<HTMLButtonElement>('.ts-toast.info .fechar')!.click();
    expect(outro).not.toHaveBeenCalled();
  });
});
