# Interface B2

A implementação acompanha as páginas B2 do documento OpenPencil
“FlashFlow — Redesign Explorations (3 Variants per Screen)”. As telas usam os
contratos do aplicativo, com estados e contagens reais.

## Navegação e tamanho da janela

A navegação lateral ocupa 222 px, mais o divisor de 1 px. Os cabeçalhos de
computador mantêm 79 px de altura. Abaixo de 1280 px, a navegação mostra
ícones e Pedidos alterna entre cadastro e lista no botão do cabeçalho.
A variante de 1080 × 768 mantém a área do produto em um painel com rolagem.
Janelas menores reorganizam os controles sem rolagem horizontal da página.

O aplicativo mantém as fontes do sistema. Não baixa fontes ou dependências
visuais externas.

## Telas

- **Pedidos:** produtos em abas, materiais acumulativos, uma imagem principal
  e um MP4 por produto com clonagem. O rodapé de formatos personaliza o grupo
  padrão que recebeu foco por último. Os materiais são preservados ao trocar
  de aba, modo ou tela. O número de takes vem das cenas finais do preparo.
- **Fila:** contagens, variações e cenas reais, detalhes do take e recibos.
  As decisões de revisão aparecem no aviso da fila. Recuperação e resolução
  mantêm as verificações da tentativa e não retomam a fila automaticamente.
- **Vídeos gerados:** tabela de metadados, filtros, paginação e detalhes de fala
  e prompt. Abrir pasta usa o ID registrado. A tela não carrega arquivos de mídia.
- **Biblioteca:** catálogo oficial e pessoal, busca, prévia e regras gerais.
  O menu de opções mantém a cópia opcional das regras para uma pasta pessoal
  nova ou vazia. Arquivos oficiais continuam preservados.
- **Editor:** painel lateral com Markdown, linhas, índice de títulos e prévia
  do nome no catálogo. Ctrl+Enter salva. Fechar com alterações exige decidir
  se elas serão descartadas.
- **Conexões:** Google Flow, agentes MCP, clientes autorizados e serviço local.
  Consultar a sessão, parear, conectar e desconectar continuam sendo ações explícitas.
- **Configurações:** densidade, recolhimento do menu, avisos na interface e
  caminho do Chrome. As pastas são informativas e podem ser abertas. O workspace
  exibido é o padrão de `--mcp`; um cliente pode fornecer seu próprio caminho.

As preferências visuais usam a chave `zappex.interface.v1` do armazenamento
local da interface, com leitura compatível da chave `flashflow.interface.v1`.
Não alteram configurações globais.
Avisos de revisão e conclusão são emitidos quando a aplicação observa novos
estados; o som breve é opcional. Mensagens transitórias não deslocam os
cabeçalhos nem bloqueiam os botões da tela.

## Validação

`pnpm build:ui`, `pnpm lint`, `pnpm test`, `pnpm test:browser` e
`pnpm format:check` continuam sendo executados na raiz.

O teste de navegador usa armazenamento temporário e valida navegação,
responsividade, materiais, preservação do rascunho, edição de formatos,
preferências e resolução de takes. Também confere a geometria principal B2 e
registra capturas em `.cache/redesign-*.png`, incluindo pedido preenchido e
fila em revisão. Esses testes não comprovam login real ou qualidade do Flow.
