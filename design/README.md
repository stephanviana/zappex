# Design B2

A revisão `b2-approved-2026-12-28` preserva o layout aprovado no documento
OpenPencil `tab-dd4e94-2`. O diretório `b2/` contém as sete telas e todos os
estados adicionais de pedidos e fila presentes nessa revisão.

Os JSON são exportações completas das propriedades e árvores de camadas,
incluindo os IDs de origem. Os SVG são prévias vetoriais reimportáveis como
camadas editáveis pelo comando de importar SVG do OpenPencil. A exportação
reportou zero efeitos incompatíveis em todos os onze SVG.

O snapshot contém o nome FlashFlow usado quando a B2 foi aprovada. O novo nome
Zappex e o ícone aplicado no código estão documentados em `branding/README.md`.
As mudanças funcionais posteriores devem produzir uma nova revisão do design,
preservando esta referência aprovada.

O manifesto identifica a revisão e registra SHA-256 e tamanho de cada arquivo.
Esses arquivos são versionados no projeto para revisão, preservando as duas
revisões de design e seus manifestos.

Para reproduzir uma tela, abra seu SVG no navegador ou importe-o em uma página
vazia do OpenPencil. Para inspecionar as propriedades originais e comparar
revisões, use o JSON correspondente. Os JSON são dados de intercâmbio e não
substituem um documento nativo do editor. Os SVG podem ter diferenças de
métricas de texto se as fontes originais estiverem indisponíveis.

## Revisão Zappex

`zappex-b2/` preserva a revisão de identidade aplicada às sete páginas B2 no
OpenPencil. As onze composições mantêm o layout aprovado e usam o novo nome e
ícone, incluindo a navegação compacta. Contém árvores JSON, SVGs editáveis com
o ícone PNG embutido e uma prévia PNG da tela de pedidos. O manifesto registra
os hashes dos arquivos e do ícone de origem. O exportador não reportou efeitos
incompatíveis.

`native-windows.png` é uma captura da interface no WebView2 com dados sintéticos.
A revisão original `b2/` continua disponível para comparação. Os JSON registram
as propriedades expostas pelo editor. Os SVG preservam a geometria visual e
podem ser reimportados. Esses artefatos não são um arquivo nativo .fig.
