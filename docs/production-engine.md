# Motor de produção Zappex

O agente prepara a criação com as Creative Rules externas e envia os prompts
finais ao motor Go. O aplicativo persiste o plano antes de receber autorização
de execução. A fila conserva os recibos do Chrome e os arquivos confirmados.

Novos pedidos do painel usam [preparação pelo agente](preparacao-pelo-agente.md)
com 1 a 18 cenas por variação, fala opcional e captura dos MDs no SQLite. O motor recebe
prompts completos e não renderiza templates.

```mermaid
flowchart LR
    Rules["Creative Rules externas"] --> Agent["Agente de IA"]
    Agent -->|"MCP stdio no mesmo executável"| App["Zappex Go"]
    App --> Plan["Plano imutável"]
    Plan -->|"Autorização explícita"| Queue["Fila persistente"]
    Queue --> Flow["Executor Chrome e RPC de leitura"]
    Flow --> History["Recibos e resultados"]
    History --> Cards["Cards de dados no desktop"]
```

## Fluxo disponível

1. Consultar zappex_creative_context e ler os arquivos aplicáveis.
2. Importar a referência com zappex_import_material ou usar um material já
   registrado. O caminho é local ao processo MCP.
3. Registrar zappex_create_production com UUID, nome, referenceId e scenes.
   Cada cena tem ID, nome e videoPrompt. Uma cena geradora tem imagePrompt.
   Uma reutilização indica reuseImageFrom com o ID do gerador anterior.
   A fala opcional precisa constar exatamente no prompt. contextHash opcional
   registra o hash do contexto usado pelo agente.
4. O registro retorna o pedido preparado. Para executar após autorização do
   usuário no chat, usar zappex_approve com number igual ao UUID e
   userAuthorized=true. O destino exige um executor pareado e autorizado.
5. Acompanhar zappex_wait_order e os diagnósticos existentes pelo UUID.
6. Consultar zappex_list_videos ou a aba Vídeos. A pasta de um card é obtida
   pelo ID do registro. A interface não carrega os bytes do MP4.

Produções desta versão suportam uma referência principal, 9:16, modelos
listados no aplicativo e até 18 cenas por plano. Cada cena gera um vídeo.
Cenas reutilizadas não geram uma nova imagem. O motor verifica os modelos e
a cotação durante a execução. Pausas e resultados incertos continuam exigindo
as decisões explícitas já implementadas.

## Creative Rules

O pacote de dados está em /creative-rules no monorepo. O código de instalação
em internal/creativerules não incorpora os textos no executável. A pasta pode
acompanhar o aplicativo como componente opcional ou ser instalada depois.
ZAPPEX_RULES_PACKAGE aponta para o pacote distribuído. O comando
zappex --seed DESTINO instala somente em pasta nova ou scaffold vazio.
ZAPPEX_LIBRARY_DIR aponta para a biblioteca editável utilizada pelo agente.

O contexto entregue por MCP funciona como instrução para o agente. O cliente
de IA decide como incorporá-lo à conversa. O servidor não pode definir o
system prompt interno de um cliente arbitrário. O motor pode executar prompts
finais sem a biblioteca instalada. A biblioteca é necessária para o fluxo
criativo configurado pelo usuário e para preparar pedidos de formatos antigos.

A inicialização da API não cria nem atualiza as Creative Rules. Pedidos antigos
continuam com as capturas existentes. As ferramentas de leitura e edição de
arquivos permanecem para o agente. O cadastro permite personalizar um formato
oficial com um novo ID e editar formatos pessoais. O painel, o MCP e a
reserva leem o mesmo catálogo. Arquivos pessoais têm prioridade pelo caminho
completo, com exceção da base vazia de uma pasta recém-inicializada. A origem
é informativa e não participa do hash dos textos.

## Compatibilidade

O contrato zappex/1 congela manifestos e referências na publicação. Planos
históricos flashflow/1 mantêm seus corpos, hashes e identificadores. A
aprovação verifica o hash e associa cliente, instante e orçamento de execução.
Publicação com execução grava os dois efeitos na mesma transação.
Preparações históricas sem manifestos ficam preservadas e não podem ser
recompiladas. Uma nova preparação exige um novo pedido no contrato atual.
Contratos desconhecidos com manifestos são recusados e preservados.

A API confere a importação completa contra o despacho, inclusive prompts,
materiais, dependências, modelos e orçamento. O worker e a API compartilham a
transformação técnica do manifesto. Modificações e subconjuntos são rejeitados.

## Histórico de execução

O esquema SQLite v20 mantém queue_tasks.input como a entrada original. Novas
repetições e revisões usam queue_input_versions, com versões imutáveis por número
de tentativa. O executor recebe a versão autorizada e queue_attempts registra os
bytes e o hash efetivamente enviados. O diagnóstico inclui esses dados por tentativa.
Tentativas anteriores à atualização sem captura própria continuam com input ausente.
O aplicativo não inventa seu conteúdo histórico a partir da entrada atual.

zappex_prepare_take_revision recebe content com copy, videoPrompt e reason.
O prompt precisa conter a fala exata. O prompt de imagem original e a imagem
confirmada são preservados. preserve-copy impede alterar a fala capturada.
A revisão de concluído cria outro take e um destino --revisao, mantendo o MP4 anterior.
As substituições conservam a posição do original na fila.

A substituição de modelo exige pausa, hash da preparação e autorização explícita.
Takes ainda sem envio ou com falha confirmada de modelo de imagem indisponível
podem receber substitutos ligados ao original, sem checkpoints anteriores.
As referências de imagens compartilhadas apontam aos novos geradores.
Grupos sem projeto iniciado recebem versões de despacho em um registro separado.
Corpo, materiais, entradas e autorizações anteriores permanecem consultáveis.
A operação é transacional e uma repetição com o mesmo requestId é idempotente.

## Limites ainda abertos na migração

Os contratos históricos e os perfis possuem cobertura sintética descrita abaixo.
A biblioteca possui manutenção offline e distribuição opcional. A validação com
instalações reais existentes e com a conta real do Google continua pendente.
O aplicativo mantém o MCP no executável único.

Geração isolada de imagem, animação a partir de qualquer imagem externa sem
geração intermediária, extensão, montagem final e provedores adicionais ainda
não são capacidades do motor. O fluxo atual gera imagens e vídeos por cena.

O escopo do MCP é exclusivamente local, com transporte stdio no próprio
executável iniciado com --mcp. A validação prioriza Codex e Antigravity.
Transporte remoto e integração com clientes Web estão fora do escopo e não
são pendências da migração. A API permanece em loopback.

## Compatibilidade e validação da migração

Preparações históricas com manifestos usam os prompts, IDs e destinos já
registrados. A consulta de pedidos e capturas preserva os registros anteriores.
A preparação por templates e a interpretação das estratégias antigas de clonagem
foram removidas. Publicações novas exigem o contrato de cenas, com associação
válida das imagens e igualdade literal da fala em preserve-copy.

O monitor inclui state, activeTake e confirmedDownloads. Retorna os estados
in_progress, completed, partially_completed, paused, executor_disconnected,
needs_review, not_dispatched e cancelled. Grupos encerrados descontam somente
os vídeos omitidos. O painel indica Encerrado parcialmente quando aplicável.

A seção Conexões oferece perfis e executável Chrome. A troca exige que o
executor esteja desconectado e o navegador dedicado fechado. Não remove locks,
perfis ou sessões. Configurações inválidas são preservadas. Um perfil fixado
por ZAPPEX_BROWSER_PROFILE permanece sob controle do ambiente.

A biblioteca possui CLI Markdown offline e pacote ZIP independente com checksums. Veja
../creative-rules/README.md para instalação e comandos. A leitura e a
validação não inicializam pastas nem convertem layouts automaticamente.

pnpm test:production percorre o MCP, a API real, a fila e o executor Go em
Chromium interceptado até confirmar três MP4s, com pausas de 90 a 120 s
entre a confirmação de um MP4 e a liberação do próximo take.
Usa um projeto sintético previamente confirmado. A criação pela home tem
cobertura separada. O teste também verifica o histórico após reiniciar a API.

pnpm dev:win --isolated inicia uma instância temporária em Windows sem utilizar
os dados da instalação existente. pnpm test:win:hmr, test:win:reload e test:win:mcp
validam a janela, o reinício do backend e o servidor integrado no mesmo arquivo.
Esses testes não comprovam aceitação pelo serviço real do Google nem qualidade
criativa. Nenhuma geração paga é autorizada por executar testes de manutenção.

pnpm test:win:production CAMINHO/session.json usa uma sessão --isolated nova
e dois clientes MCP de teste ligados ao próprio executável da janela Windows.
O pareamento passa pelo WebView2. Um Chrome Windows com respostas interceptadas
executa três cenas, uma imagem nova e duas reutilizações. O teste confere
GUIDs, tamanhos, cabeçalhos MP4, espera mínima de 90 s após cada MP4, cards,
pausa e revogação.
Após reiniciar somente a instância da sessão, compara entradas, tentativas,
checkpoints, arquivos e pausa persistida e recusa reconexão da identidade revogada.
A criação do projeto usa um vínculo sintético previamente confirmado.
Sessões reais do Codex e do Antigravity não são controladas por esse teste.

Uma etapa separada registrou o executável permanente no Codex do WSL e usou
seu app-server local para descobrir as 46 ferramentas e consultar pedidos,
biblioteca, fila, navegador e vídeos. A thread foi efêmera, sem iniciar turnos
de IA. A biblioteca incompleta e o Chrome fechado foram reportados sem mudar
as instruções ou conectar o executor. A preparação criativa e a validação
do Google Flow real continuam dependentes da configuração local.
