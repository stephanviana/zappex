# Identidade visual do FlashFlow

O ícone foi criado em 22/12/2026 com a ferramenta integrada de geração de imagens.
`flashflow-master.png` preserva o original. `flashflow.png` é a versão de 256 px
usada na interface e pelo Wails. `flashflow.ico` contém 16, 24, 32, 48, 64, 128
e 256 px para os executáveis Windows, instalador, desinstalador e atalhos.

A conversão de formato e tamanho usa ImageMagick, sem alterar o desenho:

```sh
magick branding/flashflow-master.png -resize 256x256 branding/flashflow.png
magick branding/flashflow-master.png -define icon:auto-resize=256,128,64,48,32,24,16 branding/flashflow.ico
```

Prompt da geração inicial:

> Use case: logo-brand. Asset type: final Windows desktop application icon for FlashFlow, a local tool that turns planned scenes into short videos. Create ONE polished square icon, straight-on, no presentation mockup. Match the existing application's palette: very dark navy #0b1319, luminous mint/teal #63e6cd, near-white highlights. A single bold geometric emblem combining a flowing stylized letter F and a subtle forward/play motion, suggesting speed and a film workflow. Center the emblem on a dark rounded-square tile. Strong silhouette, thick simple geometry and few elements, clear at 16px and 32px, beautifully balanced at larger sizes. Restrained depth and clean edges; avoid fine lines, tiny details and extra decorative objects. Transparent canvas outside the rounded tile; tile occupies about 92% of the square, emblem comfortably inset. No words, no typography, no wordmark, no watermark, no scene, no border frame outside the icon. Deliver only the icon, ready to use as an application asset.

Edição final solicitada pelo usuário, com a mesma ferramenta integrada:

> Edit this existing FlashFlow application icon. Change ONLY one thing: remove the separate white triangular play button to the right of the mint F emblem. Seamlessly fill that small removed area with the same very dark navy background and its existing subtle gradient. Preserve the mint F symbol EXACTLY: its position, scale, silhouette, flowing strokes, three speed lines at the left, film perforations at the bottom, mint color and highlights. Preserve the rounded dark square, its shape, position, size, gradient, padding, transparent outer background and overall canvas. Do not recenter, enlarge or redesign the emblem. No new objects, no new symbols, no text. The only visible difference should be that the white play triangle is gone.
