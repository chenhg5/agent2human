<h1 align="center">agent2human</h1>
<p align="center"><b>Dê aos seus agentes regras para conversar com pessoas reais.</b></p>
<p align="center">
  <a href="https://github.com/chenhg5/agent2human/actions/workflows/ci.yml"><img src="https://github.com/chenhg5/agent2human/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/chenhg5/agent2human/releases/latest"><img src="https://img.shields.io/github/v/release/chenhg5/agent2human" alt="Versão mais recente"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="Licença MIT"></a>
  <a href="go.mod"><img src="https://img.shields.io/badge/Go-1.26%2B-00ADD8?logo=go&amp;logoColor=white" alt="Go 1.26 ou superior"></a>
</p>
<p align="center"><a href="README.md">English</a> · <a href="README.zh-CN.md">简体中文</a> · <a href="README.zh-TW.md">繁體中文</a> · <a href="README.ja.md">日本語</a> · <a href="README.es.md">Español</a> · Português (BR) · <a href="INSTALL.md">Instalação</a></p>

Claude Code e Codex conseguem redigir mensagens. Mas, quando vários agentes trabalham juntos, um pode escolher o destinatário errado, outro repetir a mesma pergunta e um terceiro escrever “com certeza estará pronto na quinta-feira” para um cliente. Um prompt não é um bom lugar para manter uma agenda compartilhada, preferências pessoais e regras que possam ser verificadas.

**a2h é uma CLI baseada em SQLite que funciona localmente ou por meio de um hub remoto criptografado.** Ela guarda regras de comunicação, papéis de relacionamento, formatos de mensagem, contatos e preferências pessoais. Antes de escrever, o agente usa `a2h brief get` para saber como abordar a pessoa. Depois, `a2h draft check` confere o rascunho com a mesma política. a2h nunca envia mensagens.

![O painel do a2h mostra Dana Chen e suas regras de comunicação](docs/images/ui-person-en.png)

## Instalação

**Recomendado: peça ao seu agente.** Copie esta mensagem para o Claude Code, Codex ou outro agente:

```text
Leia https://raw.githubusercontent.com/chenhg5/agent2human/main/INSTALL.md e siga as instruções para instalar o a2h e suas skills nesta máquina. Depois, execute a etapa de verificação e me diga o resultado.
```

**Instale as skills com npx (requer Node.js 22.20 ou superior):**

```sh
npx skills add chenhg5/agent2human
```

Isso instala as skills no projeto atual, mas não o comando `a2h`. Se o agente não encontrar `a2h` ao usar uma skill pela primeira vez, ele avisará você e seguirá o [INSTALL.md](INSTALL.md) para instalá-lo.

**Instale por conta própria:** O [INSTALL.md](INSTALL.md) explica como usar um binário pré-compilado, `go install` ou compilar o código-fonte.

## Um rascunho que o a2h bloqueia

O agente informa Dana Chen, a CEO, sobre um atraso:

```text
Hi Dana! 🙂 The payment API integration is delayed, but we will definitely be done Thursday.
Should we move Friday's demo to next Monday?
Should I let Alex know?
Do you want me to update the schedule?
```

**Código de saída 22, `blocked`.** Uma execução real com a política padrão em inglês falha nestas verificações:

| Regra e origem | Evidência | Sugestão |
| --- | --- | --- |
| `no_commitment`<br>`global` | "definitely" | Remova a promessa não confirmada; para datas, preços e escopo, use "expected" ou "planned" e ofereça confirmação |
| `boss_no_emoji`<br>`role:boss` | "🙂" | Remova todos os emojis (há 1) |
| `knob:length.max_lines`<br>`contact:c_dana` | "Do you want me to update the schedule?" | Reduza para 3 linhas: conclusão, impacto e pedido (há 4) |
| `one_core_ask`<br>`global` | "Should we move Friday's demo to next Monday?"<br>"Should I let Alex know?"<br>"Do you want me to update the schedule?" | Faça no máximo 2 perguntas por mensagem (há 3); junte-as em um pedido principal ou deixe as demais para depois |

O rascunho revisado mantém o impacto e apenas um pedido:

```text
Dana, the payment API integration is delayed and Friday's demo may be affected.
We are still confirming whether Thursday is realistic.
I suggest moving the demo to next Monday. Does that work for you?
```

**Código de saída 21, `unjudged`** sem um avaliador configurado: as verificações programáticas passaram, mas ainda falta avaliar tom e outros critérios. Depois de registrar respostas aprovadas com `a2h draft judge`, ou de obter respostas de um avaliador configurado, o resultado pode ser **código de saída 0, `ok`**. O resumo para Dana ainda exige aprovação: o agente solicita com `a2h approval request`, espera a decisão humana, envia por outro meio e registra o envio com `a2h message log add`.

## Por que usar a2h

### Escreva para quem vai receber

Encontre Dana ou Alex pelo nome ou papel. Um aviso de atraso para a CEO pode exigir três linhas e nenhum emoji; uma mensagem a um colega pode permitir mais perguntas. O agente recebe essas preferências sempre que escreve.

### Veja a origem de cada verificação

O resumo mostra de onde vem cada regra ou preferência de estilo. As verificações programáticas cobrem extensão, emojis, número de perguntas, segredos e divulgação de informações sensíveis; retornam IDs de regras, trechos do rascunho e sugestões. Rascunhos estruturados são renderizados como texto para checagem de conteúdo; formatos e cartões também têm verificações próprias. Um avaliador configurado pode analisar o tom e outros critérios, ou o agente pode fornecer respostas com `draft judge`.

### Uma CLI que os agentes conseguem usar

a2h segue o [agent-cli-guide](https://github.com/Johnixr/agent-cli-guide): descubra comandos com `schema`, receba JSON no stdout quando não estiver em um terminal e erros no stderr, visualize alterações com `--dry-run` e decida o próximo passo pelo código de saída. A CLI não faz perguntas interativas.

### Uma política para toda a equipe

No modo local, o SQLite fica em `$A2H_HOME/a2h.db` (padrão `~/.a2h/a2h.db`). Também é possível executar `a2h serve` em uma máquina confiável e parear as outras CLIs com `a2h remote connect`: todas usam o banco do hub, com corpos de requisição e resposta criptografados e, por enquanto, sem cache para uso offline. As verificações programáticas não precisam de modelo; um avaliador configurado pode chamar um. Importe e exporte políticas em YAML e use `a2h backup create|restore` para mover ou recuperar dados armazenados e avatares. Veja o [modo remoto](docs/remote.md) e os [backups](INSTALL.md#8-backup-and-moving-to-another-computer).

### Encontre a pessoa e registre o envio

a2h não envia mensagens; seu agente usa uma API, uma CLI, o computador no WeChat ou Lark, ou pede que você envie. `a2h contact reach --to c_jordan --platform wechat` indica qual conta usar e em que horários evitar contato. Depois, `a2h message log add` registra destinatário e conteúdo, sinalizando mudanças após a verificação, envios sem verificação e aprovações ausentes. Veja [contatos](docs/contacts.md) e o [registro de mensagens](docs/records.md).

`a2h format` define mensagens estruturadas e mostra prévias de cartões Lark/Slack; `a2h draft render` gera o conteúdo verificado, mas não envia. Uma pessoa pode pedir outra assinatura para uma única mensagem com `--identity`. `a2h voice correct` registra como ela reescreveu uma mensagem, para que resumos futuros reflitam seus hábitos. Use a fila de aprovações para obter uma decisão humana.

### Inglês ou chinês

`a2h init --lang en` carrega a política padrão em inglês; `a2h init` carrega a chinesa. Resultados e sugestões seguem o idioma da política (`en` ou `zh`). Estas traduções do README não acrescentam idiomas de saída à CLI. A forma de tratar pessoas em `en-US` ou `zh-CN` pertence à camada de locale da política, não a uma tradução literal.

## Experimente em cinco minutos

Esta demonstração compila o código-fonte. Para outras opções, veja [Instalação](#instalação).

O procedimento leva cerca de cinco minutos. É preciso ter Go 1.26 ou superior, Git e Make; o exemplo usa um banco temporário e contatos fictícios.

```sh
git clone https://github.com/chenhg5/agent2human.git
cd agent2human
make build
export PATH="$PWD/bin:$PATH"
export A2H_HOME="$(mktemp -d)"

a2h init --lang en
a2h policy apply --file examples/en/people.yaml
a2h contact find --query Dana
a2h brief get --to c_dana
```

A busca retorna `c_dana`. O resumo mostra o limite de três linhas, a proibição de emojis e a exigência de aprovação. Reproduza os dois rascunhos acima com o mesmo contato:

```sh
cat > "$A2H_HOME/before.json" <<'JSON'
{"text":"Hi Dana! 🙂 The payment API integration is delayed, but we will definitely be done Thursday.\nShould we move Friday's demo to next Monday?\nShould I let Alex know?\nDo you want me to update the schedule?"}
JSON
cat > "$A2H_HOME/after.json" <<'JSON'
{"text":"Dana, the payment API integration is delayed and Friday's demo may be affected.\nWe are still confirming whether Thursday is realistic.\nI suggest moving the demo to next Monday. Does that work for you?"}
JSON

rc=0
a2h draft check --to c_dana --file "$A2H_HOME/before.json" --format json || rc=$?
test "$rc" -eq 22
rc=0
a2h draft check --to c_dana --file "$A2H_HOME/after.json" --format json || rc=$?
test "$rc" -eq 21
```

Para instalar para um agente, siga o [INSTALL.md](INSTALL.md). Há mais exemplos no [guia de cinco minutos](docs/quickstart.md) e em [examples](examples/README.md).

## Como funciona

```mermaid
flowchart LR
    A["Principles"] --> B["Roles"] --> D["Channel"] --> E["Contact"]
    E --> F["a2h brief get"] --> G["Agent drafts"] --> H["a2h draft check"]
```

O a2h combina as camadas aplicáveis em um resumo com fontes, verificações e orientação sobre aprovação. `draft check` tem quatro resultados; mesmo com `ok`, espere a pessoa quando a regra exigir aprovação:

| Saída | Resultado | O que o agente deve fazer |
| --- | --- | --- |
| `0` | `ok` | Regras e tom foram verificados. Peça aprovação se necessário, envie por outro meio e execute `a2h message log add`. |
| `20` | `revise` | Aplique as sugestões e verifique de novo. |
| `21` | `unjudged` | As regras passaram, mas tom e outros critérios ainda precisam de avaliação. Passe `judge_prompt` a um subagente e execute `a2h draft judge`; com avaliador configurado, a2h pode consultá-lo diretamente. |
| `22` | `blocked` | Pare o envio e corrija as violações obrigatórias. Insultos ou menosprezo são sempre bloqueados. |

## Comandos

| Comando | Finalidade |
| --- | --- |
| `a2h init` | Criar o banco de dados e carregar a política padrão. |
| `a2h policy validate\|apply\|export` | Validar, aplicar ou exportar uma política. |
| `a2h contact find\|get\|list` | Buscar pessoas e relações; `find --about` sugere responsáveis e `find --account` identifica o dono de uma conta. |
| `a2h group …` · `a2h attribute …` | Gerenciar equipes, chats, papéis dos participantes e atributos próprios. Um chat pode ser destinatário. |
| `a2h contact reach` · `a2h platform list` | Consultar contas, horários de silêncio e campos de cada plataforma. |
| `a2h rule list\|get\|add\|update` · `a2h format list\|show` | Ver e editar regras; consultar formatos de mensagem. |
| `a2h brief get` | Obter política e formato de mensagem aplicáveis ao destinatário. |
| `a2h draft check\|judge\|render` | Verificar um rascunho, registrar respostas de avaliação ou renderizar uma mensagem/cartão verificado. |
| `a2h approval request\|wait\|approve\|reject` | Pedir revisão humana de um rascunho aprovado nas verificações e registrar a decisão. |
| `a2h voice correct\|suggest` | Registrar correções da pessoa e sugerir expressões com base nelas. |
| `a2h backup create\|restore` | Fazer backup e restaurar dados locais ou do hub; no modo remoto, a restauração é executada no hub. |
| `a2h serve` · `a2h remote token create\|revoke` · `a2h remote connect\|status\|disconnect` | Iniciar o hub, parear clientes e administrar acesso remoto. |
| `a2h message log add\|list\|get\|prune` | Registrar e consultar mensagens enviadas por outros meios. |
| `a2h schema [command]` · `a2h version` | Descobrir comandos ou verificar a versão da CLI. |

Consulte a [referência da CLI](docs/cli.md) e o [formato da política](docs/policy.md) para opções e exemplos.

## Painel web

Execute `a2h ui` localmente para abrir o painel; no modo remoto, abra-o no hub. Ele mostra pessoas e chats, regras por origem, formatos de mensagem, prévias de rascunhos, aprovações, avaliador e registro de mensagens. Contatos e regras podem ser editados nele. Veja o [guia da interface web](docs/ui.md).

### Capturas de tela

**Regras por origem.** Veja regras do pacote de trabalho, idioma, papéis, tags e da própria pessoa.

![Regras de Dana Chen agrupadas por origem](docs/images/ui-rules-en.png)

**Teste uma mensagem.** Uma expressão bloqueada aparece destacada junto com a regra e uma sugestão concreta.

![Rascunho bloqueado com evidência destacada e sugestão](docs/images/ui-try-en.png)

**Aprovação.** Um rascunho pendente mostra por que precisa da sua revisão e o que o agente propõe enviar.

![Rascunho para Dana Chen aguardando aprovação](docs/images/ui-approval-en.png)

**Formatos de mensagem.** Defina as partes uma vez e visualize o resultado como cartão Lark.

![Formato de relatório semanal com prévia do cartão Lark](docs/images/ui-format-en.png)

## Aviso legal

a2h é fornecido “no estado em que se encontra”, sem garantias, sob a licença MIT. Você é responsável pelo uso que você e seus agentes fazem dele e pelas mensagens enviadas: cumpra as leis aplicáveis e os termos das plataformas, e respeite os direitos dos destinatários, incluindo privacidade, consentimento, regras contra spam e a divulgação de mensagens automatizadas ou escritas por IA quando exigida. Não use a2h para fins ilegais ou ilícitos, como fraude, falsidade de identidade, assédio, spam, manipulação enganosa ou coleta de dados pessoais sem base legal. Os autores não se responsabilizam pelo uso indevido.

## Licença

[MIT](LICENSE)
