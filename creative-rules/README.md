# Creative Rules

Pacote de instruções independente do FlashFlow. O agente consulta base.md e
os formatos escolhidos antes de escrever os prompts finais. As regras orientam
o agente. O motor guarda e executa o plano técnico aprovado.

Instalação opcional junto ao app ou posteriormente. Disponibilize esta pasta
ao lado do executável, ou configure FLASHFLOW_RULES_PACKAGE com o caminho do
pacote. Use o comando abaixo com a pasta local escolhida para edição.

```sh
flashflow --seed CAMINHO_DA_BIBLIOTECA
```

A instalação preserva uma biblioteca já preenchida. Configure
FLASHFLOW_LIBRARY_DIR no processo do aplicativo para apontar à biblioteca
instalada. O pacote original e a biblioteca editável podem ter versões
diferentes. Atualizar o app não substitui as regras locais.

No desenvolvimento, a instalação usa este diretório do monorepo. O executável
não incorpora os textos. Nenhum instalador foi gerado nesta etapa.

O MCP flashflow_creative_context entrega os arquivos e o hash do conteúdo
ao agente. O agente pode usar flashflow_library_read e flashflow_library_save
ou trabalhar diretamente na pasta local. Pedidos antigos usam suas capturas.
Prompts finais de novas produções são armazenados integralmente no plano.

Para distribuir a biblioteca sem o aplicativo, crie um ZIP usando a CLI.
O pacote contém os textos e checksums SHA-256. Não substitui um arquivo existente.

```sh
flashflow --library package --directory CAMINHO_DO_PACOTE --file creative-rules.zip
```

O usuário pode instalar posteriormente usando esse ZIP como
FLASHFLOW_RULES_PACKAGE e executar --seed DESTINO. O mesmo processo funciona
quando o instalador opcional disponibiliza uma pasta ao lado do executável.
A IA acessa a pasta instalada diretamente ou por flashflow_creative_context.

A CLI oferece status, validate, catalog, history e capture. export cria um
arquivo JSON solicitado explicitamente. import e restore exigem o hash do
rascunho e --archive-authorized porque preservam o anterior em .rascunhos.

```sh
flashflow --library validate --directory BIBLIOTECA
flashflow --library status --directory BIBLIOTECA
flashflow --library capture --directory BIBLIOTECA --expected-hash HASH
flashflow --library export --directory BIBLIOTECA --file biblioteca.json
flashflow --library restore --directory BIBLIOTECA --revision REVISAO --expected-hash HASH --archive-authorized
```

split e convert mostram uma prévia. Só aplicam quando recebem
--archive-authorized e o hash esperado. A conversão para documento único recusa
formatos ou metadados que o layout antigo não consegue representar sem perda.
