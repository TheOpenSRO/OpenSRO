# Mit dem Client spielen

Eine kurze Anleitung zu dem, was der Client heute kann. Wenn etwas davon nicht
funktioniert, ist das ein Fehler, den du melden solltest (siehe **Debug-Werkzeuge**, oder gib
`/copy` im Chat ein: der ganze Bericht liegt dann in der Zwischenablage).

## Bewegen

- **Klicke** auf den Boden, um dorthin zu gehen. Gedrückt halten bewirkt nichts weiter, wie im Original: klicke erneut, um das Ziel zu ändern.
- **Pfeiltasten**: Mit der Pfeiltaste nach oben läufst du in Blickrichtung deines Charakters, Links und Rechts drehen ihn. W, A und S
  bewegen dich nicht: es sind die Tasten des Originals für Haustierwechsel, Aktionen und Fähigkeiten.
- **Ziehe** mit der rechten Maustaste, um die Kamera zu drehen (nicht in der Ansicht Dritte
  Person, die hinter dir bleibt); das **Mausrad** zoomt.
- Steckst du fest? Gib `/unstuck` ein, um zum Eingang des Gebiets zurückzukehren.

## Die Kamera

Drei Ansichten (wie im Optionsfenster des Originals):

- **Freie Bewegung**: die Kamera folgt dir; du drehst sie durch Ziehen.
- **Dritte Person**: die Kamera dreht sich mit deinem Charakter.
- **Schräge Ansicht**: eine feste Neigung nach unten; du drehst sie nach links und rechts.

Das Rad zoomt bis zur Grenze des Originals. Um beliebig weit herauszuzoomen, setze den Haken bei
**Kamera-Zoom ohne Grenze** unter Escape -> System -> **Option** -> **Extras**.

**F9** wechselt zur nächsten Ansicht (frei, dritte Person, schräg, dann wieder
frei), wie F9 im Original. `/cam free` und `/cam orbit` wechseln sie im
Chat.

## Die Tasten

Das sind die Tasten des Originals. Die meisten kannst du ändern: Escape ->
System -> **Option** -> **Tastenfunktion**.

| Taste | Wirkung |
|---|---|
| C | Charakter |
| I | Inventar (mit der Ausrüstung daneben) |
| S | Fähigkeiten |
| A | Aktionen (Gesten, Hinsetzen) |
| P | Gruppe |
| Q | Quests |
| U | Gilde |
| M | Weltkarte |
| T | AutoTrank |
| E | Gruppenabgleich |
| Y | Alchemie |
| L | Akademie |
| F | Standnetzwerk |
| H | Hilfe (dieses Fenster) |
| Tab | Berserker, wenn die fünf Kugeln voll sind |
| N | Hinsetzen / Aufstehen |
| G | Hebt den nächsten Gegenstand vom Boden auf (bis zu 50 Einheiten entfernt; du gehst hin) |
| **V halten** | Blendet andere Spieler, Monster und Haustiere aus, damit du die NPCs siehst |
| **Z halten** | Zeigt die Namen der Gegenstände am Boden in der Nähe (bis zu 300 Einheiten entfernt) |
| X | Benutzt den Platz „m“ der Schnellablage (wie die mittlere Maustaste) |
| R | Beantwortet das letzte Flüstern (öffnet die Chatzeile mit `$<name> `, der Flüsterzeile des Spiels) |
| 1 ... 9, 0 | Benutzt die Plätze der Schnellablage auf der aktuellen Seite |
| F1 ... F4 | Seite 1 bis 4 der Schnellablage |
| Leertaste + 1 ... 0 | Benutzt die Plätze 41 bis 50: die zehn der zusätzlichen Schnellablage |
| Alt + 1 ... 0 | Benutzt die Plätze der Extraleiste auf ihrer aktuellen Seite (nur in diesem Client; siehe **Die zusätzlichen Schnellablagen**) |
| F9 | Nächste Kameraansicht |
| F10 | Item Mall |
| Umschalt + F10 | Blendet die Oberfläche aus oder ein |
| Druck | Speichert ein Bildschirmfoto: eine `.jpg` im Ordner `screenshots` neben dem Ordner `logs`, den `/log` öffnet (die Chatzeile nennt den ganzen Pfad) |
| Eingabe | Öffnet die Chatzeile |
| Escape | Schließt das oberste Fenster oder öffnet das Systemmenü (Option, Hilfe, Neu starten, Beenden) |
| Einfg | Fenster deines Haustiers |
| Pos1 | Auf dein Reittier steigen oder absteigen |
| Bild auf | Schickt dein Haustier weg |
| Entf / Ende | Dein Haustier folgt dir / greift dein Ziel an |
| Bild ab | Dein Angriffstier kämpft von selbst oder nur auf Befehl |
| W | Wechselt zum nächsten Haustier oder Reittier |
| Strg+1 / Strg+2 ... 8 | Wählt dich selbst / ein Gruppenmitglied |

Der Name eines Gegenstands erscheint, solange die Maus darauf steht oder du **Z** hältst; sonst ist
er verborgen, wie im Original.

Solange die Chatzeile (oder ein anderes Textfeld) offen ist, schreiben die Buchstaben- und
Zifferntasten hinein; die F-Tasten und Druck funktionieren weiter.

Wie im Original ändern Strg, Umschalt und Alt eine Taste nicht: Strg+S öffnet
die Fähigkeiten wie S. Ausnahmen sind Strg+1 bis 8 (auswählen), Umschalt+F10 (blendet die
Oberfläche aus; noch einmal drücken holt sie zurück) und Alt+1 bis 0 (die Extraleiste,
nur in diesem Client); Alt+Tab, Alt+F4 und Alt+Leertaste bleiben deinem
System überlassen.

Klicke einen NPC an, um zu reden, zu kaufen oder das Lager zu benutzen. Zu einem NPC oder einem
Teleporttor, das zu weit weg ist, gehst du zuerst hin, wie im Original: der Ring zeigt, wohin du
gehst, und das Gesprächsfenster öffnet sich bei der Ankunft. **Klicke ein Monster einmal an,
um es auszuwählen, und noch einmal, um es anzugreifen** (ein Doppelklick oder Strg+Klick greift
sofort an). Wie im Original geht dein Charakter in Reichweite und schlägt im Takt der Waffe
weiter, bis es tot ist, und geht wieder heran, wenn das Monster außer Reichweite
gerät. Weggehen beendet den Angriff. Eine Nahkampffähigkeit geht nach ihrer Animation wieder in
normale Angriffe über; die Geschosse von Stab, Zauberstab und Harfe tun das
nicht.

## Fähigkeiten und die Schnellablage

Öffne **Fähigkeiten** (S). Eine Fähigkeit, die du lernen kannst, zeigt ein **+** unter ihrem Symbol; das Lernen
kostet die gezeigten SP, und deine Meisterschaft muss das gezeigte Level haben. Wie im
Original brauchen manche Fähigkeiten zuerst eine andere (der Hinweis unter der Maus sagt, welche und
welches Level), und jedes Level braucht das vorige.

**Klicke eine gelernte Fähigkeit an, um sie aufzunehmen, dann einen Platz** der unteren Leiste,
um sie dort abzulegen. Wie im Original hängt das Symbol dazwischen am
Mauszeiger. Mit einem Rechtsklick auf eine Fähigkeit im Fenster setzt du sie ein. Die Zifferntasten
**1..9 und 0** aktivieren die zehn Plätze der aktuellen Seite, ebenso ein **Rechtsklick** auf einen
Platz; ein Linksklick nimmt das Symbol des Platzes auf (klicke einen anderen Platz an, um die
beiden zu tauschen, oder irgendwo neben die Leiste, um es zu entfernen). Die Pfeile neben den Plätzen blättern
durch vier Seiten, auch mit einem Symbol am Mauszeiger, um es auf eine andere Seite zu
legen. Eine Fähigkeit braucht ein **Ziel**: klicke zuerst ein Monster an und wirke sie
dann.

## Die zusätzlichen Schnellablagen

**Die zusätzliche Schnellablage** stammt aus dem Original: eine Leiste mit zehn weiteren
Plätzen, immer auf dem Bildschirm (anfangs rechts, unter der Minikarte). Ihre Plätze
sind die Nummern 41 bis 50, benutzt mit **Leertaste + 1 ... 0** oder einem Rechtsklick und
gefüllt wie die untere Leiste: klicke eine Fähigkeit oder einen Gegenstand an, dann einen Platz; klicke einen
Platz an, um sein Symbol aufzunehmen. Steht die Maus auf einer Fähigkeit, erscheint ihr Hinweis neben dem Platz.
In der Kopfzeile sind vier Knöpfe:

- der lange Pfeil klappt die Leiste bis auf die Kopfzeile ein und wieder aus;
- der Pfeil nach rechts legt sie waagerecht, der Pfeil nach unten senkrecht;
- das Kreuz mit vier Pfeilen öffnet ihr Fenster **Option**: *Durchsichtig* (du siehst die
  Welt durch die Leiste), *Ablagen sperren* (ein Klick nimmt kein Symbol mehr auf;
  ablegen kannst du weiterhin), *Symbolleiste sperren* (die Leiste lässt sich nicht mehr
  verschieben) und *Zwei Zeilen* (zwei Reihen oder Spalten mit fünf statt einer mit
  zehn). **Übernehmen** übernimmt und lässt das Fenster offen, **Bestätigen** übernimmt und
  schließt es, der Schließen-Knopf schließt es ohne Änderung.

Ziehe die Leiste an ihrer Kopfzeile, um sie zu verschieben.

**Die Extraleisten gibt es nur in diesem Client.** Neben der Leiste des Originals gibt es
eine weitere derselben Art, mit Seiten: die Pfeile an ihrem Fuß (oder rechten Ende)
blättern durch die Seiten F5, F6, ... ; jede Seite hat zehn eigene Plätze.
**Alt + 1 ... 0** benutzt die aktuelle Seite der ersten Extraleiste. Ihr Optionsfenster
hat eine Zeile mehr, **Leisten** und **Seiten**: stelle ein, wie viele Extraleisten du sehen willst (1
bis 4) und wie viele Seiten jede hat (1 bis 5), dann Übernehmen oder Bestätigen. Die
Einstellungen aller Leisten und ihr Platz auf dem Bildschirm bleiben
erhalten, im Abschnitt `[ext_quick_slot]` der Datei
`settings.cfg` (das Originalspiel vergisst den Platz beim Beenden). Was auf den
Plätzen liegt, wird mit dem Rest deiner Schnellablage für jeden Charakter gespeichert.

## Gegenstände bewegen

Jedes Symbol bewegt sich wie im Original: **klicke es einmal an, und es hängt am
Mauszeiger; klicke dann dorthin, wo es hin soll**. Ein Rechtsklick lässt es los, ohne
etwas zu bewegen.

- Im Inventar: klicke einen Gegenstand an, dann einen anderen Platz (tauschen oder stapeln). Für eine
  andere Seite klicke mit dem Gegenstand am Mauszeiger auf ihren Reiter, dann auf den Platz.
- Getragene Ausrüstung: klicke sie am Charakter an, dann das Inventar. Wie im Original kommt
  sie auf den ersten freien Platz, egal welchen du anklickst. Ein Gegenstand aus dem Inventar,
  den du auf den Charakter klickst, wird angelegt, und was du getragen hast, kommt auf dessen
  Platz.
- Im Laden: klicke einen Gegenstand im Inventar an, dann das Ladenfenster, um ihn zu verkaufen; klicke eine
  Ware an, dann dein Inventar, um sie zu kaufen.
- Im Lager: klicke einen Gegenstand im Inventar an, dann das Lager, um ihn einzulagern; klicke einen
  gelagerten Gegenstand an, dann dein Inventar, um ihn herauszuholen.

## Haustiere

Rufe ein Haustier oder Reittier mit seinem Gegenstand (Rechtsklick im Inventar). Ein
**Wachstums-Haustier** kämpft an deiner Seite und braucht sein eigenes Futter; ein **Sammeltier** hebt auf,
was fallen gelassen wird. Das Fenster des Haustiers (Einfg) zeigt seinen Zustand, sein Inventar und seine Einstellungen. Im
Aktionsfenster (A) lässt die **Schmeichelaktion** dein aktuelles Haustier ein Kunststück machen (W wechselt zwischen
deinen Haustieren).

## Chat und Befehle

Die Chatzeile nimmt Nachrichten und Befehle mit Schrägstrich. `/help` öffnet diese Hilfe und
nennt die Befehle. Alle Testbefehle stehen unter **Debug-Werkzeuge** (auf Englisch).

Das erste Zeichen einer Zeile bestimmt, wer sie hört, wie im Originalspiel:

| Du schreibst | Geht an |
|---|---|
| `hallo` | alle in deiner Nähe |
| `$Name hallo` | Flüstern an Name (auch `/w Name hallo`); **R** trägt `$<letzter Flüsterer> ` ein |
| `#hallo` | deine Gruppe |
| `@hallo` | deine Gilde |
| `%hallo` | deine Allianz |
| `&hallo` | deine Akademie |

Um aus dem Chat zu kopieren, ziehe mit gedrückter linker Maustaste über den Text und drücke dann
**Strg+C** oder klicke mit rechts auf die Markierung. Ein Rechtsklick auf nicht markierten Text kopiert die
ganze Nachricht. In der Chatzeile geht Markieren, Kopieren, Ausschneiden und Einfügen genauso (**Strg+C**, **Strg+X**, **Strg+V**).
Ein Doppelklick markiert ein Wort. Die Systemmeldungen und der Text im Handelsfenster lassen sich
ebenso kopieren.

Die Chatbefehle des Originals funktionieren auch:

| Du schreibst | Wirkung |
|---|---|
| `/party Name`, `/trade Name` | lädt einen Spieler in deiner Nähe in deine Gruppe ein oder bittet ihn um einen Handel |
| `/kick Name`, `/leave` | wirft ein Mitglied aus deiner Gruppe; verlässt sie |
| `/friend Name`, `/join Name` | bittet einen Spieler um Freundschaft oder lädt ihn in deine Gilde ein |
| `/ban Name`, `/unban Name` | blendet den Chat eines Spielers aus und wieder ein |
| `/mute Name`, `/unmute Name` | lehnt das Flüstern eines Spielers ab und nimmt es wieder an |
| `/stall` | öffnet deinen Stand |
| `/r` | beantwortet das letzte Flüstern |
| `/Return`, `/Reverse Return`, `/Resurrection` | benutzt diese Schriftrolle deines laufenden Premiums |
| `/attack`, `/follow`, `/charm` | dein Haustier greift dein Ziel an, folgt dir, macht ein Kunststück |
| `/offensive`, `/defensive` | dein Haustier kämpft von selbst oder nur auf Befehl |
| `/board`, `/dismount`, `/unsummon` | steigt auf dein Reittier oder ab; schickt dein Haustier weg |

Die deutschen Wörter des Spiels gehen ebenso, zum Beispiel `/Gruppe Name`, `/Handeln Name`,
`/Freund Name`, `/Angreifen` und `/Folgen`.

Was Leute in deiner Nähe sagen, steht zehn Sekunden lang auch über ihren Köpfen.

Die Reiter oben im Chatfenster (Alle, #Gruppe, @Gilde, %Allianz und
&Akademie) filtern, was du siehst: Alle zeigt alles, der Reiter einer Gruppe zeigt
ihre Zeilen, dazu Flüstern und Nachrichten. Ein Reiter setzt auch sein Zeichen
in eine leere Chatzeile. Blättere mit den Pfeilen, dem Schieber oder dem Mausrad
zurück.

**Flüstern**: klicke eine Zeile im Chat oder einen Namen in der Flüsterliste an (der erste Knopf
über dem Chat), um diesem Spieler zu schreiben. Der Knopf links neben der Chatzeile zeigt
die Chatbefehle und trägt den Namen des ausgewählten Spielers ein.

Der Filterknopf am Fenster der Systemmeldungen bestimmt, welche Meldungen es zeigt.

**Globale Nachrichten** gehen an alle Spieler: Rechtsklick auf einen Gegenstand *Global chatting* im
Inventar, die Nachricht in das Fenster „Mit allen chatten“ schreiben und **Verwenden** (oder
Eingabe) drücken. Jede Nachricht verbraucht einen Gegenstand.

**Eingabe** öffnet die Chatzeile (nur die Taste allein, ohne Umschalt, Strg oder Alt),
und Eingabe schickt genau das ab, was du geschrieben hast. Nach dem Senden bleibt die Chatzeile aktiv, damit du gleich weiterschreiben kannst. **Eingabe in einer leeren Zeile** oder
**Escape** schließt sie (ist das Menü der Leiste offen, schließt das erste Escape die Zeile
und das nächste das Menü). Ein Linksklick auf die Welt, auf ein Fenster oder auf
die untere Leiste schließt sie ebenfalls, auch auf ein Fenster über dem Chat; ein Klick in das Chatfenster
selbst oder auf den Teil der Zeile über der unteren Leiste lässt sie
offen. Solange die Zeile offen ist, schreiben die Buchstaben- und Zifferntasten hinein, statt
Fenster zu öffnen oder Fähigkeiten zu wirken.

## Ton

Der Ton ist an. Jede Stadt und jedes Gebiet spielt seine eigene Musik aus deiner `Music.pk2` und
Wind, Vögel und andere Umgebungsgeräusche aus `Data.pk2`; Anmeldung, Charakterauswahl
und Charaktererstellung spielen das Titelthema. Wechselst du das Gebiet,
blendet die alte Musik in etwa zweieinhalb Sekunden aus, und die neue
beginnt; Gebiete mit demselben Stück spielen es weiter. Der Ladebildschirm ist still.

Die Oberfläche macht die Geräusche des Originals, und nur dort, wo das Original es tut:
ein Rauschen, wenn sich die Fenster Charakter, Inventar, Fähigkeiten, Aktionen, Gruppe oder Akademie
mit ihrer Taste öffnen oder schließen (auch beim Wechsel zwischen ihnen), ebenso bei
der Weltkarte (M), dem Gruppenabgleich (E), dem AutoTrank (T), dem Alchemiefenster
(Y), dem Systemmenü (Escape), einem Laden oder Lager bei einem NPC und dem
Schließen-Knopf eines Fensters. Die Fenster Quest (Q) und Gilde (U), das Öffnen des NPC-Gesprächs
und gewöhnliche Knöpfe sind still, wie im Original. Du hörst auch
den Levelaufstieg, das Trinken eines Tranks, das Bewegen oder Anlegen eines Gegenstands (je nach Art: Schwert, Robe,
Ring ...), das Geräusch von Gold und Elixieren, die zu Boden fallen, Reparaturen und einen Fehlerton, wenn die Anmeldung
abgelehnt wird. Dazu kommen Schritte und Kampfgeräusche.

**Optionen:** Escape -> System -> **Option** öffnet das Optionsfenster des Originals.
Es öffnet sich auf dem Reiter Video; klicke **Audio** für drei Regler an: Musik,
Effekte und Umgebung, 0 bis 100, jeder mit einem Feld zum Stummschalten daneben. Änderungen
hörst du sofort. **Bestätigen** speichert und schließt, **Übernehmen** speichert, **Standard**
setzt alle drei auf 50 und hebt das Stummschalten auf, und **Abbrechen**, der Schließen-Knopf oder
Escape stellen das Gespeicherte wieder her. Die Anfangswerte sind die des Originals:
**Musik 30, Effekte 50, Umgebung 50** (0 ist -20 dB, 100 ist voll). Sie stehen
im Abschnitt `[audio]` der Datei `settings.cfg` (neben dem Protokoll). Der Reiter
Einstellung blendet Namen aus, lehnt Anfragen ab und zeigt Zustandsbalken. Gib `/uiscale <0.5 to 3>` im Chat ein,
um die Größe der Oberfläche zu ändern (1 ist die des Originals), und `/names <0 to 400>`
für die Entfernung, bis zu der ein Name erscheint; beides wird gespeichert.

**Nacht und Schatten (eigene Videozeilen dieses Clients):** **Dunkelheit der Nacht**
bestimmt, wie dunkel die Nacht wird: *Original* (Standard) zeichnet sie genau so, wie die
Beleuchtung des Gebiets sie vorgibt (in vielen Gebieten fast taghell), *Gedämpft* und
*Dunkel* senken das Licht der Welt nach Sonnenuntergang. **Schatten folgen der Sonne**
(anfangs an) dreht die Schatten im Lauf des Tages mit der Sonne: lang morgens
und abends, kurz mittags, schwach vom Mond in der Nacht; man sieht es, wenn **Schattendetails**
auf *Detail* steht. Ist die Option ausgeschaltet, bleibt die Schattenrichtung wie im Original fest. Ohne `Music.pk2` in deinem Ordner `pk2`
ist die Welt still, und das Protokoll sagt es.

## Bot-Programme (Bot Bridge)

TrueSRO erlaubt einem Bot-Programm, neben dem Client zu laufen und deinen Charakter darüber zu spielen. Das ist aus,
solange du es nicht einschaltest.

- **Einschalten:** Escape -> System -> **Option** -> **Extras** -> Haken bei **Bot-Programm
  zulassen (Bot Bridge)** -> Übernehmen oder Bestätigen. Ohne Haken ist es aus; ein
  verbundenes Programm wird sofort getrennt.
- **Was es tut:** der Client wartet nur auf diesem PC (`127.0.0.1`, Port 15795) auf ein einziges
  Bot-Programm. Das Programm muss eine Schlüsseldatei lesen, die der Client in deinen Benutzerordner schreibt
  (`bot_bridge.token`), damit keine Webseite und kein anderer PC es benutzen kann. Gib diese Datei
  niemandem; löschst du sie, schreibt der Client eine neue.
- **Der Server erfährt es.** Verbindet sich ein Programm, sagt der Client dem Server, dass ein Bot
  diesen Charakter spielt. Ein Server, dessen Betreiber keine Bots erlaubt, lehnt ab, und das Programm
  wird nicht hereingelassen.
- **Du siehst es.** Solange ein Programm verbunden ist, stehen die Worte **Bot verbunden** auf dem Bildschirm. Du
  kannst gleichzeitig weiter selbst spielen.
- Der Port lässt sich in `settings.cfg` im Benutzerordner ändern (`[bot]`, `bridge_port`). Für
  Leute, die Bot-Programme schreiben: `docs/protocol/bot_bridge.md` (auf Englisch).

## Berichte und das Entwicklerfenster

- **`/copy`** im Chat legt einen vollständigen Bericht in die Zwischenablage: Version, Position,
  Objekte, Ladezeiten und Leistung.
- **Abmelden** ist **Neu starten** im Systemmenü (Escape), wie im Original.
- **Umschalt+F3**: das Debug-Fenster (Version, Position, Objekte, Laden,
  Leistung, Reisen zwischen Gebieten), nur in einer Entwicklerversion: aus dem Quelltext gestartet oder
  mit `TRUESRO_DEV=1` oder `tools=true` unter
  `[dev]` in `settings.cfg`. In der Version für Spieler ist Umschalt+F3 einfach F3. (Das
  Gebietsfeld und Abmelden auf Umschalt+F1 und die Debug-Reiter auf Umschalt+F2 gehörten zum ersten Prototyp;
  die Fenster des Originals haben sie ersetzt.)

Deine Sitzung schreibt ein Protokoll nach `user://logs/truesro.log`; gib `/log` ein, um zu sehen,
wo genau das ist, oder um den Ordner auf dem Desktop zu öffnen.
