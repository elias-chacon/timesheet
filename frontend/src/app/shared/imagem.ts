/** Tamanho máximo da logo, conferido também no Go (domain.MaxLogoBytes). */
export const MAX_LOGO_BYTES = 2 * 1024 * 1024;

/** Lado máximo, em px, quando a imagem precisa ser convertida ou reduzida. */
const LADO_MAXIMO = 1024;

const TIPOS_ACEITOS = ['image/png', 'image/jpeg'];

/** Imagem da área de transferência (Ctrl+V), vinda de navegador, Paint, captura ou arquivo copiado. */
export function imagemDaAreaDeTransferencia(dados: DataTransfer | null): File | null {
  for (const item of Array.from(dados?.items ?? [])) {
    if (item.kind === 'file' && item.type.startsWith('image/')) {
      return item.getAsFile();
    }
  }
  return null;
}

/**
 * Lê a imagem como data URL PNG ou JPG até MAX_LOGO_BYTES. Outros formatos
 * (BMP, GIF, WebP…) e imagens grandes demais são redesenhados em PNG com lado
 * de até 1024 px. Recusa o que não for imagem.
 */
export async function logoComoDataUrl(arquivo: Blob): Promise<string> {
  if (!arquivo.type.startsWith('image/')) {
    throw new Error('O arquivo não é uma imagem.');
  }
  if (TIPOS_ACEITOS.includes(arquivo.type) && arquivo.size <= MAX_LOGO_BYTES) {
    return lerComoDataUrl(arquivo);
  }
  const png = await redesenharEmPng(arquivo);
  if (png.size > MAX_LOGO_BYTES) {
    throw new Error('A imagem passa de 2 MB mesmo reduzida.');
  }
  return lerComoDataUrl(png);
}

function lerComoDataUrl(arquivo: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const leitor = new FileReader();
    leitor.onload = () => resolve(String(leitor.result));
    leitor.onerror = () => reject(new Error('Não foi possível ler a imagem.'));
    leitor.readAsDataURL(arquivo);
  });
}

async function redesenharEmPng(arquivo: Blob): Promise<Blob> {
  let bitmap: ImageBitmap;
  try {
    bitmap = await createImageBitmap(arquivo);
  } catch {
    throw new Error('Formato de imagem não reconhecido.');
  }
  const escala = Math.min(1, LADO_MAXIMO / Math.max(bitmap.width, bitmap.height));
  const canvas = document.createElement('canvas');
  canvas.width = Math.max(1, Math.round(bitmap.width * escala));
  canvas.height = Math.max(1, Math.round(bitmap.height * escala));
  canvas.getContext('2d')?.drawImage(bitmap, 0, 0, canvas.width, canvas.height);
  bitmap.close();
  return new Promise((resolve, reject) =>
    canvas.toBlob(
      (blob) => (blob ? resolve(blob) : reject(new Error('Não foi possível converter a imagem.'))),
      'image/png',
    ),
  );
}

/** Cor (#RRGGBB) do pixel do canto superior esquerdo da imagem; transparente conta como branco. */
export async function corDoCanto(dataUrl: string): Promise<string> {
  let bitmap: ImageBitmap;
  try {
    bitmap = await createImageBitmap(await (await fetch(dataUrl)).blob());
  } catch {
    throw new Error('Não foi possível ler a cor da logo.');
  }
  const canvas = document.createElement('canvas');
  canvas.width = 1;
  canvas.height = 1;
  const ctx = canvas.getContext('2d')!;
  ctx.fillStyle = '#FFFFFF';
  ctx.fillRect(0, 0, 1, 1);
  ctx.drawImage(bitmap, 0, 0, 1, 1, 0, 0, 1, 1);
  bitmap.close();
  const [r, g, b] = ctx.getImageData(0, 0, 1, 1).data;
  return (
    '#' +
    [r, g, b]
      .map((n) => n.toString(16).padStart(2, '0'))
      .join('')
      .toUpperCase()
  );
}
