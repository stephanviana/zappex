# FlashFlow

Substituto independente em `next/`, com módulo Go, workspace pnpm, lockfiles,
scripts e testes próprios. Não importar código nem artefatos de `../packages/`.
Wails 3.1.0, Go 1.27.4, React 19.3.1, TypeScript estrito, Tailwind CSS 4.3.5,
componentes shadcn/ui locais, Vite 8.4.4 e pnpm 12.15.0. Não instalar CLI global.

O backend Go possui domínio de pedidos/biblioteca, SQLite v19, materiais por hash,
HTTP/WS em loopback, pareamento P-256, compilador, fila persistente e executor
Chrome via CDP. O MCP está embutido no próprio executável do aplicativo
(`flashflow.exe --mcp`), expondo o servidor único `flashflow` e ferramentas `flashflow_*`.
Node é ferramenta de desenvolvimento/teste e não é necessário na execução distribuída.

Dados novos usam `FLASHFLOW_HOME` ou `~/.flashflow`, biblioteca em
`FLASHFLOW_LIBRARY_DIR` / `LIBRARY_DIR`, navegador em `FLASHFLOW_BROWSER_HOME`.
Preservar dados, capturas, perfis e downloads. Não migrar instalações antigas,
criar backups, gerar mídia paga ou retirar locks interrompidos automaticamente.
Login usa Chrome comum, sem CDP; conectar somente depois de fechar o login.
RPCs diretas são somente leitura. Criação/upload/envio usam a interface e
acompanhamento usa recibos de rede/RPC. Uma criação incerta impede nova criação;
um take recebido tem recibo exclusivo e nunca é repetido automaticamente.
Conclusão exige GUID, tamanho e MP4 confirmados pelo Chrome. Preservar a pausa.

Comandos em `next/` — `pnpm build:ui`, `pnpm lint`, `pnpm test`,
`pnpm test:browser`, `pnpm test:executor` e `pnpm format:check`.
`pnpm test` usa GTK 3 no Linux. Testes de navegador usam Chromium isolado e
respostas sintéticas, sem validar integração real com Google Flow.

Gerar executáveis de distribuição apenas mediante pedido explícito. Não criar
instaladores nesta etapa. Quando autorizado, `pnpm build:win` compila
`bin/flashflow.exe` com Go nativo, sem CGO.
`pnpm dev:win` abre a ponte WSL/Windows, Vite/HMR e reinício após mudanças Go.
`pnpm check:win`, `pnpm test:win:hmr` e `pnpm test:win:reload` validam uma sessão
ativa da ponte; exigem Node Windows apenas nas ferramentas de teste.
A ponte controla somente os processos que iniciou. Não alterar rede/firewall.

O cadastro reúne imagens e documentos em um seletor acumulativo, mantendo uma
única imagem principal no Flow. Quando há clonagem, um seletor exclusivo de MP4
vincula um vídeo aos grupos de clonagem do produto. Trocar o modo preserva os
materiais do rascunho. Imagens/documentos admitem 8 MB por arquivo; MP4, 64 MB.

Novas produções usam o plano flashflow/1 congelado em orders. Prompts finais
podem vir do agente sem biblioteca instalada. O pacote independente de dados
fica em ../creative-rules e a instalação opcional usa FLASHFLOW_RULES_PACKAGE.
O MCP oferece contexto, importação local e criação de produção. A aba Vídeos
mostra metadados e abre a pasta pelo ID registrado, sem carregar mídia.
Não declarar paridade total enquanto houver pendências em AUDIT.md e
docs/production-engine.md. O MCP atende exclusivamente clientes locais por
stdio, usando o próprio executável. Transporte remoto está fora do escopo e
não deve ser incluído como pendência da migração.

Revisões e repetições usam queue_input_versions e snapshots em queue_attempts.
Não regravar queue_tasks.input nem inventar snapshots de tentativas antigas.
Substituição de modelo cria novos takes, remapeia as imagens compartilhadas e
versiona despachos intactos em dispatch_model_versions. As views atuais são
projeções de leitura. Corpos originais, histórico e pausa são preservados.

A CLI --library opera offline e --seed aceita pacote externo em pasta ou ZIP
com checksums. import, restore e aplicação de split/convert arquivam rascunhos
somente com --archive-authorized. Leituras e prévias não inicializam pastas.
Perfis só mudam com worker desconectado e Chrome dedicado fechado. Não remover
locks para viabilizar a troca. pnpm dev:win --isolated testa em dados temporários.
pnpm test:production inclui três MP4s sintéticos e reinício da API.
pnpm test:win:production CAMINHO/session.json valida uma sessão isolada nova
com dois clientes MCP sintéticos, WebView2, Chrome Windows interceptado,
downloads, pausa, revogação e reinício. A aceitação nos clientes reais é separada.
FLASHFLOW_NEXT_API_PORT permite coexistir com outra instância em loopback.
Reinícios de teste usam restart.request da própria sessão; não editar fontes
compartilhadas para reiniciar uma instância de validação.
