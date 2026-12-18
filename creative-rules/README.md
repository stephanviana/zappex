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
