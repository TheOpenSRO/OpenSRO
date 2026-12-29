# La macro

Esta página solo aparece cuando la biblioteca del bot (la de oBot, un archivo aparte y opcional) está junto
al juego. La macro juega entonces con tu personaje dentro del juego: caza, recoge, bebe
pociones, mantiene los buffs y más, según diga su **perfil**. Nunca se activa sola.

## Abrirla

- El icono del reloj en la pantalla, junto al del cofre de objetos, abre y cierra la ventana Macro.
  Se aclara bajo el ratón, se oscurece al pulsarlo y brilla mientras la macro está activada.
- La entrada **Macro** de la ventana de acciones hace lo mismo.
- Escape -> Sistema -> **Macro**.

El título de la ventana es el nombre del servidor seguido de «Macro», por ejemplo «OpenSRO Macro». Cerrar
la ventana no detiene la macro.

## La ventana Macro

- **Iniciar / Parar** activa y desactiva la macro. El juego pregunta primero al servidor; un servidor que
  no permite bots se niega, y la ventana lo dice. Mientras la macro está activada, «Bot activado» sigue en
  pantalla, y puedes seguir jugando a mano.
- Página **Macro**: cuatro filas, como las de la macro original: **Poción automática**, **Habilidades automáticas**,
  **Caza automática** y **Grupo automático**. Cada una tiene un interruptor (su etiqueta dice si está
  activada o no) y un botón **Opciones**. El cambio de un interruptor se guarda en el perfil al momento y
  se aplica la próxima vez que pulses **Iniciar**.
- Página **Estado**: el estado, dónde está el archivo del perfil, qué debe hacer la macro
  (comportamientos), las cifras de la sesión y su registro, con la línea más nueva abajo. Las cifras
  son el tiempo que lleva la macro, los monstruos matados, la experiencia y el oro ganados, lo recogido,
  los objetos usados y las muertes; tras el primer minuto se añade el ritmo por hora, por ejemplo
  `(450/h)`. Se quedan después de **Parar** hasta el próximo **Iniciar**.
- Cuando la macro conoce las habilidades de tu personaje, su registro las enumera: de cada una, su
  nombre en inglés, el nivel más alto conocido y su id.
- Página **Perfil**: el texto del perfil, para escribirlo a mano (más abajo).

## La página Macro

- **Opciones** abre la ventana de ajustes en el lugar de la ventana Macro, en la pestaña de esa fila. Sus
  pestañas son **Poción automática**, **Habilidades automáticas**, **Caza automática**, **Adquisición automática**, **Volver al poblado**
  y **Grupo automático**. **Guardar** escribe todas las pestañas en el perfil y **Cancelar** descarta los cambios;
  en ambos casos vuelve la ventana Macro. Un valor incorrecto, como una palabra en lugar de un número, se indica en la pestaña correspondiente, y no se guarda nada.
- Al desactivar una fila, sus ajustes se conservan en la ventana: al encenderla de nuevo vuelven.
  Los ajustes guardados con la fila apagada se conservan igual, y se usan cuando se enciende.
- **Habilidades automáticas** contiene las habilidades de ataque, que usa la Caza automática, y los buffs.
  **Grupo automático** contiene los ajustes del grupo. Encender cualquiera de las dos sin nada elegido abre su
  pestaña: elige, pulsa **Guardar**, y se enciende.
- La página escribe de nuevo todo el archivo del perfil. Un comentario (una línea con `#`) del archivo no se conserva,
  y la página avisa cuando quita alguno.
- Mientras la página **Perfil** tenga texto sin guardar, la página Macro no cambia nada: guarda
  o descarta antes ese texto.
- Sin un perfil guardado, la página muestra los ajustes del ejemplo, y el primer cambio los guarda
  como perfil.

Pestaña **Poción automática**: pociones de HP y MP por debajo de un porcentaje; pociones de vigor por debajo de un
porcentaje de HP o de MP; Universal Pill y Purification Pill para los estados que curan; para una mascota,
pociones de HP por debajo de un porcentaje, comida por debajo de un porcentaje de hambre, y resurrección; y el
**Activador de invocación**: las mascotas que se llaman (los id de sus objetos) y si atacan y recogen.
Mientras la macro funciona con la Poción automática activada, la función Auto poción del juego (en la ventana Opción) deja de usar pociones, así nunca beben las dos a la vez. Con la Poción automática apagada, o la macro parada, la
Auto poción del juego funciona como esté configurada.

Pestaña **Habilidades automáticas**: a la izquierda, las habilidades adquiridas del personaje; **Añadir >**, **< Quitar**,
**Subir** y **Bajar** llenan la lista de ataque y la de buffs de la derecha. Se prefiere la primera habilidad
de la lista de ataque. Mientras se recarga, se usa la siguiente que esté lista. La lista de habilidades adquiridas se llena cuando el juego tiene las del personaje.
Un imbue lleva la marca **(imbue)** y puede estar en cualquiera de las dos listas: se lanza en combate, antes de los golpes, y
otra vez cuando termina, un solo imbue a la vez. Una habilidad marcada **(no aprendida)** es de otro personaje.

Pestaña **Caza automática**: los monstruos que se cazan (un nombre, varios separados por comas, o `any` para todos), los
que se cazan primero, los que se dejan en paz por nombre y por rango, **Ignorar monstruos en
combate**, y el berserker. **Ignorar monstruos en combate** está marcada al principio: la macro deja en paz
a un monstruo que ha golpeado a otro jugador, o contra el que otro jugador ha usado una habilidad en los últimos 10
segundos. Si uno golpea a tu personaje se le combate igualmente, y también a uno que tu personaje golpeó
primero. Tu grupo y tus propias mascotas no cuentan como otros jugadores. **Configurar
alcance de caza**: **Todo**, o de 30 a 100 m alrededor del punto definido por las coordenadas X e Y del minimapa. **Aquí**
escribe la X y la Y que muestra ahora el minimapa; en una mazmorra no muestra ninguna, así que escríbelas tú.
**Configurar Retorno automático**: volver al poblado tras un número de horas. **Configurar Resurrección automática**: un
Resurrection Scroll, resucitar donde cayó el personaje, y una espera.

Pestaña **Adquisición automática**: qué se deja en el suelo, los objetos con sello, y si solo recoge la mascota.
Pestaña **Volver al poblado**: el NPC, las reparaciones, qué se vende y qué se tiene en reserva. Pestaña **Grupo
automático**: de quién se aceptan invitaciones, los amigos, a quién se invita, y los ajustes del grupo.

Un bloque con una casilla en su encabezado (Adquisición automática, Volver al poblado, Activador de invocación, Configurar
Resurrección automática) se usa cuando la casilla está marcada; sin marcar, el perfil no lleva nada de él.

Cada ajuste es una de las claves del perfil de más abajo.

## Escribir el perfil a mano

El perfil es un texto dividido en secciones. Está en la página **Perfil**:

- Cada personaje tiene su propio perfil. Un personaje que no lo tiene empieza con el ejemplo, y se le
  pregunta una vez si quiere copiar el perfil que en versiones antiguas compartían todos los personajes.
- **Guardar** lo escribe (un archivo en la carpeta `bot` de la carpeta de usuario del juego, con el nombre de la cuenta
  y del personaje) y dice si la macro
  arrancará con él. Se guarda en cualquier caso, así que puedes dejarlo a medias; si el perfil contiene errores, la macro no se iniciará y mostrará el mismo mensaje de error.
- **Comprobar** dice lo mismo sin guardar.
- **Ejemplo** pone en el campo un perfil para empezar: caza cualquier cosa con el ataque
  normal, recoge y bebe pociones. Si el campo tiene otro texto, pregunta antes.
- **Descartar** vuelve a leer el perfil guardado. Si con ello se pierden cambios, pregunta antes.
- **Sin guardar**, arriba a la derecha, significa que el campo no es igual a lo guardado. El texto sigue en
  el campo cuando dejas la página o cierras la ventana, hasta que se cierra el juego.
- Un perfil guardado se aplica la próxima vez que pulses **Iniciar**. Una macro en marcha conserva el perfil con el que
  empezó.
- Sin ningún perfil guardado, el campo empieza con el ejemplo: **Guardar** y luego **Iniciar**.
- Mientras escribes en el campo, las teclas del juego no hacen nada (salvo F1-F12 e Impr Pant). Escape,
  o un clic en el mundo, devuelve las teclas al juego. Copiar, cortar, pegar, deshacer y seleccionar
  todo son Ctrl+C, Ctrl+X, Ctrl+V, Ctrl+Z y Ctrl+A.

## Cómo se lee un perfil

- Una sección empieza con su nombre entre corchetes, como `[hunt]`, y debajo van sus claves, una
  por línea: `key = value`.
- Una sección que falta está desactivada. Una línea que empieza con `#` es un comentario: pon `#` delante de una
  línea para desactivarla, quítalo para activarla.
- Los textos van entre comillas dobles, las listas entre corchetes.
- Las claves y las palabras fijas son inglesas. Los nombres de monstruos y habilidades se escriben en español,
  como los muestra el juego, o en inglés.

Un perfil pequeño:

```
[hunt]
monsters = "any"

[loot]
gold_only = false

[potions]
health_below = 60
mana_below = 30
```

## Las secciones y sus claves

**[hunt]** -- combatir monstruos (Caza automática).

- `monsters`: el nombre de un monstruo, varios separados por comas (`"Mangyang, Wolf"`), o `"any"` para todos
  (el valor inicial). A un monstruo que golpea al personaje se le combate, se llame como se llame.
- `skip = ["Wolf"]`: nombres de monstruos que se dejan en paz.
- `skip_ranks = ["giant", "unique"]`: rangos de monstruos que se dejan en paz: `"champion"`, `"unique"`,
  `"giant"`, `"titan"`, `"elite"`.
- `prefer = ["Mangyang"]`: nombres de monstruos que se combaten antes que los demás.
- `area = { x = 6452.0, y = 786.0, radius = 50.0 }`: combatir solo dentro de este círculo, y volver
  a su centro cuando está vacío. `x` e `y` son la X y la Y que muestra el minimapa; el radio
  está en las mismas unidades. (`x` y `z` en vez de `x` e `y` dan el centro en las unidades propias
  del mapa, diez por cada una del minimapa, como en los documentos de oBot.)
- `skills = [{ name = "Strike Smash" }, { id = 41, reuse_seconds = 4.0 }]`: habilidades para usar contra
  el monstruo, la preferida primero, por su nombre o por su id (el registro
  enumera las de tu personaje). Si indicas el nombre, se usa el nivel más alto de esa habilidad que haya aprendido tu personaje.
  `reuse_seconds` tiene prioridad sobre el tiempo de reutilización indicado en los archivos del juego. Sin ninguna, el ataque normal.
- `berserk = true`: entrar en berserker cuando el indicador se llena en un combate.
- `return_after_minutes = 60`: pasados estos minutos, leer un Return Scroll y no cazar más.
  Las pociones, los buffs y las mascotas continúan.

**[loot]** -- recoger lo que cae (Opciones, Adquisición automática).

- `gold_only = true`: recoger el oro y dejar todos los objetos.
- `skip = [4]`: los id de los objetos que se dejan en el suelo.
- `leave = ["potions", "other"]`: clases de objetos que se dejan en el suelo: `"equipment"` (equipo), `"potions"` (pociones),
  `"return_scrolls"`, `"other"` (otros). El oro se recoge siempre.
- `degree_at_least = 8`: dejar el equipo por debajo de este grado.
- `seals = true` (el valor inicial): un objeto con sello se recoge digan lo que digan `leave` y
  `degree_at_least`.
- `by = "pet"`: solo recoge la mascota recolectora mientras está fuera (con `fetch = true` en
  **[pets]**); el personaje recoge solo cuando ella no está. Con el valor inicial, `"both"`, recogen
  los dos.

**[potions]** -- beber y curar (Poción automática).

- `health_below = 60`, `mana_below = 30`: una poción de HP o de MP por debajo de este porcentaje.
- `vigor_health_below = 40`, `vigor_mana_below = 20`: una poción de vigor, que recupera ambos, por debajo de
  este porcentaje de HP o de MP.
- `universal_pill = true`: una Universal Pill con congelación, helada, descarga, quemadura, veneno
  o zombi.
- `purification_pill = true`: una Purification Pill contra los otros estados que quita, como
  sueño, inmovilización, lentitud, miedo y sangrado (no el aturdimiento). Después espera 20 segundos, el
  tiempo de reutilización de la píldora.
- `pet_health_below = 50`: una poción de HP para una mascota de combate, una montura o un transporte por debajo de este
  porcentaje de su HP.
- `pet_hunger_below = 30`: dar de comer a una mascota de desarrollo cuando su indicador de hambre está por debajo de este porcentaje.
- `pet_revival = true`: devolver la vida a una mascota muerta con una poción de resurrección.

**[buffs]** -- mantener los buffs del personaje (Habilidades automáticas).

- `skills = ["Castle Shield", 113]`: las habilidades cuyo buff se mantiene, por nombre o id, como en
  **[hunt]**.

**[town]** -- ir al poblado cuando faltan provisiones o se llena el inventario (Opciones, Volver al poblado).

- `stock = [{ item = 4, at_least = 5, up_to = 50 }]`: objetos que se tienen en reserva, por su id. Con menos de
  `at_least`, el personaje lee un Return Scroll y en el poblado compra hasta `up_to`. Incluye el propio
  Return Scroll en la reserva, o no habrá para el próximo viaje.
- `npc = "NPC_CH_POTION"`: el NPC al que va antes de comerciar, por la clave de su tipo. Si no
  se ve poco después de llegar, el personaje comercia donde está.
- `sell = [900, 901]`: los id de los objetos que vende en cada visita.
- `repair = true`: hacer reparar todo en cada visita.
- `max_stacks = 40`: ir también al poblado cuando el inventario tiene este número de montones.
- Después de la visita, tu personaje vuelve a la zona de caza definida en `area`.

**[revive]** -- un personaje muerto pide resucitar en su punto de retorno (Caza automática).

- `at_present_point = true`: en cambio, donde yace.
- `scroll = true`: leer antes un Resurrection Scroll, una vez por muerte, si hay uno en el inventario.
- `wait_seconds = 30`: quedarse antes estos segundos en el suelo, para que otro jugador pueda resucitarlo.

**[party]** -- grupos (Opciones, Grupo automático).

- `accept`: de quién se aceptan invitaciones: `"nobody"` (de nadie, el valor inicial), `"friends"` (de amigos) o
  `"everybody"` (de todos). Las demás se rechazan.
- `friends = ["Ann"]`: los jugadores a los que se refiere `accept = "friends"`, escritos exactamente como en el
  juego.
- `invite = ["Bob"]`: jugadores a los que se invita cuando están cerca.
- `exp_share`, `item_share`, `anyone_invites` (`true` o `false`): el tipo de grupo que forma
  el personaje.

**[pets]** -- mascotas (Opciones, Poción automática).

- `call = [9001, 9002]`: los ID de los objetos que se usan para invocar a las mascotas.
- `attack = true`: la mascota de combate ataca a cada monstruo al que el personaje acierta un golpe.
- `fetch = true`: la mascota recolectora trae lo que hay en el suelo cerca del personaje.

## Lo que no está aquí

- **[server]** y **[bridge]** son para el programa propio de oBot. El juego ya está conectado y juega con su
  propio personaje: un perfil que tenga cualquiera de las dos se rechaza.
- **[game]** no hace falta: el bot lee los archivos del juego.
