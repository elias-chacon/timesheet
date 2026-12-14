import { MAX_LOGO_BYTES, imagemDaAreaDeTransferencia, logoComoDataUrl } from './imagem';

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

  it('PNG grande demais tenta redesenhar e falha sem decodificador', async () => {
    const grande = new File([new Uint8Array(MAX_LOGO_BYTES + 1)], 'a.png', { type: 'image/png' });
    await expect(logoComoDataUrl(grande)).rejects.toThrow('Formato de imagem não reconhecido');
  });

  it('recusa o que não é imagem', async () => {
    await expect(logoComoDataUrl(new Blob(['x'], { type: 'text/plain' }))).rejects.toThrow(
      'não é uma imagem',
    );
  });
});
