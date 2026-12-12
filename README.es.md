<h1 align="center">agent2human</h1>
<p align="center"><b>Da a tus agentes reglas para comunicarse con personas reales.</b></p>
<p align="center">
  <a href="https://github.com/chenhg5/agent2human/actions/workflows/ci.yml"><img src="https://github.com/chenhg5/agent2human/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/chenhg5/agent2human/releases/latest"><img src="https://img.shields.io/github/v/release/chenhg5/agent2human" alt="Última versión"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="Licencia MIT"></a>
  <a href="go.mod"><img src="https://img.shields.io/badge/Go-1.26%2B-00ADD8?logo=go&amp;logoColor=white" alt="Go 1.26 o posterior"></a>
</p>
<p align="center"><a href="README.md">English</a> · <a href="README.zh-CN.md">简体中文</a> · <a href="README.zh-TW.md">繁體中文</a> · <a href="README.ja.md">日本語</a> · Español · <a href="README.pt-BR.md">Português (BR)</a> · <a href="INSTALL.md">Instalación</a></p>

Claude Code y Codex pueden redactar mensajes. Pero, si varios agentes trabajan juntos, uno puede elegir al destinatario equivocado, otro repetir una pregunta y un tercero escribir «sin duda estará listo el jueves» para un cliente. Un prompt no es buen lugar para mantener una libreta de contactos compartida, preferencias personales y reglas comprobables.

**a2h es una CLI basada en SQLite que funciona localmente o mediante un servidor remoto cifrado.** Guarda reglas de comunicación, roles, formatos de mensaje, contactos y preferencias. Antes de escribir, el agente consulta `a2h brief get` para saber cómo dirigirse a esa persona. Después, `a2h draft check` revisa el borrador con la misma política. a2h nunca envía mensajes.

![El panel de a2h muestra a Dana Chen y sus reglas de comunicación](docs/images/ui-person-en.png)

## Instalación

**Recomendado: dáselo a tu agente.** Copia este mensaje en Claude Code, Codex u otro agente:

```text
Lee https://raw.githubusercontent.com/chenhg5/agent2human/main/INSTALL.md y sigue las instrucciones para instalar a2h y sus skills en este equipo. Después, ejecuta el paso de verificación y dime el resultado.
```

**Instala los skills con npx (requiere Node.js 22.20 o posterior):**

```sh
npx skills add chenhg5/agent2human
```

Esto instala los skills en el proyecto actual, pero no el comando `a2h`. Si el agente no encuentra `a2h` al usar un skill por primera vez, te avisará y seguirá [INSTALL.md](INSTALL.md) para instalarlo.

**Instálalo tú:** [INSTALL.md](INSTALL.md) explica cómo usar un binario precompilado, `go install` o compilar desde el código fuente.

## Un borrador que a2h bloquea

El agente informa a Dana Chen, la directora general, de un retraso:

```text
Hi Dana! 🙂 The payment API integration is delayed, but we will definitely be done Thursday.
Should we move Friday's demo to next Monday?
Should I let Alex know?
Do you want me to update the schedule?
```

**Código de salida 22, `blocked`.** Con la política predeterminada en inglés, estas comprobaciones fallan en una ejecución real:

| Regla y origen | Evidencia | Sugerencia |
| --- | --- | --- |
| `no_commitment`<br>`global` | "definitely" | Quitar la promesa no confirmada; para fechas, precios y alcance, usar "expected" o "planned" y ofrecerse a confirmarlos |
| `boss_no_emoji`<br>`role:boss` | "🙂" | Quitar todos los emoji (ahora hay 1) |
| `knob:length.max_lines`<br>`contact:c_dana` | "Do you want me to update the schedule?" | Reducir a 3 líneas: conclusión, impacto y petición (ahora hay 4) |
| `one_core_ask`<br>`global` | "Should we move Friday's demo to next Monday?"<br>"Should I let Alex know?"<br>"Do you want me to update the schedule?" | Hacer como máximo 2 preguntas por mensaje (ahora hay 3); unirlas en una petición principal o dejar las otras para después |

Una versión corregida conserva el impacto y una sola petición:

```text
Dana, the payment API integration is delayed and Friday's demo may be affected.
We are still confirming whether Thursday is realistic.
I suggest moving the demo to next Monday. Does that work for you?
```

**Código de salida 21, `unjudged`** sin un evaluador configurado: las comprobaciones programáticas pasan, pero aún falta revisar el tono y otros criterios. Tras registrar respuestas aprobatorias con `a2h draft judge`, o si responde un evaluador configurado, puede pasar a **código de salida 0, `ok`**. El informe para Dana sigue exigiendo aprobación: el agente debe solicitarla con `a2h approval request`, esperar la decisión de una persona, enviar el mensaje por sus propios medios y registrarlo con `a2h message log add`.

## Por qué usar a2h

### Escribe para quien recibe el mensaje

Busca a Dana o Alex por nombre o rol. Un informe de retraso para la directora general puede exigir tres líneas y ningún emoji; una nota a un colega puede permitir más preguntas. El agente obtiene esas preferencias cada vez que escribe.

### Conoce el origen de cada comprobación

El informe muestra de dónde procede cada regla o ajuste de estilo. Las comprobaciones programáticas cubren longitud, emoji, número de preguntas, secretos y divulgación de información sensible; devuelven identificadores de reglas, fragmentos del borrador y sugerencias. Los borradores estructurados se representan como texto para revisar su contenido; los formatos y las tarjetas tienen comprobaciones adicionales. Un evaluador configurado puede revisar el tono y otros criterios, o el agente puede aportar las respuestas mediante `draft judge`.

### Una CLI que los agentes pueden utilizar

a2h sigue la [agent-cli-guide](https://github.com/Johnixr/agent-cli-guide): `schema` descubre comandos, stdout entrega JSON cuando no es una terminal, stderr comunica errores, `--dry-run` muestra los cambios antes de escribir y los códigos de salida permiten decidir el siguiente paso. La CLI no pide respuestas interactivas.

### Una política compartida para el equipo

En modo local, SQLite usa `$A2H_HOME/a2h.db` (por defecto `~/.a2h/a2h.db`). También puedes ejecutar `a2h serve` en una máquina de confianza y emparejar otras CLI con `a2h remote connect`: todas usan la base de datos del servidor, con cuerpos de solicitud y respuesta cifrados y, por ahora, sin caché para trabajar sin conexión. Las comprobaciones programáticas no necesitan un modelo; un evaluador configurado sí puede llamarlo. Puedes importar y exportar políticas YAML, y mover o recuperar los datos almacenados y avatares con `a2h backup create|restore`. Consulta el [modo remoto](docs/remote.md) y las [copias de seguridad](INSTALL.md#8-backup-and-moving-to-another-computer).

### Encuentra a la persona y registra el envío

a2h no envía mensajes: tu agente usa una API, una CLI, el control del escritorio en WeChat o Lark, o te pide que lo hagas. `a2h contact reach --to c_jordan --platform wechat` indica qué cuenta usar y cuándo no molestar. Después, `a2h message log add` registra el destinatario y el contenido, y señala cambios posteriores a la revisión, envíos sin revisar y aprobaciones ausentes. Consulta [contactos](docs/contacts.md) y el [registro de mensajes](docs/records.md).

`a2h format` define mensajes estructurados y permite previsualizar tarjetas de Lark/Slack; `a2h draft render` genera el contenido revisado, pero no lo envía. Una persona puede pedir que un solo mensaje lleve otra firma con `--identity`. `a2h voice correct` registra cómo reescribe sus mensajes para que futuros informes reflejen sus hábitos. Usa la cola de aprobaciones para obtener una decisión humana.

### Inglés o chino

`a2h init --lang en` carga la política predeterminada en inglés y `a2h init`, la de chino. Los resultados y las sugerencias siguen el idioma de la política (`en` o `zh`). Estas traducciones del README no añaden idiomas de salida a la CLI. El trato entre personas de `en-US` o `zh-CN` también pertenece a la capa de configuración regional, no a una traducción literal.

## Pruébalo en cinco minutos

Esta demostración compila desde el código fuente. Para otras opciones, consulta [Instalación](#instalación).

Estos pasos tardan unos cinco minutos. Necesitas Go 1.26 o posterior, Git y Make; se usan una base de datos temporal y contactos ficticios.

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

La búsqueda devuelve `c_dana`. El informe muestra el límite de tres líneas, la prohibición de emoji y la aprobación requerida. Prueba los dos borradores anteriores con el mismo contacto:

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

Para instalar a2h para un agente, consulta [INSTALL.md](INSTALL.md). Encontrarás más casos en la [guía de cinco minutos](docs/quickstart.md) y los [ejemplos](examples/README.md).

## Cómo funciona

```mermaid
flowchart LR
    A["Principles"] --> B["Roles"] --> D["Channel"] --> E["Contact"]
    E --> F["a2h brief get"] --> G["Agent drafts"] --> H["a2h draft check"]
```

El sistema combina las capas aplicables en un informe con fuentes, comprobaciones e indicaciones de aprobación. `draft check` puede devolver cuatro resultados; incluso con `ok`, hay que esperar a la persona si la puerta de aprobación lo exige:

| Salida | Resultado | Qué debe hacer el agente |
| --- | --- | --- |
| `0` | `ok` | Las reglas y el tono están revisados. Obtener aprobación si hace falta, enviar por otro medio y ejecutar `a2h message log add`. |
| `20` | `revise` | Aplicar las sugerencias y volver a comprobar. |
| `21` | `unjudged` | Las reglas pasan, pero aún falta evaluar el tono y otros criterios. Dar `judge_prompt` a un subagente y ejecutar `a2h draft judge`; si hay un evaluador configurado, a2h puede consultarlo directamente. |
| `22` | `blocked` | Detener el envío y corregir las infracciones obligatorias. Los insultos y las descalificaciones siempre se bloquean. |

## Comandos

| Comando | Función |
| --- | --- |
| `a2h init` | Crear la base de datos y cargar la política predeterminada. |
| `a2h policy validate\|apply\|export` | Validar, aplicar o exportar una política. |
| `a2h contact find\|get\|list` | Buscar personas y relaciones; `find --about` propone responsables y `find --account` identifica a quién pertenece una cuenta. |
| `a2h group …` · `a2h attribute …` | Gestionar equipos, chats, roles de sus miembros y atributos propios. Un chat puede ser destinatario. |
| `a2h contact reach` · `a2h platform list` | Consultar cuentas, horarios de silencio y campos disponibles por plataforma. |
| `a2h rule list\|get\|add\|update` · `a2h format list\|show` | Consultar y editar reglas; ver formatos de mensaje. |
| `a2h brief get` | Obtener la política y el formato aplicables a un destinatario. |
| `a2h draft check\|judge\|render` | Revisar un borrador, registrar respuestas de evaluación o generar un mensaje o tarjeta revisados. |
| `a2h approval request\|wait\|approve\|reject` | Pedir a una persona que revise un borrador aprobado por las comprobaciones y registrar su decisión. |
| `a2h voice correct\|suggest` | Registrar correcciones de la persona y sugerir expresiones basadas en ellas. |
| `a2h backup create\|restore` | Hacer y recuperar copias de datos locales o del servidor; en modo remoto, la restauración se ejecuta en el servidor. |
| `a2h serve` · `a2h remote token create\|revoke` · `a2h remote connect\|status\|disconnect` | Iniciar el servidor, emparejar clientes y gestionar acceso remoto. |
| `a2h message log add\|list\|get\|prune` | Registrar y consultar mensajes enviados por otros medios. |
| `a2h schema [command]` · `a2h version` | Descubrir comandos o comprobar la versión de la CLI. |

Consulta la [referencia de la CLI](docs/cli.md) y el [formato de las políticas](docs/policy.md) para ver opciones y ejemplos.

## Panel web

Ejecuta `a2h ui` para abrirlo localmente; en modo remoto, ábrelo en el servidor. Muestra personas y chats, reglas agrupadas por origen, formatos, vista previa de borradores, aprobaciones, evaluador y registro de mensajes. Allí también puedes editar personas y reglas. Consulta la [guía del panel](docs/ui.md).

### Capturas de pantalla

**Reglas por origen.** Muestra el paquete de trabajo, idioma, roles, etiquetas y reglas de la persona.

![Reglas de Dana Chen agrupadas por origen](docs/images/ui-rules-en.png)

**Prueba un mensaje.** Destaca una expresión bloqueada junto con la regla y una sugerencia concreta.

![Borrador bloqueado con evidencia destacada y sugerencia](docs/images/ui-try-en.png)

**Aprobación.** El borrador pendiente muestra por qué requiere revisión y qué propone enviar el agente.

![Borrador de Dana Chen pendiente de aprobación](docs/images/ui-approval-en.png)

**Formatos de mensaje.** Define secciones una vez y previsualiza el resultado como tarjeta de Lark.

![Formato de informe semanal con vista previa de tarjeta de Lark](docs/images/ui-format-en.png)

## Aviso legal

a2h se ofrece «tal cual», sin garantías, bajo la licencia MIT. Eres responsable de cómo lo usáis tú y tus agentes y de los mensajes enviados: cumple las leyes aplicables y las condiciones de cada plataforma, y respeta los derechos de los destinatarios, incluida su privacidad, su consentimiento, las normas contra el spam y la obligación de informar cuando un mensaje esté automatizado o escrito con IA, si así se exige. No uses a2h con fines ilegales o ilícitos, como fraude, suplantación, acoso, spam, manipulación engañosa o recopilación de datos personales sin una base legal. Los autores no responden por usos indebidos.

## Licencia

[MIT](LICENSE)
