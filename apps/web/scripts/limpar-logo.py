# Remove o quadriculado "pintado" (cinza ~144 / ~204) da imagem enviada pelo dono e gera um PNG com transparência real.
# Uso: python scripts/limpar-logo.py <imagem enviada> design/logo-provisorio.png <prévia.png>; depois node scripts/gen-icons.mjs
import sys, numpy as np
from PIL import Image, ImageFilter
src, dst, prev = sys.argv[1:4]
C = np.asarray(Image.open(src).convert('RGB')).astype(np.int16)
chroma = C.max(-1) - C.min(-1); lum = C.mean(-1)
bg = (chroma <= 18) & (lum >= 125) & (lum <= 222)
m = Image.fromarray((bg*255).astype(np.uint8))
# casas isoladas dentro do desenho (reflexos neutros) não contam: só fundo com área
m = m.filter(ImageFilter.MinFilter(5)).filter(ImageFilter.MaxFilter(5))
bg = np.asarray(m) > 0
# halo do brilho: o quadriculado tingido de laranja some em ondas a partir do fundo (o anel e os raios têm azul baixo)
warm = C[...,0] > C[...,2] + 10
tinted = (warm & (chroma < 95) & (lum >= 120)) | (warm & (chroma < 160) & (lum >= 140) & (C[...,2] > 55))
for _ in range(4):
    near = np.asarray(Image.fromarray((bg*255).astype(np.uint8)).filter(ImageFilter.MaxFilter(11))) > 0
    bg = bg | (near & tinted)
alpha = Image.fromarray(((~bg)*255).astype(np.uint8)).filter(ImageFilter.MinFilter(3)).filter(ImageFilter.GaussianBlur(1.0))
out = Image.fromarray(C.astype(np.uint8), 'RGB').convert('RGBA'); out.putalpha(alpha)
out = out.crop(alpha.point(lambda v: 255 if v > 40 else 0).getbbox())
out.save(dst)
pv = Image.new('RGBA', (out.width+80, out.height+80), (31,42,55,255)); pv.alpha_composite(out, (40,40)); pv.convert('RGB').save(prev)
print(out.size)
