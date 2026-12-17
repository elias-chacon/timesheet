import { TestBed } from '@angular/core/testing';

import { SituacaoChave, TimesheetApi, resultadoDoEvento } from '../../core/timesheet-api';
import { apiFalsa } from '../../testing/painel-fixture';
import { PeriodStore } from '../dashboard/period-store';
import { textoDaSituacaoChave } from './feriados-chave';
import { FeriadosFormComponent } from './feriados-form';

const esperar = (ms = 0) => new Promise((r) => setTimeout(r, ms));

async function montar(api = apiFalsa()) {
  const store = { recarregarPainel: vi.fn().mockResolvedValue(undefined) };
  TestBed.configureTestingModule({
    imports: [FeriadosFormComponent],
    providers: [
      { provide: TimesheetApi, useValue: api },
      { provide: PeriodStore, useValue: store },
    ],
  });
  const fixture = TestBed.createComponent(FeriadosFormComponent);
  fixture.detectChanges();
  await esperar();
  await fixture.whenStable();
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  const atualizar = async () => {
    await esperar();
    await fixture.whenStable();
    fixture.detectChanges();
  };
  const porId = (id: string) => el.querySelector<HTMLElement>(`[data-testid="${id}"]`);
  const digitar = (id: string, valor: string) => {
    const input = porId(id) as HTMLInputElement;
    input.value = valor;
    input.dispatchEvent(new Event('input'));
  };
  return { fixture, el, api, store, atualizar, porId, digitar };
}

const situacao = (s: Partial<SituacaoChave>): SituacaoChave => ({
  estado: 'nao-configurado',
  em: '',
  ultimaBoa: '',
  ate: '',
  detalhe: '',
  ...s,
});

describe('Aba Feriados: chave da feriadosapi (RF28, RN37)', () => {
  it('URL fixa desabilitada, Não configurado abre a ajuda e Buscar na API pede a chave (RF24, RF28)', async () => {
    const { porId, atualizar } = await montar();
    const url = porId('feriadosapi-url') as HTMLInputElement;
    expect(url.value).toBe('https://feriadosapi.com/api/v1');
    expect(url.disabled).toBe(true);
    expect(porId('situacao-feriadosapi')!.textContent).toContain('Não configurado');
    expect((porId('buscar-na-api') as HTMLButtonElement).disabled).toBe(true);
    expect(porId('dica-buscar')!.textContent).toContain('Informe a chave da API acima');

    porId('situacao-feriadosapi')!.click();
    await atualizar();
    await vi.waitFor(() =>
      expect(document.body.textContent).toContain('Como obter a chave da feriadosapi'),
    );
    expect(document.body.textContent).toContain('municípios do interior exigem plano pago');
  });

  it('Testar que conecta grava a chave e libera o Buscar; recusada não grava (RF28)', async () => {
    const { api, porId, digitar, atualizar } = await montar();
    api.testarChaveFeriados.mockRejectedValueOnce(new Error('Chave inválida'));
    digitar('feriadosapi-chave', 'chave-ruim');
    porId('feriadosapi-testar')!.click();
    await atualizar();
    expect(api.salvarChaveFeriados).not.toHaveBeenCalled();
    expect((porId('buscar-na-api') as HTMLButtonElement).disabled).toBe(true);

    digitar('feriadosapi-chave', 'minha-chave');
    porId('feriadosapi-testar')!.click();
    await atualizar();
    expect(api.testarChaveFeriados).toHaveBeenCalledWith('minha-chave');
    expect(api.salvarChaveFeriados).toHaveBeenCalledWith('minha-chave');
    expect(porId('feriadosapi-resultado')!.textContent).toContain('chave salva no cofre');
    expect(porId('situacao-feriadosapi')!.textContent).toContain('Chave salva');
    expect((porId('buscar-na-api') as HTMLButtonElement).disabled).toBe(false);
  });

  it('Salvar do diálogo grava a chave digitada e libera o Buscar (RF28)', async () => {
    const { fixture, api, porId, digitar, atualizar } = await montar();
    digitar('feriadosapi-chave', 'minha-chave');
    await fixture.componentInstance.salvar();
    await atualizar();
    expect(api.salvarChaveFeriados).toHaveBeenCalledWith('minha-chave');
    expect((porId('feriadosapi-chave') as HTMLInputElement).value).toBe('');
    expect(porId('situacao-feriadosapi')!.textContent).toContain('Chave salva');
    expect(porId('feriadosapi-remover')).not.toBeNull();
    expect((porId('buscar-na-api') as HTMLButtonElement).disabled).toBe(false);

    // Sem chave digitada, salvar não chama o Go.
    api.salvarChaveFeriados.mockClear();
    await fixture.componentInstance.salvar();
    expect(api.salvarChaveFeriados).not.toHaveBeenCalled();
  });

  it('Testar com erro mostra a mensagem; Remover pede confirmação (RN37)', async () => {
    const api = apiFalsa();
    api.chaveFeriados.mockResolvedValue({
      chaveSalva: true,
      situacao: situacao({ estado: 'conectado', em: '2026-12-16T10:00:00Z' }),
    });
    api.testarChaveFeriados.mockRejectedValue(new Error('Chave inválida'));
    const { porId, atualizar } = await montar(api);
    porId('feriadosapi-testar')!.click();
    await atualizar();
    expect(porId('feriadosapi-resultado')!.textContent).toContain('Chave inválida');

    porId('feriadosapi-remover')!.click();
    await vi.waitFor(() => expect(document.body.textContent).toContain('Apagar a chave'));
    Array.from(document.querySelectorAll<HTMLButtonElement>('button'))
      .find((b) => b.textContent?.trim() === 'Remover')!
      .click();
    await vi.waitFor(() => expect(api.removerChaveFeriados).toHaveBeenCalled());
    await atualizar();
    expect(porId('situacao-feriadosapi')!.textContent).toContain('Não configurado');
  });

  it('Buscar na API mostra quantos entraram e os avisos; pendentes avisam (RF24, RN35)', async () => {
    const api = apiFalsa();
    api.chaveFeriados.mockResolvedValue({ chaveSalva: true, situacao: situacao({}) });
    const aba = await api.abaFeriados(2026);
    api.abaFeriados.mockResolvedValue({ ...aba, pendentes: ['Curitiba/PR'] });
    api.buscarNaAPI.mockResolvedValue({
      entraram: 1,
      avisos: ['Municipais de Curitiba/PR exigem plano pago da API; cadastre à mão'],
      preenchido: { preenchidos: 1, limpos: 0, naoAlterados: [] },
    });
    const { porId, atualizar, store } = await montar(api);
    expect(porId('feriados-pendentes')!.textContent).toContain(
      'Feriados de 2026 (Curitiba/PR) não carregados: use Buscar na API',
    );
    porId('buscar-na-api')!.click();
    await atualizar();
    expect(api.buscarNaAPI).toHaveBeenCalledWith(2026);
    await vi.waitFor(() =>
      expect(document.body.textContent).toContain('1 feriado entrou da API: 1 dia preenchido'),
    );
    expect(porId('aviso-busca')!.textContent).toContain('exigem plano pago');
    expect(store.recarregarPainel).toHaveBeenCalled();
  });

  it('Sem localização o Buscar pede a localização (RF24)', async () => {
    const api = apiFalsa();
    api.chaveFeriados.mockResolvedValue({ chaveSalva: true, situacao: situacao({}) });
    const aba = await api.abaFeriados(2026);
    api.abaFeriados.mockResolvedValue({
      ...aba,
      cliente: { ...aba.cliente, efetiva: { ibge: 0, nome: '', uf: '' } },
    });
    const { porId } = await montar(api);
    expect((porId('buscar-na-api') as HTMLButtonElement).disabled).toBe(true);
    expect(porId('dica-buscar')!.textContent).toContain('Informe a localização');
  });

  it('a janela de diferenças mostra os avisos da busca da nova cidade (RF30, RN35)', async () => {
    const api = apiFalsa();
    const d = await api.preverLocalizacao(
      { alvo: 'colaborador', ibge: 1, fonte: '', incluirFacultativos: false },
      2026,
    );
    api.preverLocalizacao.mockResolvedValue({
      ...d,
      avisos: ['Municipais de Londrina/PR exigem plano pago da API; cadastre à mão'],
    });
    const { porId, atualizar } = await montar(api);
    porId('detectar-localizacao')!.click();
    await atualizar();
    porId('salvar-localizacao')!.click();
    await vi.waitFor(() =>
      expect(document.querySelector('[data-testid="diferencas-aviso"]')?.textContent).toContain(
        'Londrina/PR exigem plano pago',
      ),
    );
  });

  it('textos da situação e o evento da busca em segundo plano (RN35, RN37)', () => {
    expect(textoDaSituacaoChave(situacao({ estado: 'conectado' })).texto).toBe('Conectado');
    expect(textoDaSituacaoChave(situacao({ estado: 'chave-invalida' }))).toEqual({
      texto: 'Chave inválida',
      tipo: 'idle',
      ajuda: true,
    });
    const hoje = new Date();
    hoje.setHours(15, 30, 0, 0);
    expect(
      textoDaSituacaoChave(situacao({ estado: 'limite', ate: hoje.toISOString() })).texto,
    ).toBe('Limite atingido, tente às 15:30');
    expect(textoDaSituacaoChave(situacao({ estado: 'limite' })).texto).toBe('Limite atingido');
    expect(textoDaSituacaoChave(situacao({ estado: 'sem-resposta' })).texto).toBe(
      'API sem resposta',
    );
    expect(
      textoDaSituacaoChave(situacao({ estado: 'sem-resposta', ultimaBoa: hoje.toISOString() }))
        .texto,
    ).toBe('API sem resposta · última consulta 15:30');
    expect(textoDaSituacaoChave(situacao({ estado: 'nao-usada' })).texto).toBe('Chave salva');

    expect(resultadoDoEvento('{"preenchidos":2,"limpos":0,"naoAlterados":null}')).toEqual({
      preenchidos: 2,
      limpos: 0,
      naoAlterados: [],
    });
    expect(resultadoDoEvento({ preenchidos: 1, limpos: 0, naoAlterados: [] })?.preenchidos).toBe(1);
    expect(resultadoDoEvento('não é json')).toBeNull();
    expect(resultadoDoEvento(null)).toBeNull();
  });
});
