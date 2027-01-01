# Jugar con el cliente

Una guía breve de lo que el cliente hace hoy. Si algo de aquí no
funciona, es un error que vale la pena comunicar (mira **Herramientas de depuración**, o escribe
`/copy` en el chat: el informe completo queda en el portapapeles).

## Moverse

- **Haz clic** en el suelo para ir allí. Mantener el botón pulsado no hace nada más, como en el original: vuelve a hacer clic para cambiar de destino.
- **Flechas**: Con la flecha arriba, tu personaje corre en la dirección en la que mira. Las flechas izquierda y derecha lo hacen girar. W, A y S no sirven para moverte: son las teclas del original para cambiar de mascota, las acciones y las habilidades.
- **Arrastra** con el botón derecho del ratón para girar la cámara (no en la vista Tercera
  persona, que se queda detrás de ti); la **rueda del ratón** acerca y aleja.
- ¿Atascado en el escenario? Escribe `/unstuck` para volver a la entrada de la zona.

## La cámara

Tres vistas (las de la ventana de opciones del original):

- **Movimiento libre**: la cámara te sigue; tú la giras arrastrando.
- **Tercera persona**: la cámara gira con tu personaje.
- **Vista inclinada**: una inclinación fija hacia abajo; la giras a izquierda y derecha.

La rueda aleja la cámara hasta el límite del original. Para alejarla cuanto quieras, marca
**Zoom de cámara sin límite** en Escape -> Sistema -> **Opción** -> **Ajustes extra**.

**F9** pasa a la vista siguiente (libre, tercera persona, inclinada, y otra vez
libre), como el F9 del original. `/cam free` y `/cam orbit` la cambian desde el
chat.

## Las teclas

Son las teclas del juego original. Puedes cambiar la mayoría: Escape ->
Sistema -> **Opción** -> **Configuración de entrada**.

| Tecla | Qué hace |
|---|---|
| C | Personaje |
| I | Inventario (con el equipamiento al lado) |
| S | Habilidades |
| A | Acciones (gestos, sentarse) |
| P | Grupo |
| Q | Misiones |
| U | Clan |
| M | Mapa del mundo |
| T | Auto poción |
| E | Compatibilidad de grupo |
| Y | Alquimia |
| L | Academia |
| F | Red de quioscos |
| H | Ayuda (esta ventana) |
| Tab | Berserker, cuando las cinco esferas están llenas |
| N | Sentarse / levantarse |
| G | Recoge el objeto más cercano del suelo (hasta 50 unidades de distancia; caminas hasta él) |
| **Mantener V** | Oculta a otros jugadores, monstruos y mascotas para que veas a los NPC |
| **Mantener Z** | Muestra los nombres de los objetos del suelo cercanos (hasta 300 unidades de distancia) |
| X | Usa el espacio «m» de la barra rápida (como el botón central del ratón) |
| R | Responde al último susurro (abre la línea de chat con `$<name> `, la línea de susurro del juego) |
| 1 ... 9, 0 | Usa los espacios de la barra rápida en la página actual |
| F1 ... F4 | Páginas 1 a 4 de la barra rápida |
| Espacio + 1 ... 0 | Usa los espacios 41 a 50: los diez del espacio rápido adicional |
| Alt + 1 ... 0 | Usa los espacios de la barra extra en su página actual (propio de este cliente; mira **Las barras rápidas extra**) |
| F9 | Siguiente vista de cámara |
| F10 | Item Mall |
| Mayús + F10 | Oculta o muestra la interfaz |
| Impr Pant | Guarda una captura: un `.jpg` en la carpeta `screenshots`, junto a la carpeta `logs` que abre `/log` (la línea de chat dice la ruta completa) |
| Intro | Abre la línea de chat |
| Escape | Cierra la ventana que está en primer plano o abre el menú Sistema (Opción, Ayuda, Reiniciar, Salir) |
| Insert | La ventana de tu mascota |
| Inicio | Subir a tu montura o bajar |
| Re Pág | Guarda tu mascota |
| Supr / Fin | Tu mascota te sigue / ataca a tu objetivo |
| Av Pág | Tu mascota de ataque lucha por su cuenta, o solo cuando se lo ordenas |
| W | Pasa a tu siguiente mascota o montura |
| Ctrl+1 / Ctrl+2 ... 8 | Te selecciona a ti / a un miembro del grupo |

El nombre de un objeto se ve mientras el ratón está encima o mientras mantienes **Z**; el resto del tiempo
está oculto, como en el original.

Mientras la línea de chat (u otro campo de texto) está abierta, las teclas de letras y
números escriben en ella; las teclas F e Impr Pant siguen funcionando.

Como en el original, Ctrl, Mayús y Alt no cambian una tecla: Ctrl+S abre
las habilidades igual que S. Las excepciones son Ctrl+1 a 8 (seleccionar), Mayús+F10 (oculta la
interfaz; púlsalo otra vez para recuperarla) y Alt+1 a 0 (la barra rápida
extra, propia de este cliente); Alt+Tab, Alt+F4 y Alt+Espacio quedan para tu
sistema.

Haz clic en un NPC para hablar, comprar o usar el depósito. Si un NPC o una puerta de teletransporte está demasiado
lejos, primero caminas hasta allí, como en el original: el anillo muestra adónde
vas, y la ventana de conversación se abre al llegar. **Haz clic una vez en un monstruo
para seleccionarlo y otra vez para atacarlo** (un doble clic, o Ctrl+clic, ataca
enseguida). Como en el original, tu personaje se pone a su alcance y sigue
golpeando al ritmo del arma hasta que muere, y vuelve a acercarse si el
monstruo se sale del alcance. Alejarte detiene el ataque. Una habilidad cuerpo a cuerpo vuelve
a los ataques normales cuando termina su animación; los proyectiles de báculo, vara y arpa
no.

## Las habilidades y la barra rápida

Abre **Habilidades** (S). Una habilidad que puedes aprender muestra un **+** bajo su icono; aprenderla
cuesta los SP indicados y exige tu dominio en el nivel indicado. Como en el
original, algunas habilidades necesitan antes otra (la ayuda bajo el ratón dice cuál y en qué
nivel), y cada nivel necesita el anterior.

**Haz clic en una habilidad aprendida para cogerla y luego en un espacio** de la barra inferior
para ponerla ahí. Como en el original, el icono va pegado al cursor entre
los dos clics. Un clic derecho en una habilidad de la ventana la lanza. Las teclas de números
**1..9 y 0** activan los diez espacios de la página actual, y también el **clic derecho** en un
espacio; un clic izquierdo coge el icono del espacio (haz clic en otro espacio para intercambiar los
dos, o en cualquier sitio fuera de la barra para quitarlo). Las flechas junto a los espacios pasan
entre cuatro páginas, también con un icono en el cursor, para ponerlo en otra
página. Una habilidad necesita un **objetivo**: haz clic primero en un monstruo y luego
lánzala.

## Las barras rápidas extra

**El espacio rápido adicional** es del original: una barra de diez espacios
más, siempre en pantalla (al principio a la derecha, bajo el minimapa). Sus espacios
son los números 41 a 50, se usan con **Espacio + 1 ... 0** o con un clic derecho, y se
llenan como los de la barra inferior: haz clic en una habilidad o un objeto y luego en un espacio; haz clic en un
espacio para coger su icono. Con el ratón sobre una habilidad, su ayuda sale junto al espacio.
En su cabecera hay cuatro botones:

- la flecha larga pliega la barra hasta la cabecera y la vuelve a abrir;
- la flecha derecha la pone en fila, la flecha hacia abajo la coloca en columna;
- la cruz de cuatro flechas abre su ventana **Opción**: *Transparente* (ves el
  mundo a través de la barra), *Bloquear espacios* (un clic ya no coge ningún icono;
  aún puedes dejar uno), *Bloquear la barra de herramientas* (la barra ya no se puede
  arrastrar) y *Dos líneas* (dos filas o columnas de cinco en vez de una de
  diez). **Aplicar** aplica y deja la ventana abierta, **Confirmar** aplica y la
  cierra, y el botón de cierre la cierra sin aplicar.

Arrastra la barra por su cabecera para moverla.

**Las barras extra son propias de este cliente.** Junto a la barra del original hay
otra del mismo tipo, con páginas: las flechas de su pie (o de su extremo derecho)
pasan las páginas, llamadas F5, F6, ... ; cada página tiene diez espacios propios.
**Alt + 1 ... 0** usa la página actual de la primera barra extra. Su ventana de opciones
tiene una fila más, **Barras** y **Páginas**: elige cuántas barras extra quieres ver (1
a 4) y cuántas páginas tiene cada una (1 a 5), y luego Aplicar o Confirmar. Las
opciones de todas las barras y el lugar donde quedó cada una se
recuerdan entre sesiones, en la sección `[ext_quick_slot]` de
`settings.cfg` (el juego original olvida el lugar al cerrarse). Lo que
contienen los espacios se guarda con el resto de tu barra rápida, para cada personaje.

## Mover objetos

Todos los iconos se mueven como en el original: **haz clic una vez y se pega al
cursor; haz clic otra vez donde deba ir**. Un clic derecho lo suelta sin
mover nada.

- En el inventario: haz clic en un objeto y luego en otro espacio (para intercambiar o apilar). Para llegar a
  otra página, haz clic en su pestaña con el objeto en el cursor y luego en el espacio.
- Equipo puesto: haz clic en él sobre el personaje y luego en el inventario. Como en el original, va
  al primer espacio libre, sea cual sea el espacio en que hagas clic. Un objeto del inventario
  que sueltas sobre el personaje se equipa, y lo que llevabas ocupa el espacio
  de donde vino.
- En una tienda: haz clic en un objeto del inventario y luego en la ventana de la tienda para venderlo; haz clic en un
  artículo de la tienda y luego en tu inventario para comprarlo.
- En el depósito: haz clic en un objeto del inventario y luego en el depósito para guardarlo; haz clic en un
  objeto guardado y luego en tu inventario para sacarlo.

## Mascotas

Llama a una mascota o a una montura con su objeto de invocación (clic derecho en el inventario). Una
**mascota de desarrollo** lucha a tu lado y necesita su propia comida; una **mascota recolectora** recoge lo
que cae. La ventana de la mascota (Insert) muestra su estado, su inventario y sus ajustes. En la
ventana de acciones (A), la **Acción encantadora** hace que tu mascota actual haga una gracia (W cambia entre
tus mascotas).

## Chat y comandos

La línea de chat acepta mensajes y comandos con barra. `/help` abre esta ayuda y
enumera los comandos. En **Herramientas de depuración** está la lista completa de comandos de prueba (en inglés).

El primer carácter de una línea decide quién la oye, como en el juego original:

| Escribes | Lo recibe |
|---|---|
| `hola` | todos los que están cerca |
| `$Name hola` | un susurro a Name (también sirve `/w Name hola`); **R** escribe `$<último que susurró> ` |
| `#hola` | tu grupo |
| `@hola` | tu clan |
| `%hola` | tu unión |
| `&hola` | tu academia |

Para copiar del chat, arrastra sobre el texto con el botón izquierdo pulsado y luego pulsa **Ctrl+C** o
haz clic derecho en el texto marcado. Un clic derecho en texto sin marcar copia el mensaje entero. En la
línea de chat puedes marcar, copiar, cortar y pegar igual (**Ctrl+C**, **Ctrl+X**, **Ctrl+V**).
Un doble clic marca una palabra. Los mensajes del sistema y el texto de la ventana de intercambio
se copian igual.

Los comandos de chat del original también funcionan:

| Escribes | Qué hace |
|---|---|
| `/party Name`, `/trade Name` | invita a tu grupo a un jugador cercano, o le propone comerciar |
| `/kick Name`, `/leave` | expulsa a un miembro de tu grupo; sale del grupo |
| `/friend Name`, `/join Name` | pide a un jugador ser tu amigo, o que entre en tu clan |
| `/ban Name`, `/unban Name` | oculta el chat de un jugador, y lo vuelve a mostrar |
| `/mute Name`, `/unmute Name` | rechaza los susurros de un jugador, y los vuelve a aceptar |
| `/stall` | abre tu quiosco |
| `/r` | responde al último susurro |
| `/Return`, `/Reverse Return`, `/Resurrection` | usa ese pergamino del premium que tienes activo |
| `/attack`, `/follow`, `/charm` | tu mascota ataca a tu objetivo, te sigue, hace una gracia |
| `/offensive`, `/defensive` | tu mascota lucha por su cuenta, o solo cuando se lo ordenas |
| `/board`, `/dismount`, `/unsummon` | sube a tu montura o baja de ella; guarda tu mascota |

Las palabras del juego en español también sirven, por ejemplo `/grupo Name`, `/comerciar Name`
y `/amigo Name`.

Lo que dice la gente cercana aparece también sobre su cabeza durante diez segundos.

Las pestañas de la parte superior del chat (Todos, #Grupo, @Clan, %Unión y
&Academia) filtran lo que ves: Todos lo muestra todo; la pestaña de un grupo muestra
sus líneas, más los susurros y los avisos. Elegir una pestaña también pone su signo
en una línea de chat vacía. Retrocede con las flechas, el control deslizante o la rueda
del ratón.

**Susurros**: haz clic en una línea del chat o en un nombre de la lista de susurros (el primer botón
encima del chat) para escribir a ese jugador. El botón a la izquierda de la línea de chat muestra
los comandos de chat y escribe el nombre del jugador seleccionado.

El botón de filtro de la ventana de mensajes del sistema elige qué mensajes muestra.

**Los globales** llegan a todos los jugadores: clic derecho en un objeto *Global chatting* de tu
inventario, escribe el mensaje en la ventana «Chatear con todos» y pulsa **Usar** (o
Intro). Cada mensaje gasta un objeto.

**Intro** abre la línea de chat (Intro a secas; no con Mayús, Ctrl o Alt),
e Intro envía lo que escribiste, tal como lo escribiste. La línea de chat sigue activa después de enviar un mensaje, así puedes escribir el siguiente. **Intro en una línea vacía** o
**Escape** la cierra (con el menú de la barra abierto, el primer Escape cierra la línea
y el siguiente el menú). Un clic izquierdo en el mundo, en una ventana o en
la barra inferior también la cierra, incluida una ventana dibujada sobre el chat; un clic en la propia ventana
de chat, o en la parte de la línea que tapa la barra inferior, la deja
abierta. Mientras la línea está abierta, las teclas de letras y números escriben en ella en vez
de abrir ventanas o lanzar habilidades.

## Sonido

El sonido está activado. En cada ciudad y zona se reproduce su propia música desde `Music.pk2`, junto con el viento, los pájaros y otros sonidos ambientales de `Data.pk2`; las pantallas de entrada, selección
y creación de personaje tocan el tema del título. Al cambiar de zona,
la música anterior se apaga en unos dos segundos y medio y empieza la
nueva; las zonas que comparten un tema lo siguen tocando. La pantalla de carga es silenciosa.

La interfaz hace los sonidos del original, y solo donde el original los hace:
un silbido cuando la ventana de personaje, inventario, habilidades, acciones, grupo o academia
se abre o se cierra con su tecla (también al pasar de una a otra), y lo mismo para
el mapa del mundo (M), la compatibilidad de grupo (E), la auto poción (T), la ventana de alquimia
(Y), el menú Sistema (Escape), una tienda o un depósito abiertos desde un NPC y el
botón de cierre de una ventana. Las ventanas de misiones (Q) y de clan (U), la conversación
con un NPC y los botones normales no suenan, como en el original. También oyes
la subida de nivel, beber una poción, mover o ponerte un objeto (según el tipo: espada, túnica,
anillo...), la caída de oro y elixires, las reparaciones y un pitido de error cuando se rechaza
la entrada. Los pasos y los sonidos de combate se suman a ellos.

**Opciones:** Escape -> Sistema -> **Opción** abre la ventana de opciones del original.
Se abre en la pestaña Video; haz clic en **Audio** para ver tres controles: música,
efectos y ambiente, de 0 a 100, cada uno con una casilla de silencio al lado. Los cambios
se oyen al instante. **Confirmar** guarda y cierra, **Aplicar** guarda, **Valor predeterminado**
pone los tres en 50 y desactiva el silencio en los tres canales, y **Cancelar**, el botón de cierre o
Escape recuperan lo que estaba guardado. Los volúmenes iniciales son los del original:
**música 30, efectos 50, ambiente 50** (0 es -20 dB, 100 es el máximo). Se
guardan en la sección `[audio]` de `settings.cfg` (junto al registro). La
pestaña Configuración del juego oculta nombres, rechaza peticiones y muestra barras de estado. Escribe `/uiscale <0.5 to 3>` en el chat
para cambiar el tamaño de la interfaz (1 es el del original) y `/names <0 to 400>` para
la distancia a la que se ve un nombre; ambos se recuerdan.

**Noche y sombras (filas de video propias de este cliente):** **Oscuridad nocturna**
decide lo oscura que es la noche: *Original* (el valor inicial) la dibuja tal como la fija la
iluminación de cada zona (en muchas, casi tan clara como el día); *Tenue* y
*Oscura* bajan la luz del mundo tras la puesta de sol. **Sombras según el sol**
(activada al principio) gira las sombras con el sol durante el día: largas al amanecer
y al atardecer, cortas a mediodía, débiles bajo la luna; se nota con **Detalles de
Sombra** en *Detalle*. Desactivada, conserva la única dirección de sombra del original. Sin `Music.pk2` en tu carpeta `pk2`
el mundo es silencioso y el registro lo dice.

## Programas de bot (bot bridge)

TrueSRO permite que un programa de bot funcione junto al cliente y juegue con tu personaje a través de él. Está desactivado
mientras tú no lo actives.

- **Activarlo:** Escape -> Sistema -> **Opción** -> **Ajustes extra** -> marca **Permitir programa
  bot (bot bridge)** -> Aplicar o Confirmar. Desmárcalo para desactivarlo; cualquier programa conectado se desconecta al instante.
- **Qué hace:** el cliente escucha solo en este PC (`127.0.0.1`, puerto 15795) a un único programa
  de bot. El programa debe leer un archivo de clave que el cliente escribe en tu carpeta de usuario
  (`bot_bridge.token`), así ninguna página web ni otro PC puede usarlo. No des ese archivo a
  nadie; si lo borras, el cliente escribe uno nuevo.
- **El servidor lo sabe.** Cuando un programa se conecta, el cliente dice al servidor que un bot juega
  con este personaje. Un servidor cuyo operador no permite bots lo rechaza, y el programa no
  entra.
- **Tú lo ves.** Mientras un programa está conectado, las palabras **Bot conectado** siguen en pantalla. Puedes
  seguir jugando a mano al mismo tiempo.
- El puerto se puede cambiar en `settings.cfg`, en la carpeta de usuario (`[bot]`, `bridge_port`). Para
  quienes escriben programas de bot: `docs/protocol/bot_bridge.md` (en inglés).

## Informes y el panel de desarrollo

- **`/copy`** en el chat pone un informe completo en el portapapeles: versión, posición,
  entidades, carga y rendimiento.
- **Para cerrar sesión**, elige **Reiniciar** en el menú Sistema (Escape), como en el original.
- **Mayús+F3**: el panel de depuración (versión, posición, entidades, carga,
  rendimiento, viaje entre zonas), solo en una versión de desarrollo: iniciada desde el código fuente, o
  con `TRUESRO_DEV=1` o con `tools=true` bajo
  `[dev]` en `settings.cfg`. En la versión de los jugadores, Mayús+F3 es F3. (El cuadro de
  zona y el cierre de sesión de Mayús+F1 y las pestañas de depuración de Mayús+F2 eran del primer
  prototipo; las ventanas del original los sustituyeron.)

Tu sesión escribe un registro en `user://logs/truesro.log`; escribe `/log` para ver
dónde está exactamente, o para abrir la carpeta en el escritorio.
