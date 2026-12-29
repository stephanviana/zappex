# Zappex

Aplicativo principal do repositório, mantido na raiz, com backend Go, React, Tailwind CSS e
componentes shadcn/ui. Módulo Go, workspace pnpm, dependências e testes próprios.
O aplicativo e o MCP distribuídos executam sem Node ou Playwright instalados.
O servidor integrado oferece 46 ferramentas, incluindo contexto criativo,
importação de materiais, produção por cenas e consulta dos vídeos confirmados.

O motor recebe planos de cenas e prompts finais pelo MCP. A aba Vídeos mostra
cards com dados e acesso à pasta. A Creative Rules é distribuída separadamente
em `creative-rules/` e instalada opcionalmente, sem textos embutidos.

O fluxo disponível e seus limites estão em
[Motor de produção](docs/production-engine.md).

Versões fixadas — Go 1.27.4, Wails 3.1.0, React 19.3.1, Tailwind CSS 4.3.5,
Vite 8.4.4 e pnpm 12.15.0. Nenhuma CLI Wails global é necessária.

## Desenvolvimento e validação

Execute na raiz do repositório.

```sh
pnpm install --frozen-lockfile
pnpm build:ui
pnpm lint
pnpm test
pnpm test:browser
pnpm test:executor
pnpm format:check
```

No Linux, `pnpm test` usa GTK 3/WebKitGTK 4.1. Os testes da interface usam o
modo servidor Wails com `go run`, bancos e materiais temporários. O teste do
executor inicia Chromium dedicado e intercepta todas as requisições. Valida
imagem nova, reutilização, modelos exatos, prompts, recibos RPC, checkpoints,
download com GUID e as variantes da home. Nunca acessa gerações reais.
Configure `PLAYWRIGHT_BROWSERS_PATH` caso o Chromium de testes esteja em cache
próprio. Para instalar o navegador de desenvolvimento, use
`pnpm exec playwright install chromium` mediante necessidade.

## Execução e dados

O painel segue a proposta B2 do OpenPencil, com navegação lateral para Pedidos,
Fila, Vídeos gerados, Biblioteca, Conexões e Configurações. O cadastro permite
personalizar formatos da biblioteca Markdown externa. O backend Go possui SQLite v20, validador de
preparações, pareamento P-256, HTTP/WS local,
fila persistente, revisão de takes e recuperação autorizada de downloads.

Produtos do rascunho usam abas e mantêm materiais e seleções ao navegar.
Em janelas compactas, o menu usa ícones e o cabeçalho alterna entre o cadastro
e os pedidos salvos. Configurações salva densidade, recolhimento do menu e
avisos no armazenamento local da interface. Os caminhos exibidos refletem o
ambiente do aplicativo; o caminho do Chrome continua usando a configuração
existente. Veja os detalhes da [interface B2](docs/interface-b2.md).

No Windows, a janela abre centralizada na área útil do monitor principal.
O tamanho inicial de até 1280 × 850 é reduzido conforme a resolução e a escala
do Windows, com margem para manter a barra de título e os controles visíveis.
Depois de abrir, a janela permite redimensionamento e maximização normais.
O teste nativo de abertura pode ser executado no PowerShell com
`$env:ZAPPEX_TEST_WINDOW='1'; go test . -run TestMainWindow -count=1`.
Ele abre e fecha uma janela de teste com perfil temporário, sem acessar os
pedidos ou perfis do aplicativo. Remova a variável ao terminar o teste.

O armazenamento padrão é `~/.zappex/`, com banco em
`data/zappex.sqlite`, materiais em `data/materials`, biblioteca em
`biblioteca` e perfil Chrome em `browser`. O aplicativo não importa dados da
instalação antiga automaticamente. Caminhos configuráveis pelo ambiente nativo
incluem `ZAPPEX_HOME`, `DATABASE_PATH`, `MATERIALS_DIR`,
`ZAPPEX_LIBRARY_DIR`, `LIBRARY_DIR`, `ZAPPEX_DOWNLOADS_DIR`,
`ZAPPEX_BROWSER_HOME`, `ZAPPEX_BROWSER_CHROME` e
`ZAPPEX_BROWSER_PROFILE`. Não há leitura automática de `.env`.
As variáveis antigas `FLASHFLOW_*` ainda são aceitas como aliases; uma variável
`ZAPPEX_*` definida tem prioridade, inclusive quando vazia.

A API escuta somente em `127.0.0.1:4319`. `ZAPPEX_API_ADDR` permite outra
porta de loopback. Fechar o aplicativo encerra seu servidor e worker.

Em Conexões, use Abrir login para entrar no Chrome comum e feche a janela ao
terminar. Solicite o pareamento e confira o código no painel. Conectar Flow
conecta o perfil dedicado e o executor autorizado, preservando a pausa. Falhas
e interrupções exigem ação explícita, sem reconexão ou reenvio automático.

Atualizar modelos consulta o catálogo RPC da sessão sem modificar o rascunho.
Um modelo retirado permanece identificado no rascunho; nenhum substituto é
escolhido automaticamente.

### Formatos oficiais e pessoais

O Zappex lê o pacote opcional indicado por `creative-rules-package.json` ao lado
do executável, uma pasta legada `creative-rules/` ou o caminho de `ZAPPEX_RULES_PACKAGE` (pasta ou ZIP com checksums). Em desenvolvimento,
`pnpm dev` e `pnpm dev:win` usam o pacote do repositório por padrão. Guarde as
instruções pessoais em uma pasta separada, definida por `ZAPPEX_LIBRARY_DIR`
ou `LIBRARY_DIR`. O aplicativo não incorpora formatos ou prompts no executável.

- **Atualizar formatos** relê as duas origens. Oficiais e pessoais coexistem,
  inclusive com o mesmo nome de arquivo. Os IDs completos são, por exemplo,
  `official/fabrica-padrao` e `personal/fabrica-padrao`.
- **Personalizar** cria um Markdown pessoal independente. O mesmo ID local pode
  existir em cada origem. **Editar formato** salva somente o documento pessoal.
  A origem oficial, a versão e o hash do pacote usado ficam registrados no
  SQLite. A Biblioteca exibe a origem mesmo após editar a cópia ou atualizar
  o pacote, sem criar arquivos de metadados na pasta pessoal.
- Os seletores de pedidos agrupam formatos por origem. Alterar o primeiro
  título `#` muda o nome apresentado e preserva o identificador.
- **Regras gerais** oferece os modos Oficial, Complementar e Personalizado.
  Complementar usa a base oficial e o texto pessoal, com prioridade criativa
  para o complemento. Personalizado utiliza somente a base pessoal.
- A escolha do modo fica no SQLite. O texto pessoal fica em `base.md`. Leituras
  não inicializam armazenamento. A configuração inicial preserva o uso de uma
  base pessoal já preenchida, quando existente.
- Pedidos novos guardam IDs com origem. Pedidos antigos mantêm seus IDs. Na
  reserva, o aplicativo captura as instruções exatas no SQLite. Alterações
  posteriores não modificam essa captura. Pedidos antigos de clonagem mantêm `clone`. Novos grupos podem selecionar
  `official/clone` ou `personal/clone`, preservando MP4, modo e análise.

`zappex --library catalog`, `status` e `validate` consultam o conjunto usado
pelo painel. Com `--directory PASTA`, consultam somente essa pasta. Os comandos
`init` e `package` trabalham sempre em uma única pasta. Consulte a
[biblioteca](creative-rules/README.md) e a [preparação pelo agente](docs/preparacao-pelo-agente.md).

## Agentes conectados

Em Conexões, o painel lista as sessões MCP ativas pelo nome informado pelo
cliente. A instalação da configuração não indica uma conexão ativa. O painel
atualiza a lista a cada 10 segundos; sessões sem sinal de vida expiram após
60 segundos. Mais de um agente pode estar conectado.

Use **Conectar outro agente** para instalar automaticamente em Codex ou
Antigravity, ou gerar uma configuração para outro cliente MCP local por stdio.
A configuração manual fornece command, args e env do executável permanente.
O formato do arquivo de destino depende do agente. A API precisa estar aberta.
Esse fluxo não registra provedores remotos.

## MCP único embutido em Go

O MCP atende clientes locais por stdio, com validação prioritária no Codex e
Antigravity. Transporte remoto e clientes Web estão fora do escopo.

O próprio aplicativo (`zappex.exe --mcp`) fornece o servidor MCP `zappex`,
com ferramentas `zappex_*` para pedidos, preparação, fila, diagnósticos e
navegador, sem precisar instalar um segundo executável. Use
`zappex_browser_pair`, confirme no painel, conecte o Chrome e inicie o worker
quando necessário. O desktop também pode manter o worker conectado. Locks
impedem dois workers e operações concorrentes no mesmo navegador.

A listagem, busca de imagens, catálogo e acompanhamento usam RPC de leitura.
Criação de projeto, configuração de geração, upload, seleção de frame e envio
usam controles da interface. Download usa o Chrome e só conclui após confirmar
GUID, bytes e cabeçalho MP4. RPC de geração direta não é utilizada.

As ferramentas de pedido incluem `zappex_list_orders`, `zappex_checkout`,
`zappex_publish`, `zappex_approve` e `zappex_wait_order`. Execução exige
autorização específica no chat. Uma revisão ou recuperação não repete gerações
anteriores. `zappex_browser_recover_download` consome uma autorização de
recuperação existente e baixa somente o vídeo já registrado.

### Intervalos de envio ao Flow

O Zappex sorteia uma pausa a cada etapa, dentro das faixas definidas em
[`internal/flowtiming/intervals.go`](internal/flowtiming/intervals.go).

| Início da pausa                                      | Próxima etapa                  | Pausa    |
| ---------------------------------------------------- | ------------------------------ | -------- |
| Referência enviada, confirmada e anexada             | Preparar a geração da imagem   | 20–30 s  |
| Imagem gerada ou reutilizada confirmada              | Preparar a geração do vídeo    | 30–45 s  |
| Download do MP4 confirmado, inclusive em recuperação | Liberar o próximo take na fila | 90–120 s |

Quando a imagem é reutilizada, a primeira pausa é dispensada. A última vale
para todos os clientes. O horário de liberação fica salvo no SQLite e continua
valendo após reiniciar. Os tempos de processamento e confirmação do Flow
se somam às pausas. Um alerta de atividade incomum continua exigindo revisão.

### Formatos com cenas livres

Novos pedidos do painel usam `agent-scenes/2`. A biblioteca Markdown orienta
o agente sobre quantidade, ordem das cenas e presença de fala. Cada variação
aceita de 1 a 18 cenas. É possível preparar um único take sem copy.
No cadastro, a quantidade representa variações. O total de takes e imagens
é calculado a partir das cenas finais na publicação.

Pedidos anteriores `agent-scenes/1` mantêm seus três takes com fala.
Na clonagem `preserve-copy`, a transcrição por cena protege também trechos sem
fala. A revisão aceita copy vazia e mantém as verificações da imagem e dos recibos.
Veja o [contrato de preparação](docs/preparacao-pelo-agente.md).

### Revisar uma interrupção

Em **Conexões**, clique em **Atualizar** para ver o take e os recibos da tentativa
atual. Um alerta de atividade incomum durante o take pausa os próximos envios.
A pausa persiste ao reconectar. Os cookies e o perfil permanecem intactos.

- Com recibos da imagem e da operação, **Recuperar vídeo** acompanha a operação
  por RPC e baixa o MP4 pelo Chrome. No projeto já aberto, a consulta funciona
  mesmo com o editor oculto. A troca de projeto mantém as verificações da interface.
- Sem confirmação, confira o projeto antes de decidir. **Encerrar como falha**
  finaliza o take e invalida a recuperação pendente. **Não enviado** exige
  confirmação do usuário e fica indisponível com recibo de geração.
- O agente pode consultar `zappex_queue_status` e `zappex_order_diagnostics`.
  A decisão sobre o take usa `zappex_resolve_take`. Para criação de projeto
  incerta, o agente revisa o grupo com `zappex_review_dispatch` e pode
  encerrá-lo definitivamente com `zappex_close_dispatch` mediante autorização.
  O grupo encerrado mantém seu histórico e deixa de bloquear os demais.
- A resolução não reenvia o take nem libera a fila. Depois de revisar as
  pendências, use **Retomar fila** ou solicite `zappex_queue_control` ao agente.
  A retomada executa o trabalho já autorizado. Takes que dependem de uma imagem
  ausente não recebem uma imagem substituta automaticamente.

O painel registra o próprio executável do Zappex (`--mcp`) no Antigravity ou
Codex somente quando o usuário aciona a instalação e o aplicativo compilado
está disponível. Preserva os demais servidores e não cria backups por padrão.
O cliente inicia um processo do mesmo programa com `--mcp` e conversa por
stdio. Mantenha o app aberto para a API de pedidos e fila. O processo MCP
não abre outra janela, banco de pedidos ou servidor HTTP. Os conectores
legados continuam cadastrados até uma troca explícita.

Use um caminho permanente para o app. A ponte de desenvolvimento recompila
em caminhos temporários e o instalador recusa registrá-los. O Codex usa
`--codex-home`, `CODEX_HOME` ou a pasta padrão, nessa ordem. A CLI também
aceita `zappex --install codex`, `--server`, `--workspace` e `--config`.
Os modos `--mcp`, `--install` e `--seed` são exclusivos.

No Codex executado no WSL, o próprio executável Windows pode ser registrado
pelo caminho Linux estável, usando a interoperabilidade já disponível no WSL:

```sh
codex mcp add zappex -- /CAMINHO/zappex/bin/zappex.exe --mcp --server http://127.0.0.1:4319
codex mcp get zappex --json
```

O processo MCP executa no Windows e compartilha o ambiente nativo do app.
Caminhos de materiais enviados a ele devem usar o formato Windows ou UNC.
As novas sessões do Codex carregam a entrada; mantenha o Zappex aberto para
consultar pedidos e fila. Essa configuração não remove os conectores legados.

## Ponte WSL para Windows

Gerar executáveis exige pedido explícito. Quando autorizado, execute
`pnpm dev:win` para iniciar Vite em `127.0.0.1:5177`, compilar com Go nativo
(`GOOS=windows`, `GOARCH=amd64`, `CGO_ENABLED=0`) e abrir o app no Windows.
WebView2 deve estar instalado. Não exige Docker nem Go no Windows.

React/CSS atualizam por HMR. Mudanças Go recompilam e reiniciam somente a
instância da ponte. Uma falha de build preserva a instância anterior. Cada sessão
mantém executáveis, logs e `session.json` em `.cache/dev-<UUID>/`, com perfil
WebView2 temporário próprio. CDP fica no loopback, porta 9338. Fechar a janela
ou pressionar Ctrl+C encerra a sessão e o Vite.

`ZAPPEX_DEV_VITE_PORT` e `ZAPPEX_DEV_DEBUG_PORT` configuram as portas.
`ZAPPEX_DEV_API_PORT` configura a API local (4319 por padrão). As três
portas precisam estar livres e ser distintas. Para validar ao lado de outra
instância, escolha outras portas e use `--isolated`.
A ponte não altera firewall ou rede do sistema. `pnpm check:win` consulta a
janela real; `pnpm test:win:hmr` e `pnpm test:win:reload` conferem atualizações
em uma sessão ativa. Essas ferramentas de teste exigem Node no Windows.
O reinício é solicitado por arquivo exclusivo da sessão, sem editar código
compartilhado. `ZAPPEX_DEV_SESSION` seleciona o session.json para esse teste.

`pnpm build:win` gera o executável único `bin/zappex.exe` para Windows amd64,
sem criar instalador. `pnpm dev` abre a aplicação no Linux.
O build incorpora o ícone e a versão do Zappex nos recursos do executável.
Os arquivos de identidade visual e sua origem ficam em `branding/`.
A distribuição usa o subsistema gráfico do Windows para abrir sem terminal.
Os modos CLI e MCP mantêm os canais de entrada e saída redirecionados; comandos
interativos podem usar o console existente do processo pai.

Quando solicitado, `pnpm build:win:installer` gera
`release/Zappex-Setup-0.1.0.exe`, seu SHA-256 e o manifesto dos arquivos.
O empacotamento usa NSIS 3.12 portátil, baixado para `.cache/installer-tools`
com SHA-256 fixado, sem instalar ferramentas globais. Requer Windows ou WSL
com interoperabilidade Windows. O instalador por usuário oferece atalhos,
desinstalação e um ZIP opcional Creative Rules com versão e hash no nome,
ao lado do executável. O descritor `creative-rules-package.json` identifica a
origem distribuída. A atualização preserva pastas Markdown e pacotes anteriores.
O ZIP de mesmo nome não é sobrescrito. A desinstalação preserva os pacotes de
instruções, além dos dados e personalizações.
Os atalhos usam um arquivo de ícone com nome derivado do conteúdo para evitar
que o launcher do Windows mantenha a imagem de uma versão anterior em cache.
A biblioteca editável em `~/.zappex/biblioteca` permanece preservada;
instalar as instruções nela usa `zappex --seed DESTINO`, somente quando nova
ou scaffold vazio. O desinstalador preserva os dados do usuário e arquivos
adicionados à pasta de instalação. A remoção de instalações legadas é uma
operação separada, com autorização explícita para os dados envolvidos.

## Compatibilidade da identidade

O nome do aplicativo e dos novos executáveis é Zappex. O servidor MCP se
identifica como `zappex`, anuncia ferramentas `zappex_*` e recursos `zappex://`.
Chamadas antigas `flashflow_*` e recursos `flashflow://` continuam aceitos como
aliases, sem duplicar o catálogo. Novas configurações usam a entrada `zappex`;
entradas legadas já cadastradas são preservadas e não são migradas automaticamente.
O módulo Go é `zappex`. Novos planos usam `zappex/1` e a API anuncia
`zappex-orders/1`; planos históricos `flashflow/1` continuam legíveis com seus
corpos, hashes e IDs originais. As variáveis canônicas usam `ZAPPEX_*` e o
armazenamento padrão é `~/.zappex/data/zappex.sqlite`.
A migração de uma instalação existente é uma operação explícita, com o
aplicativo e o Chrome dedicado fechados: move a pasta `.flashflow` para
`.zappex` e renomeia `data/flashflow.sqlite` para `data/zappex.sqlite`, preservando
materiais, biblioteca, perfis, capturas e históricos. Não sobrescreva uma pasta
de destino existente, não remova locks e não reescreva entradas históricas.
As preferências visuais passam a ser gravadas em `zappex.interface.v1`, com
leitura compatível da chave anterior. Namespaces internos de UUIDs determinísticos
continuam estáveis para impedir duplicações ao revisar um pedido existente.
O checkout fica na pasta `zappex`. Os arquivos de identidade visual e os
scripts de distribuição usam esse nome. O histórico aprovado da B2 permanece
em `design/b2`, separado da revisão atual em `design/zappex-b2`.

O rascunho do pedido é guardado automaticamente no IndexedDB do WebView,
incluindo arquivos anexados. A indicação no cadastro confirma quando a gravação
terminou. Uma falha de armazenamento apresenta um aviso. O pedido só é
cadastrado ao usar Salvar pedido.

Arquivos de formato inválidos são indicados na Biblioteca e isolados do
catálogo. Formatos válidos continuam disponíveis. A preparação ainda recusa
qualquer formato selecionado que esteja ausente ou vazio.

O relatório de conexões usa uma lista explícita de campos e omite códigos de
pareamento, identificadores de clientes e conteúdos de tarefas.
`node --test scripts/test-diagnostics.mjs` verifica esse relatório.

## Limite da validação

Os testes sintéticos verificam os contratos implementados. A aceitação do login,
a interface real do Google Flow e a qualidade das gerações exigem validação
correspondente no Windows. Cross compilation confirma compatibilidade de
compilação e não substitui executar essa versão na máquina de destino.

## Validação e manutenção adicionais

- pnpm test:production verifica três downloads pelo MCP e a API após reinício.
- pnpm dev:win --isolated usa dados temporários no Windows para conferência.
- pnpm test:win:mcp confere o modo MCP do próprio executável Windows.
- pnpm test:win:production CAMINHO/session.json exige uma sessão nova com
  --isolated. Valida dois clientes MCP sintéticos, biblioteca externa, referência,
  pareamento no WebView2, três MP4s, reutilização, espera mínima de 90 s após cada MP4, pausa,
  revogação e preservação após reinício. Usa Chrome nativo com todas as
  requisições da página interceptadas, sem acessar o Google Flow real.
- A seção Conexões permite criar e selecionar perfis e definir o Chrome.
- zappex --library oferece manutenção offline. Os comandos e a instalação
  opcional por ZIP estão em creative-rules/README.md.

A manutenção offline oferece init, status, validate, catalog e package.
As capturas dos pedidos ficam no SQLite. Atualizações preservam os textos locais.

O teste nativo do pipeline não opera sessões reais de Codex ou Antigravity.
Uma aceitação adicional pelo app-server do Codex local no WSL confirmou as
46 ferramentas e consultas de pedidos, biblioteca, fila, navegador e vídeos
com o executável permanente. Não iniciou turnos de IA nem gerações.
A aceitação no Antigravity e a conferência do Google Flow real continuam
separadas; testes sintéticos não autorizam gerações pagas.

## Pacotes, diagnóstico e primeira abertura

Na Biblioteca, **Pacote Creative Rules** instala e atualiza um ZIP local validado
por checksums. A prévia mostra versão e formatos antes da instalação. Cada
versão ocupa uma pasta própria em `~/.zappex/rules-packages`. A escolha ativa
fica no SQLite, prevalece sobre o pacote distribuído e preserva formatos
pessoais e capturas. Versões anteriores permanecem armazenadas.

`pnpm package:rules` é o comando de desenvolvimento para gerar um ZIP independente
com a versão do manifest.json do pacote. O comando preserva um destino existente
e não gera executável nem instalador do aplicativo. Execute-o somente quando
for solicitado gerar o pacote de distribuição.

**Conexões → Verificar ambiente** consulta Chrome, WebView2 no Windows, serviço
local, agente MCP, executor, sessão, biblioteca, pacote, espaço livre, banco e
integridade da instalação. O relatório compartilhável omite caminhos pessoais,
códigos de pareamento, prompts e identificadores de clientes. A consulta não
inicia produção nem abre o login. Sem manifesto, a integridade fica indicada
como não verificada. A conferência dos hashes não autentica o publicador.

O guia **Primeiros passos** aparece na primeira abertura e pode ser dispensado.
Reabra-o em Configurações. Seus links conduzem às telas existentes. O usuário
continua autorizando login, conexão e execução explicitamente.

Os testes de desenvolvimento adicionais usam somente armazenamento sintético.

- `node scripts/test-stage-rules-package.mjs` confere o ZIP e seu descritor em pasta temporária.
- `node scripts/check-installer-source.mjs` pré-processa o NSIS fixado com `/SAFEPPO`, sem gerar instalador.
- `node scripts/test-windows-installer-guard.mjs SESSAO/session.json` verifica a proteção contra atualização de um executável ativo da sessão isolada.
- `node scripts/test-windows-interface.mjs SESSAO/session.json` valida pacotes, diagnóstico e rascunho com anexo no WebView2, reiniciando apenas a sessão isolada.
