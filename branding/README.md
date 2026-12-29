# Identidade visual do Zappex

Em 28/12/2026 a identidade do produto passou a Zappex. O ícone novo foi criado
com a ferramenta integrada imagegen. O símbolo Z angular utiliza violeta e
lavanda sobre grafite, seguindo a interface B2. O original fica em
`zappex-master.png`. `zappex.png` tem 256 px e `zappex.ico` contém os tamanhos
16, 24, 32, 48, 64, 128 e 256 px. Esta pasta contém somente a identidade
visual ativa. A referência histórica aprovada está em `design/b2/`.

Conversão reproduzível, preservando o desenho e a transparência original.

```sh
magick branding/zappex-master.png -resize 256x256 branding/zappex.png
magick branding/zappex-master.png -define icon:auto-resize=256,128,64,48,32,24,16 branding/zappex.ico
```

A interface usa o PNG no menu lateral e no favicon. O Wails incorpora o PNG.
Os recursos Windows, instalador e atalhos usam o ICO. O fonte raster pode ser
regenerado a partir da proposta de um Z geométrico com silhueta de raio, traços
espessos, fundo grafite #141720, violeta #7554f6 e lavanda #ac9dff, sem elementos
adicionais. A geração utiliza um processo probabilístico, portanto o original
versionado é a referência visual para futuras conversões.
