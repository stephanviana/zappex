# Versão Zappex pronta para revisão

A implementação autorizada em 28/12/2026 está preparada para avaliação do
usuário. O visual permanece baseado na B2. As alterações são versionadas em
commits separados por responsabilidade. A geração do instalador continua
dependendo de pedido explícito do usuário.

| Entrega                      | Comportamento e evidência                                                                                                                                                                                                    |
| ---------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Nome e identidade Zappex     | Interface, favicon, janela, ajuda, recursos Windows e scripts de distribuição atualizados. Master PNG e ICO multirresolução em branding. A inspeção nativa confirmou o título Zappex.                                        |
| Creative Rules independentes | ZIP com versão, checksums e nome derivado de versão/hash. Componente opcional no instalador. O comando package:rules prepara somente o ZIP quando solicitado.                                                                |
| Instalação pela Biblioteca   | Prévia e instalação de ZIP local, com validação antes da ativação. Seleção persistida no SQLite, pacotes anteriores preservados e sem download automático. Testado no navegador e WebView2.                                  |
| Coexistência dos formatos    | IDs official/<id> e personal/<id>, inclusive com nomes iguais. Personalizar e editar alteram apenas a origem pessoal. Seletores identificam a origem.                                                                        |
| Origem das personalizações   | A cópia registra no SQLite o ID oficial, a versão e o hash do pacote usado. A Biblioteca exibe essa origem, que permanece após editar a cópia ou atualizar o pacote. Nenhum arquivo de metadados é criado na pasta editável. |
| Coexistência na clonagem     | Regras official/clone e personal/clone selecionáveis com o mesmo MP4. A cópia pessoal é editável. Pedidos antigos com clone permanecem compatíveis. Modo, análise e proteção de fala são mantidos.                           |
| Regras gerais                | Modos Oficial, Complementar e Personalizado. Configuração no SQLite e texto pessoal em base.md. Controle de hash impede edições sobre contexto desatualizado.                                                                |
| Preservação dos pedidos      | IDs existentes, contratos, referências, capturas, tentativas e pausa preservados. Reserva captura as instruções exatas. Os contextos novos apresentam caminhos virtuais com origem.                                          |
| Formatos inválidos           | Documentos pessoais vazios ou com ID inválido aparecem nos avisos sem bloquear os formatos válidos. Pacotes instalados continuam sujeitos à conferência estrita.                                                             |
| Atualização da distribuição  | O ZIP oficial novo tem seu próprio nome. Pastas Markdown antigas não são sobrescritas nem entram no pacote novo. ZIP de mesmo nome não é sobrescrito. A desinstalação preserva pacotes e instruções.                         |
| Manifesto                    | Componentes obrigatórios e opcionais, versão independente do pacote e hashes. A integridade respeita a ausência do componente opcional. Um pacote anterior pode continuar sendo usado quando a atualização não o seleciona.  |
| Diagnóstico                  | Chrome, WebView2, API, agente, executor, sessão, biblioteca, pacote, disco, SQLite e arquivos instalados. Relatório compartilhável sem caminhos pessoais, códigos de pareamento ou conteúdo de tarefas.                      |
| Primeira execução            | Guia dispensável, com estado dos itens e links às telas existentes. Pode ser reaberto em Configurações. A consulta não abre Chrome nem inicia produção.                                                                      |
| Rascunhos                    | IndexedDB guarda dados e anexos. Os testes recuperaram imagem, documento e MP4 no navegador. O WebView2 recuperou imagem e dados após reiniciar o processo do aplicativo.                                                    |
| Aplicativo aberto            | O instalador e o desinstalador conferem a disponibilidade do executável com CreateFileW/OPEN_EXISTING. A chamada foi testada contra o app isolado ativo e não altera o arquivo verificado nem encerra processos.             |
| Versão e alterações          | Sobre o Zappex, em Configurações, mostra a versão do package.json e o CHANGELOG.md incluído no build.                                                                                                                        |
| Design versionado            | Baseline B2 preservada em design/b2. A revisão Zappex em design/zappex-b2 contém sete árvores JSON, onze SVG, prévias PNG e manifesto de hashes. O ícone está embutido nos SVG.                                              |

As funcionalidades de editor integrado, outras plataformas e gestão de contas
foram tratadas como contexto para o novo nome. Comparação visual entre versões,
marketplace, atualização automática pela internet, prévia de cenas, histórico de
edição dos Markdown e notificações nativas permanecem adiados, conforme a
recomendação aprovada para esta versão.

O checkout foi renomeado para zappex. Os ícones e os artefatos locais de
distribuição da identidade anterior foram removidos. O script NSIS agora se
chama scripts/installer/zappex.nsi. O histórico aprovado da B2 foi preservado.
O MCP zappex anuncia ferramentas `zappex_*` e recursos `zappex://`; chamadas `flashflow_*`
e recursos `flashflow://` permanecem aceitos como aliases. Novos registros usam
zappex e preservam entradas legadas. O módulo Go passa a ser zappex, novos planos
usam zappex/1 e a API anuncia zappex-orders/1. As variáveis canônicas são `ZAPPEX_*`,
com leitura dos aliases `FLASHFLOW_*`. Os novos caminhos usam .zappex e zappex.sqlite.
A migração de dados existentes exige autorização específica e o aplicativo
fechado. Os planos anteriores mantêm seus corpos, hashes e IDs, sem migração
do esquema SQLite. O executável distribuído
passa a se chamar zappex.exe quando o build for solicitado.

A validação incluiu build TypeScript, lint, formatação, testes Go completos,
privacidade do relatório, navegador, executor Chromium isolado e pedido do
painel com identificador personal/<id> até três MP4s sintéticos confirmados.
No Windows, dois clientes MCP sintéticos validaram execução, downloads, pausa,
revogação e reinício sem duplicações. O WebView2 validou exportação pela CLI,
importação de ZIP, diagnóstico, guia e persistência de rascunho com anexo após
reiniciar. Os testes também confirmaram a janela dentro da área útil do monitor
e o HMR sem recarregar o documento.

As verificações nativas Windows acima registram a revisão anterior à renomeação
do módulo Go e das variáveis de ambiente. A identidade técnica nova foi validada
com testes Go completos, TypeScript, lint, formatação, navegador e os três fluxos
de produção sintética no Linux. A validação de um novo executável Windows fica
para depois do build autorizado.

O NSIS fixado foi pré-processado com /SAFEPPO. Nenhum instalador ou executável de
distribuição foi gerado. Os executáveis em .cache são testes ou desenvolvimento.
A execução completa do instalador e a aceitação em Google Flow e clientes reais
permanecem etapas posteriores. Testes sintéticos não comprovam login Google nem
qualidade criativa. As sessões temporárias de validação foram encerradas.
