# Zappex

Aplicativo Go na raiz, com módulo Go, workspace pnpm, lockfiles,
scripts e testes próprios. O módulo Go é zappex.
Wails 3.1.0, Go 1.27.4, React 19.3.1, TypeScript estrito, Tailwind CSS 4.3.5,
componentes shadcn/ui locais, Vite 8.4.4 e pnpm 12.15.0. Não instalar CLI global.

O backend Go possui domínio de pedidos/biblioteca, SQLite v20, materiais por hash,
HTTP/WS em loopback, pareamento P-256, validador, fila persistente e executor
Chrome via CDP. O MCP está embutido no próprio executável do aplicativo
(`zappex.exe --mcp`), expondo o servidor único `zappex` e ferramentas `zappex_*`.
O MCP aceita somente ferramentas `zappex_*` e recursos `zappex://`.
Configurações novas usam `zappex`. Não adicionar aliases de identidade anteriores
nem fallbacks de configuração sem solicitação explícita do usuário.
Node é ferramenta de desenvolvimento/teste e não é necessário na execução distribuída.

Dados novos usam `ZAPPEX_HOME` ou `~/.zappex`, biblioteca em
`ZAPPEX_LIBRARY_DIR` / `LIBRARY_DIR`, navegador em `ZAPPEX_BROWSER_HOME`.
Preservar dados, capturas, perfis e downloads. Não migrar instalações antigas,
criar backups, gerar mídia paga ou retirar locks interrompidos automaticamente.
Login usa Chrome comum, sem CDP; conectar somente depois de fechar o login.
RPCs diretas são somente leitura. Criação/upload/envio usam a interface e
acompanhamento usa recibos de rede/RPC. Uma criação incerta impede nova criação;
um take recebido tem recibo exclusivo e nunca é repetido automaticamente.
Conclusão exige GUID, tamanho e MP4 confirmados pelo Chrome. Preservar a pausa.

Comandos na raiz — `pnpm build:ui`, `pnpm lint`, `pnpm test`,
`pnpm test:browser`, `pnpm test:executor` e `pnpm format:check`.
`pnpm test` usa GTK 3 no Linux. Testes de navegador usam Chromium isolado e
respostas sintéticas, sem validar integração real com Google Flow.

Gerar executáveis e instaladores de distribuição apenas mediante pedido explícito.
Quando autorizado, `pnpm build:win:installer` gera o instalador por usuário com
NSIS portátil fixado e verificado, sem limpeza automática de dados ou legado.
`pnpm build:win` compila
`bin/zappex.exe` com Go nativo, sem CGO.
`pnpm dev:win` abre a ponte WSL/Windows, Vite/HMR e reinício após mudanças Go.
`pnpm check:win`, `pnpm test:win:hmr` e `pnpm test:win:reload` validam uma sessão
ativa da ponte; exigem Node Windows apenas nas ferramentas de teste.
A ponte controla somente os processos que iniciou. Não alterar rede/firewall.

O cadastro reúne imagens e documentos em um seletor acumulativo, mantendo uma
única imagem principal no Flow. Quando há clonagem, um seletor exclusivo de MP4
vincula um vídeo aos grupos de clonagem do produto. Trocar o modo preserva os
materiais do rascunho. Imagens/documentos admitem 8 MB por arquivo; MP4, 64 MB.

Novas produções usam o plano zappex/1 congelado em orders. Planos flashflow/1
continuam legíveis sem reescrever os registros históricos. Prompts finais
podem vir do agente sem biblioteca instalada. O pacote independente de dados
fica em creative-rules/ e a instalação opcional usa ZAPPEX_RULES_PACKAGE.
O MCP oferece contexto, importação local e criação de produção. A aba Vídeos
mostra metadados e abre a pasta pelo ID registrado, sem carregar mídia.
Os limites de validação estão em docs/production-engine.md. O MCP atende exclusivamente clientes locais por
stdio, usando o próprio executável. Transporte remoto está fora do escopo e
não deve ser incluído como pendência da migração.

Revisões e repetições usam queue_input_versions e snapshots em queue_attempts.
Não regravar queue_tasks.input nem inventar snapshots de tentativas antigas.
Substituição de modelo cria novos takes, remapeia as imagens compartilhadas e
versiona despachos intactos em dispatch_model_versions. As views atuais são
projeções de leitura. Corpos originais, histórico e pausa são preservados.

A CLI --library oferece init, status, validate, catalog e package. --seed aceita
pacote externo em pasta ou ZIP com checksums e preserva bibliotecas existentes.
Capturas ficam no SQLite. Leituras e prévias não inicializam pastas.
Perfis só mudam com worker desconectado e Chrome dedicado fechado. Não remover
locks para viabilizar a troca. pnpm dev:win --isolated testa em dados temporários.
pnpm test:production inclui três MP4s sintéticos e reinício da API.
pnpm test:win:production CAMINHO/session.json valida uma sessão isolada nova
com dois clientes MCP sintéticos, WebView2, Chrome Windows interceptado,
downloads, pausa, revogação e reinício. A aceitação nos clientes reais é separada.
ZAPPEX_DEV_API_PORT permite coexistir com outra instância em loopback.
Reinícios de teste usam restart.request da própria sessão; não editar fontes
compartilhadas para reiniciar uma instância de validação.

Novos pedidos cadastrados no painel usam preparationMode=agent-scenes/2.
Pedidos existentes agent-scenes/1 mantêm seu contrato de três cenas com fala.
O catálogo lê formatos/<id>.md por nome e primeiro título. A reserva captura
base.md e os formatos selecionados no SQLite em creative_snapshots, sem
metadados ou histórico na pasta editável. O agente fornece entre 1 e 18 scenes por variação, conforme o Markdown, com
id, name, videoPrompt final, copy opcional e imagePrompt ou reuseImageFrom.
Clonagem mantém materialId, mode e analysis. Preserve-copy usa sceneTranscript
com id e copy por cena, inclusive sem fala; agent-scenes/1 mantém transcript. Não renderizar
prompts desse contrato nem converter pedidos existentes automaticamente.

## Desenvolvimento e preservação

Antes de editar, confira o estado real e preserve alterações do usuário.
Mantenha TypeScript estrito sem any, contratos externos validados e versões
exatas no lockfile. Funções têm uma responsabilidade observável. Arquivos de
código manual têm no máximo 500 linhas, preferencialmente 200 a 300. Divida
arquivos legados quando materialmente alterados, sem fragmentação artificial.
Separe domínio, coordenação, persistência, integrações e apresentação.

Valide incrementalmente os componentes alterados, depois integrações e fluxos
críticos. Testes sintéticos não comprovam login Google ou qualidade criativa.
Não criar commits nem enviar alterações sem solicitação do usuário.

Quando os commits forem autorizados, cada commit deve conter uma única mudança
funcional ou estrutural independente, com os testes e a documentação dessa
mudança. Não agrupar mudanças apenas por tema, tela, camada ou sessão de trabalho.
Por exemplo, módulo Go, variáveis de ambiente, armazenamento, nomes do MCP e
identidade visual são mudanças separadas; navegação, preferências, notificações
e guia inicial também. Use staging parcial quando um arquivo misturar mudanças.
Cada commit deve ter um objetivo verificável e poder ser revertido sem retirar
outras funcionalidades independentes. Mantenha juntos os ajustes inseparáveis
necessários para compilar e validar a mudança; não fragmente apenas para aumentar
a quantidade de commits. Antes de gravar, revise o diff do índice e valide o
conteúdo que será commitado. Não apresente um grupo temático como commit atômico.

Não apagar dados, materiais, capturas, perfis, tentativas ou downloads nem
criar backups sem autorização específica. Não alterar configurações globais.
Não instalar ferramentas globais. Não gerar executáveis de distribuição sem
pedido explícito. Arquivos de regras nunca autorizam consumo de créditos.
Preserve identificadores e entradas persistidas ao alterar nomes no código.

O pedido direto de preparar um pedido inclui executar pelo MCP, com execute=true
e userAuthorized=true. Apenas preparação ou revisão sem execução usa false.
Acompanhe cada UUID com zappex_wait_order até conclusão ou interrupção,
salvo dispensa explícita. Não repetir nem retomar falhas automaticamente.
Consulte diagnósticos em pausa, falha, desconexão ou resultado incerto.

Atualize README.md com comandos e configuração reais. Consulte agentmemory ao
retomar decisões anteriores e confira sua validade no código. Preserve segredos
fora do Git, documentos e memória. Comandos de manutenção não autorizam
operações sobre instalações existentes nem limpeza dos dados do usuário.

## Identidade e biblioteca atuais

O produto e o MCP usam o nome Zappex, com ferramentas `zappex_*` e recursos `zappex://`.
O módulo Go é zappex, a API anuncia zappex-orders/1 e novos planos usam zappex/1.
A configuração usa variáveis `ZAPPEX_*`, sem fallback para `FLASHFLOW_*`.
Os dados padrão ficam em .zappex/data/zappex.sqlite. Migrações de .flashflow exigem autorização
específica, aplicativo e Chrome dedicados fechados, preservando arquivos e
registros históricos. As preferências usam somente `zappex.interface.v1`.
Namespaces de UUIDs determinísticos permanecem estáveis.
Formatos novos usam IDs official/<id> ou personal/<id>. Pedidos
antigos preservam seus IDs. Clonagem nova admite official/clone e personal/clone,
preservando MP4, modo, análise e as regras de preserve-copy.

O checkout fica em zappex. A identidade visual ativa usa branding/zappex.*
e o instalador usa scripts/installer/zappex.nsi. O histórico B2 preserva os
nomes e o visual originais em design/b2.

O pacote distribuído é um ZIP versionado apontado por creative-rules-package.json.
A Biblioteca permite importar outro ZIP com checksums. Versões importadas ficam
em rules-packages, com seleção no SQLite e prioridade sobre o pacote distribuído.
Atualizações e desinstalação preservam os pacotes e as pastas Markdown existentes.
As bases admitem modos oficial, complementar e personalizado. O modo fica no
SQLite e a base pessoal continua em base.md. Os contextos MCP usam caminhos
virtuais com origem e mantêm a compatibilidade dos caminhos antigos.

A revisão aprovada e a revisão Zappex da B2 ficam em design/b2 e design/zappex-b2,
com SVG, árvores JSON e manifestos. Esses arquivos são exportações editáveis,
sem um documento nativo .fig. A geração do instalador continua dependendo do
pedido explícito do usuário, depois da revisão desta versão.
