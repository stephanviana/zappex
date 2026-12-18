# Motor de produção FlashFlow

O agente prepara a criação com as Creative Rules externas e envia os prompts
finais ao motor Go. O aplicativo persiste o plano antes de receber autorização
de execução. A fila conserva os recibos do Chrome e os arquivos confirmados.

```mermaid
flowchart LR
    Rules["Creative Rules externas"] --> Agent["Agente de IA"]
    Agent -->|"MCP stdio no mesmo executável"| App["FlashFlow Go"]
    App --> Plan["Plano imutável"]
    Plan -->|"Autorização explícita"| Queue["Fila persistente"]
    Queue --> Flow["Executor Chrome e RPC de leitura"]
    Flow --> History["Recibos e resultados"]
    History --> Cards["Cards de dados no desktop"]
```

## Fluxo disponível

1. Consultar flashflow_creative_context e ler os arquivos aplicáveis.
2. Importar a referência com flashflow_import_material ou usar um material já
   registrado. O caminho é local ao processo MCP.
3. Registrar flashflow_create_production com UUID, nome, referenceId e scenes.
   Cada cena tem ID, nome e videoPrompt. Uma cena geradora tem imagePrompt.
   Uma reutilização indica reuseImageFrom com o ID do gerador anterior.
   A fala opcional precisa constar exatamente no prompt. contextHash opcional
   registra o hash do contexto usado pelo agente.
4. O registro retorna o pedido preparado. Para executar após autorização do
   usuário no chat, usar flashflow_approve com number igual ao UUID e
   userAuthorized=true. O destino exige um executor pareado e autorizado.
5. Acompanhar flashflow_wait_order e os diagnósticos existentes pelo UUID.
6. Consultar flashflow_list_videos ou a aba Vídeos. A pasta de um card é obtida
   pelo ID do registro. A interface não carrega os bytes do MP4.

Produções desta versão suportam uma referência principal, 9:16, modelos
listados no aplicativo e até 18 cenas por plano. Cada cena gera um vídeo.
Cenas reutilizadas não geram uma nova imagem. O motor verifica os modelos e
a cotação durante a execução. Pausas e resultados incertos continuam exigindo
as decisões explícitas já implementadas.

## Creative Rules

O pacote de dados está em /creative-rules no monorepo. O código de instalação
em next/creative-rules não incorpora os textos no executável. A pasta pode
acompanhar o aplicativo como componente opcional ou ser instalada depois.
FLASHFLOW_RULES_PACKAGE aponta para o pacote distribuído. O comando
flashflow --seed DESTINO instala somente em pasta nova ou scaffold vazio.
FLASHFLOW_LIBRARY_DIR aponta para a biblioteca editável utilizada pelo agente.

O contexto entregue por MCP funciona como instrução para o agente. O cliente
de IA decide como incorporá-lo à conversa. O servidor não pode definir o
system prompt interno de um cliente arbitrário. O motor pode executar prompts
finais sem a biblioteca instalada. A biblioteca é necessária para o fluxo
criativo configurado pelo usuário e para preparar pedidos de formatos antigos.

A inicialização da API não cria nem atualiza as Creative Rules. Pedidos antigos
continuam com as capturas existentes. As ferramentas de leitura e edição de
arquivos permanecem para o agente. A interface desktop oferece acesso à pasta.

## Compatibilidade

O contrato flashflow/1 congela manifestos e referências na publicação. A
aprovação verifica o hash e associa cliente, instante e orçamento de execução.
Publicação com execução grava os dois efeitos na mesma transação.
Preparações Go anteriores sem manifestos usam o compilador de compatibilidade.
Contratos desconhecidos com manifestos são recusados e preservados.

A API confere a importação completa contra o despacho, inclusive prompts,
materiais, dependências, modelos e orçamento. O worker e a API compartilham a
transformação técnica do manifesto. Modificações e subconjuntos são rejeitados.

## Histórico de execução

O esquema SQLite v19 mantém queue_tasks.input como a entrada original. Novas
repetições e revisões usam queue_input_versions, com versões imutáveis por número
de tentativa. O executor recebe a versão autorizada e queue_attempts registra os
bytes e o hash efetivamente enviados. O diagnóstico inclui esses dados por tentativa.
Tentativas anteriores à atualização sem captura própria continuam com input ausente.
O aplicativo não inventa seu conteúdo histórico a partir da entrada atual.

flashflow_prepare_take_revision recebe content com copy, videoPrompt e reason.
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

Permanecem contratos históricos ainda não suportados, gestão de perfis e
manutenção offline completa da biblioteca. Esta etapa não declara equivalência
total com o legado. O aplicativo mantém o MCP no executável único.

Geração isolada de imagem, animação a partir de qualquer imagem externa sem
geração intermediária, extensão, montagem final e provedores adicionais ainda
não são capacidades do motor. O fluxo atual gera imagens e vídeos por cena.

Clientes locais com MCP stdio podem iniciar o executável com --mcp.
ChatGPT Web e outros clientes remotos exigem transporte remoto autenticado.
Essa integração não foi implementada. A API permanece local.
