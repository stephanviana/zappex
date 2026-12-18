# Auditoria de compatibilidade do FlashFlow

## Atualização da implementação

A etapa do motor descrita em [production-engine.md](docs/production-engine.md)
implementa produção por prompts finais, plano congelado, publicação e execução
transacionais, conferência completa da importação e cards de metadados.
A Creative Rules foi extraída para um pacote opcional externo. O compilador
de compatibilidade aplica os templates da captura. Estes pontos substituem as
pendências correspondentes listadas na auditoria original abaixo.

As revisões por tentativa e substituições de modelo usam registros separados
no esquema v19. A atualização seguinte acrescentou manifestos históricos,
clonagem shared/hook-body, estados de acompanhamento compatíveis, perfis Chrome
e comandos offline da biblioteca. A equivalência com instalações reais ainda
precisa de conferência. As seções abaixo preservam a auditoria original.

O escopo do MCP é exclusivamente local por stdio, com o próprio executável.
Codex e Antigravity são os clientes prioritários de validação. Transporte
remoto e clientes Web estão fora do escopo e não são bloqueios da migração.

## Validação de 18 de dezembro de 2026

- Fluxo MCP até três MP4s confirmados em Chromium interceptado e conferência do
  histórico após reiniciar a API, sem duplicar takes.
- Correção de bloqueio SQLite ao consultar uma fila com takes ativos.
- Janela Wails nativa Windows com dados temporários, HMR preservando a página
  e reinício após alterações Go e restauração do código.
- Executável Windows da mesma janela iniciado com --mcp, respondendo initialize
  e tools/list com 46 ferramentas, encerramento por EOF e código zero.
- Creative Rules em ZIP com checksums, instalação posterior, validação,
  restauração e prévia de conversão verificadas com arquivos temporários.
- Nova publicação preserve-copy exige igualdade exata, incluindo espaços.
  Manifestos antigos são aprovados sem reescrever prompts ou destinos.
- Pipeline completo na janela Windows, com dois clientes MCP sintéticos
  ligados ao executável do próprio app: biblioteca externa, referência,
  pareamento pelo WebView2, três downloads, uma imagem nova e duas reutilizações.
- Pausa entre takes e intervalo mínimo de 45 s conferidos. Reaprovar não cria
  takes adicionais. Revogar impede novas gerações e reconexão da identidade.
- Reinício solicitado à própria sessão, sem modificar código compartilhado.
  Entradas, tentativas, checkpoints, arquivos e pausa persistida permanecem
  iguais, sem duplicação de takes. Outras instâncias usam portas independentes.
- Testes do registro MCP executados nativamente no Windows em configurações
  temporárias de Codex e Antigravity. Preservação de entradas, caminho estável
  e recusa de executáveis temporários verificados, sem reconfigurar clientes reais.
- Suíte Go com detecção de condições de corrida passou nos 18 pacotes.
- Executável permanente bin/flashflow.exe compilado e registrado como flashflow
  no Codex local do WSL. A configuração anterior foi preservada sem backups.
- O app-server do próprio Codex descobriu as 46 ferramentas e executou consultas
  de pedidos, biblioteca, fila, navegador e vídeos em thread efêmera, sem turnos
  de IA. Essa validação usou a API da janela Windows já aberta.
- O ambiente consultado informou biblioteca modular incompleta e Chrome fechado.
  As instruções locais permaneceram intactas. Login, catálogo da sessão real
  e gerações continuam dependendo da configuração e da autorização correspondentes.

A criação pela home e os recibos do executor continuam com testes de navegador
separados. O teste integrado usa um projeto sintético previamente confirmado.
Não houve login real no Google nem geração paga. A validação sintética usou
executáveis temporários. A etapa seguinte produziu o executável permanente
para registro local no Codex, sem criar instalador.

A validação cobre MCP por stdio com 46 ferramentas, preparação direta e aprovação
sintéticas, leitura do contexto e importação de materiais, recusa de manifesto
alterado ou parcial, cards e rascunhos no Chromium e executor isolado.
O pipeline e os testes de registro MCP acima foram executados no Windows.
Os comandos de compilação cruzada continuam sendo evidência de compilação.

Revisão de 17 de dezembro de 2026. A referência é o legado no commit
`0a45fe4`. O FlashFlow em `next/` continua independente. **Ainda há bloqueios
para substituir o legado.** A equivalência dos nomes das ferramentas e do
esquema SQLite cobre apenas parte do comportamento.

## MCP e distribuição

O build de Windows em `scripts/build-windows.mjs` compila um único alvo Go
(`.`) para `bin/flashflow.exe`. Em `main.go`, a escolha do modo em `cli.go`
ocorre antes da criação da janela e do início da API. O instalador configura
o servidor `flashflow` com o caminho absoluto do próprio app e
`args = ["--mcp"]`. Não há alvo ou binário MCP separado.

O Codex ou Antigravity inicia outro processo do mesmo arquivo e troca
mensagens por stdin/stdout. O painel mantém a API local de pedidos e fila.
É possível negociar o protocolo e listar ferramentas com o painel fechado.
Para operar os pedidos, a API do painel precisa estar disponível. O worker
pode estar conectado pelo desktop ou pelo MCP. Os locks impedem duplicação.

A comparação entre o resultado real de `tools/list` e os conectores da sessão
encontrou os 30 nomes de operação e os 12 de navegador após trocar o prefixo
`flow_` por `flashflow_`. Scripts e skills que chamam os nomes antigos precisam
ser adaptados. Na leitura local das configurações do Codex e do Antigravity
no WSL, os dois servidores legados ainda estavam registrados. A etapa de
aceitação acrescentou flashflow ao Codex do WSL, preservando essas entradas.
Os contratos de instalação foram testados em arquivos temporários no Windows.
A descoberta e as consultas pelo Codex real foram validadas; a aceitação no
Antigravity e a operação criativa completa continuam pendentes.

## Bloqueios para substituir o legado

### 1. Compilação da preparação e histórico

- O legado usa os templates por take em
  `packages/protocol/src/preparation-variation.ts`. O Go consulta o catálogo e
  as origens das imagens, mas `internal/orders/compiler_chunks.go` monta o vídeo
  com texto fixo quando falta direção. `clampText` corta por bytes e pode
  truncar uma fala ou quebrar UTF-8. Portar a composição pelos templates da
  captura e validar limites antes de persistir. Comparar textos e manifestos
  dos três takes nos formatos de fábrica, personalizados e clonagem.
- `internal/orders/lifecycle.go` grava produtos e revisão. `dispatch.go`
  recompila ao aprovar. O legado guarda manifestos na preparação. Validar
  pedidos preparados antes de atualizar, inclusive contratos antigos de
  clonagem com par de imagens ou `imageStrategy`. O caminho atual de
  `resolveCloneStages` exige `scenePlan`. Verificar também se a publicação com
  execução deve falhar por inteiro quando a aprovação falha após a publicação.
- As 18 migrações geraram os mesmos 43 objetos SQLite em bases vazias ao
  normalizar espaços e caixa no DDL. Isso não verifica os JSONs, hashes,
  capturas, revisões e recibos já gravados. Validar com instalações sintéticas
  preenchidas pelo legado. Manter separados `~/.flow-batch` e `~/.flashflow`.

### 2. Autorização, revisão e recuperação

- `internal/server/routes_executor.go` autentica o executor e encaminha o lote
  para `EnqueueApproved`. A validação ainda precisa vincular cada entrada
  recebida ao manifesto autorizado completo, incluindo cliente, orçamento,
  identidade da variação, materiais e conteúdo. O teste HTTP envia apenas um
  take de um manifesto de três. O servidor aceita esse subconjunto e o
  monitor agora o sinaliza como incompleto.
- `internal/orders/model_replacement.go` altera corpo e entradas em linha e
  rejeita qualquer tentativa iniciada. O legado preserva o original, cria
  substitutos e admite falha comprovada de modelo indisponível antes do envio.
  Portar o versionamento e o remapeamento das imagens compartilhadas.
- Em `internal/queue/mutations_actions.go` e `revisions.go`, novas tentativas
  ainda atualizam a entrada da tarefa. Preservar a entrada original e resolver
  o conteúdo por tentativa. Testar revisão de falha e de concluído, cópia
  imutável em `preserve-copy`, nova autorização e nenhuma imagem adicional.
- Verificar recuperação, pausa, revogação e fechamento parcial em conjunto.
  O monitor Go usa `stopped` com motivo para vários casos que o legado
  distingue por status. Faltam equivalência de `activeTake`, `confirmedDownloads`
  e desconto dos takes omitidos em grupos encerrados. A contagem conservadora
  atual pode mostrar um grupo encerrado parcialmente como incompleto.

### 3. Contratos dos agentes e painel

- `flashflow_prepare_take_revision` ainda exige `original` com prompt de
  imagem. O legado recebe `content` com `copy`, `videoPrompt` e `reason` e
  exige a fala exata no prompt. Portar o contrato até a persistência.
  Comparar argumentos, limites, erros e resultados das 42 ferramentas com
  os mesmos cenários. A validação Go de argumentos cobre apenas parte do
  esquema anunciado. A renovação HTTP também diverge entre
  `/manage/session/renew` e `/manage/session`.
- `internal/browser/config.go` tem suporte a perfis. O serviço Wails e o painel
  ainda não oferecem criar e selecionar perfis como no Electron. A aba de
  pedidos desmonta o formulário ao trocar de tela. O catálogo RPC é manual e
  o formulário permite salvar após o modelo selecionado ficar indisponível.
  Cobrir rascunho com anexos, catálogo retirado e troca de perfil.
- A CLI nova tem modos MCP, instalação e seed. Conferir equivalência de
  manutenção offline da biblioteca, incluindo divisão, conversão e restauração.
  O checkout Go entrega o conjunto completo da captura. Validar a seleção dos
  documentos aplicáveis a cada formato.
- Em `internal/flowexec/dispatch.go`, comparar a identidade da importação
  (ID do despacho no Go e ID do manifesto no legado) e os nomes das pastas.
  O legado remove acentos e usa a etiqueta do formato. Preservar todos os
  destinos de takes existentes.

## Correções verificadas nesta auditoria

- O instalador recusa arquivos ausentes, testes e executáveis temporários da
  ponte. Removida a busca de um binário alternativo na pasta atual. O registro
  usa a URL do servidor em execução, respeita `CODEX_HOME` e repassa configurações
  personalizadas do navegador. Modos CLI misturados são rejeitados antes de gravar.
- O MCP orienta o acompanhamento por UUID. O checkout aceita o agente padrão,
  a renovação aceita `orderId` ou número e o catálogo aceita `projectId` opcional.
  A aprovação de revisão aceita omitir `requestId` e usa o UUID da revisão.
  A troca de modelo exige o hash da preparação e rejeita divergência.
- A resposta de materiais aceita referência de 8 MiB codificada em base64.
  O limite anterior de 4 MiB truncava o JSON. Respostas excessivas geram erro.
- Progresso e checkpoints exigem conexão e tentativa correspondentes. Uma falha
  de escrita no WebSocket deixa o envio incerto. A conclusão exige quatro ou
  cinco checkpoints, IDs correspondentes, GUID, tamanho positivo e MP4 no
  destino registrado. A recuperação também confere o recibo. O Chrome verifica
  os bytes localmente. A fila confere o intervalo de 45 segundos inclusive
  para tarefas cadastradas depois da conclusão.
- O monitor consulta os manifestos do despacho quando ausentes na preparação.
  Exclui originais substituídos do total atual. Um MP4 recebido de três
  esperados aparece na consulta sem produzir uma conclusão falsa.

## Evidência e limites

- `go test -race -count=1 -tags gtk3 ./...` passou nos 16 pacotes em Linux.
  `pnpm lint` e `pnpm format:check` também passaram.
- Processo Go em Linux com `--mcp`, `initialize`, `notifications/initialized`
  e `tools/list`. Saída JSON-RPC válida e encerramento por EOF. Instalações
  testadas apenas em diretórios temporários.
- `pnpm test:browser` inclui compilação React, bindings Wails, biblioteca,
  materiais, pedidos, ciclo e layout em Chromium isolado.
- `pnpm test:executor` cobre a home direta, Projects com tour e controles
  ambíguos, geração simulada, reutilização e recuperação de download. O
  executor usa RPC de leitura para catálogo, mídia e acompanhamento. Criação,
  upload e envio ainda dependem da interface.
- Comparação byte a byte de `base.md` e dos arquivos de `formatos/` das
  bibliotecas de fábrica. A biblioteca ativa permaneceu intacta.
- `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go test -exec /bin/true ./...`
  verificou compilação cruzada. Esse comando não executa os testes no Windows.

Antes da troca, validar a aceitação em sessões reais dos dois clientes MCP
usando um executável em caminho permanente. O teste integrado Windows usa
clientes de protocolo sintéticos e um projeto previamente confirmado; a
criação pela home tem cobertura sintética separada. Login real, aceitação
pela home atual do Google e qualidade final continuam sem validação.
Nenhum pacote Windows ou mídia paga foi gerado.
