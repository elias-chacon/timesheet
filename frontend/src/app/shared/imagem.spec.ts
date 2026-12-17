import { MAX_LOGO_BYTES, blobDaUrl, imagemDaAreaDeTransferencia, logoComoDataUrl } from './imagem';

describe('imagem', () => {
  it('acha a imagem entre os itens colados e ignora texto', () => {
    const png = new File(['x'], 'a.png', { type: 'image/png' });
    const dados = {
      items: [
        { kind: 'string', type: 'text/plain', getAsFile: () => null },
        { kind: 'file', type: 'application/pdf', getAsFile: () => new File(['%PDF'], 'a.pdf') },
        { kind: 'file', type: 'image/png', getAsFile: () => png },
      ],
    } as unknown as DataTransfer;
    expect(imagemDaAreaDeTransferencia(dados)).toBe(png);
    expect(imagemDaAreaDeTransferencia({ items: [] } as unknown as DataTransfer)).toBeNull();
    expect(imagemDaAreaDeTransferencia(null)).toBeNull();
  });

  it('PNG e JPG pequenos passam direto como data URL', async () => {
    const jpg = new File([new Uint8Array([0xff, 0xd8, 0xff])], 'a.jpg', { type: 'image/jpeg' });
    expect(await logoComoDataUrl(jpg)).toMatch(/^data:image\/jpeg;base64,/);
  });

  it('PNG grande demais tenta redesenhar e, sem decodificador, desiste em 5 s', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    try {
      const grande = new File([new Uint8Array(MAX_LOGO_BYTES + 1)], 'a.png', { type: 'image/png' });
      const falha = expect(logoComoDataUrl(grande)).rejects.toThrow(
        'Formato de imagem não reconhecido',
      );
      await vi.advanceTimersByTimeAsync(5000);
      await falha;
    } finally {
      vi.useRealTimers();
    }
  });

  it('SVG passa pelo <img>; data URL vira arquivo com o tipo dela', async () => {
    const svg = await blobDaUrl(
      'data:image/svg+xml;utf8,<svg xmlns="http://www.w3.org/2000/svg"/>',
    );
    expect(svg.type).toBe('image/svg+xml');
    const png = await blobDaUrl('data:image/png;base64,iVBORw0KGgo=');
    expect(png.type).toBe('image/png');
  });

  it('recusa o que não é imagem', async () => {
    await expect(logoComoDataUrl(new Blob(['x'], { type: 'text/plain' }))).rejects.toThrow(
      'não é uma imagem',
    );
  });
});
