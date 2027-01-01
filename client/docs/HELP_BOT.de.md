# Das Makro

Diese Seite erscheint nur, wenn die Bibliothek des Bots (oBot, eine separate, optionale Datei) neben
dem Spiel liegt. Das Makro spielt dann deinen Charakter im Spiel für dich: es jagt, hebt auf, trinkt
Tränke, hält Buffs aufrecht und mehr, wie sein **Profil** es sagt. Es ist nie von selbst an.

## Öffnen

- Das Uhrsymbol auf dem Bildschirm, neben dem der Gegenstandstruhe, öffnet und schließt das Makro-Fenster.
  Es wird unter der Maus heller, beim Drücken dunkler und leuchtet, solange das Makro an ist.
- Der Eintrag **Makro** im Aktionsfenster tut dasselbe.
- Escape -> System -> **Makro**.

Der Titel des Fensters ist der Name des Servers mit „Macro“ dahinter, etwa „TrueSRO Macro“. Das Fenster
zu schließen hält das Makro nicht an.

## Das Makro-Fenster

- **Start / Stopp** schaltet das Makro ein und aus. Das Spiel fragt zuerst den Server; ein Server, der
  keine Bots erlaubt, lehnt ab, und das Fenster sagt es. Solange das Makro an ist, steht „Bot an“ auf dem
  Bildschirm, und du kannst weiter selbst spielen.
- Seite **Makro**: vier Zeilen wie beim Makro des Originals: **Auto-Trank**, **Auto-Fähigkeiten**,
  **Auto-Jagd** und **Auto-Gruppe**. Jede hat einen Schalter (die Beschriftung daneben zeigt an, ob die Funktion ein- oder ausgeschaltet ist) und einen Knopf **Optionen**. Eine Änderung am Schalter wird sofort im Profil gespeichert und
  gilt ab dem nächsten **Start**.
- Seite **Status**: der Zustand, wo die Profildatei liegt, was das Makro tun soll
  (Verhalten), die Statistiken der aktuellen Sitzung und sein Protokoll, die neueste Zeile unten. Die Zahlen
  sind die Laufzeit, die getöteten Monster, Erfahrung und Gold, das Aufgehobene,
  die benutzten Gegenstände und die Tode; nach der ersten Minute folgt der Wert je Stunde, etwa
  `(450/h)`. Sie bleiben nach **Stopp** bis zum nächsten **Start** stehen.
- Sobald das Makro die Fähigkeiten deines Charakters kennt, nennt sein Protokoll sie: jeweils den
  englischen Namen, das höchste bekannte Level und die ID.
- Seite **Profil**: der Text des Profils, zum Schreiben von Hand (siehe unten).

## Die Seite Makro

- **Optionen** öffnet das Einstellungsfenster anstelle des Makro-Fensters, auf dem Reiter dieser Zeile. Seine
  Reiter sind **Auto-Trank**, **Auto-Fähigkeiten**, **Auto-Jagd**, **Auto-Pickup**, **In die Stadt zurückkehren**
  und **Auto-Gruppe**. **Speichern** schreibt alle Reiter ins Profil, **Abbrechen** verwirft die Änderungen;
  danach kommt das Makro-Fenster zurück. Ein falscher Wert, etwa ein Wort statt einer Zahl, wird auf
  seinem Reiter genannt, und nichts wird gespeichert.
- Wenn du eine Zeile ausschaltest, bleiben ihre Einstellungen im Fenster erhalten: beim Einschalten sind sie wieder da.
  Einstellungen, die du bei ausgeschalteter Zeile speicherst, bleiben ebenso erhalten und gelten, sobald sie an ist.
- **Auto-Fähigkeiten** enthält die Angriffsfähigkeiten, die Auto-Jagd benutzt, und die Buffs.
  **Auto-Gruppe** enthält die Einstellungen der Gruppe. Schaltest du eine der beiden ein, ohne etwas gewählt zu haben, öffnet sich ihr
  Reiter: wähle aus, dann **Speichern**, und sie geht an.
- Die Seite schreibt die ganze Profildatei neu. Ein Kommentar (eine Zeile mit `#`) in der Datei bleibt nicht erhalten,
  und die Seite sagt es, wenn einer wegfällt.
- Solange die Seite **Profil** ungespeicherten Text enthält, ändert die Seite Makro nichts: speichere
  oder verwirf den Text zuerst.
- Ist noch kein Profil gespeichert, zeigt die Seite die Einstellungen des Beispiels, und die erste Änderung speichert
  sie als Profil.

Reiter **Auto-Trank**: HP- und MP-Tränke unter einem Prozentwert; Vigor-Tränke unter einem
Prozentwert der HP oder der MP; Universal Pill und Purification Pill gegen die Zustände, die sie heilen; für ein Haustier
HP-Tränke unter einem Prozentwert, Futter unter einem Hungerwert und die Wiederbelebung; und der
**Auslöser zum Herbeirufen**: welche Haustiere gerufen werden (die IDs ihrer Gegenstände) und ob sie angreifen und aufheben.
Läuft das Makro mit Auto-Trank, trinkt der AutoTrank des Spiels (im Fenster Option)
nichts, damit nie beide zugleich trinken. Ist Auto-Trank aus oder das Makro angehalten, arbeitet der
AutoTrank des Spiels wie eingestellt.

Reiter **Auto-Fähigkeiten**: links die erlernten Fähigkeiten des Charakters; **Dazu >**, **< Weg**,
**Auf** und **Ab** füllen rechts die Angriffsliste und die Buffliste. Die erste Fähigkeit der Angriffsliste
wird bevorzugt. Während ihrer Abklingzeit wird die nächste verfügbare Fähigkeit eingesetzt. Die Liste links füllt sich, sobald das Spiel die Fähigkeiten des Charakters hat.
Ein Imbue ist mit **(imbue)** markiert und darf in beiden Listen stehen: es wird im Kampf vor den Schlägen gewirkt und
erneut, wenn es endet, immer nur eines. Eine Fähigkeit mit **(nicht erlernt)** gehört einem anderen Charakter.

Reiter **Auto-Jagd**: die Monster, die gejagt werden (ein Name, mehrere mit Komma getrennt, oder `any` für alle),
die zuerst gejagten, die nach Name oder Rang ignorierten, **Umkämpfte Monster
ignorieren** und Berserker. **Umkämpfte Monster ignorieren** ist anfangs an: das Makro lässt
ein Monster in Ruhe, das einen anderen Spieler geschlagen hat oder auf das ein anderer Spieler in den letzten 10
Sekunden eine Fähigkeit benutzt hat. Schlägt eines deinen Charakter, wird es trotzdem bekämpft, ebenso eines, das dein Charakter zuerst
getroffen hat. Deine Gruppe und deine eigenen Haustiere zählen nicht als andere Spieler. **Jagdweite
konfigurieren**: **Alle** oder ein Radius von 30 bis 100 m um die angegebenen X- und Y-Koordinaten, wie die Minikarte sie zeigt. **Hier**
trägt das X und Y ein, das die Minikarte gerade zeigt; in einem Kerker zeigt sie keines, gib es dort von Hand ein.
**Auto-Rückkehr konfigurieren**: nach einer Anzahl Stunden in die Stadt. **Auto-Auferstehung konfigurieren**: eine
Resurrection Scroll, das Auferstehen am Todesort und eine Wartezeit.

Reiter **Auto-Pickup**: was liegen bleibt, Siegel-Gegenstände und ob nur das Haustier aufhebt.
Reiter **In die Stadt zurückkehren**: der NPC, die Reparatur, was verkauft und was auf Vorrat gehalten wird. Reiter **Auto-Gruppe**:
wessen Einladungen angenommen werden, die Freunde, wen das Makro einlädt und die Einstellungen der Gruppe.

Eine Gruppe von Einstellungen mit einem Kästchen in der Überschrift (Auto-Pickup, In die Stadt zurückkehren, Auslöser zum Herbeirufen,
Auto-Auferstehung konfigurieren) gilt, wenn das Kästchen einen Haken hat; ohne Haken steht nichts davon im Profil.

Jede Einstellung ist einer der Schlüssel des Profils weiter unten.

## Das Profil von Hand schreiben

Das Profil ist ein Text aus Abschnitten. Er steht auf der Seite **Profil**:

- Jeder Charakter hat sein eigenes Profil. Ein Charakter ohne Profil beginnt mit dem Beispiel und wird
  einmal gefragt, ob er das Profil übernehmen soll, das sich in älteren Versionen alle Charaktere teilten.
- **Speichern** schreibt es (in eine Datei im Ordner `bot` des Benutzerordners des Spiels, benannt nach Konto
  und Charakter) und sagt, ob das Makro
  damit starten wird. Gespeichert wird in jedem Fall, du kannst also mittendrin aufhören; ein falsches Profil
  verhindert den Start des Makros und zeigt dieselbe Fehlermeldung an.
- **Prüfen** sagt dasselbe, ohne zu speichern.
- **Beispiel** setzt ein Profil für den Anfang in das Feld: es jagt alles mit dem normalen
  Angriff, hebt auf und trinkt Tränke. Steht anderer Text im Feld, fragt es vorher.
- **Verwerfen** liest das gespeicherte Profil neu. Gehen dabei Änderungen verloren, fragt es vorher.
- **Nicht gespeichert** oben rechts heißt, dass das Feld vom Gespeicherten abweicht. Der Text bleibt
  im Feld, auch wenn du die Seite verlässt oder das Fenster schließt, bis das Spiel beendet wird.
- Ein gespeichertes Profil gilt ab dem nächsten **Start**. Ein laufendes Makro behält das Profil, mit dem es
  gestartet ist.
- Ohne gespeichertes Profil steht im Feld das Beispiel: **Speichern**, dann **Start**.
- Solange du im Feld schreibst, tun die Tasten des Spiels nichts (außer F1-F12 und Druck). Escape
  oder ein Klick auf die Welt gibt dem Spiel die Tasten zurück. Kopieren, Ausschneiden, Einfügen, Rückgängig und Alles
  auswählen sind Ctrl+C, Ctrl+X, Ctrl+V, Ctrl+Z und Ctrl+A (Strg).

## Wie ein Profil zu lesen ist

- Ein Abschnitt beginnt mit seinem Namen in eckigen Klammern, etwa `[hunt]`, darunter stehen seine Schlüssel, einer
  je Zeile: `key = value`.
- Ein Abschnitt, der fehlt, ist aus. Eine Zeile mit `#` am Anfang ist ein Kommentar: setze `#` vor eine
  Zeile, um sie auszuschalten, und nimm es weg, um sie einzuschalten.
- Texte stehen in doppelten Anführungszeichen, Listen in eckigen Klammern.
- Die Schlüssel und festen Wörter sind englisch. Namen von Monstern und Fähigkeiten schreibst du auf Deutsch,
  wie das Spiel sie zeigt, oder auf Englisch.

Ein kleines Profil:

```
[hunt]
monsters = "any"

[loot]
gold_only = false

[potions]
health_below = 60
mana_below = 30
```

## Die Abschnitte und ihre Schlüssel

**[hunt]** -- Monster bekämpfen (Auto-Jagd).

- `monsters`: der Name eines Monsters, mehrere mit Komma getrennt (`"Mangyang, Wolf"`), oder `"any"` für alle
  (der Standard). Ein Monster, das den Charakter schlägt, wird bekämpft, egal wie es heißt.
- `skip = ["Wolf"]`: Namen von Monstern, die in Ruhe gelassen werden.
- `skip_ranks = ["giant", "unique"]`: Ränge von Monstern, die in Ruhe gelassen werden: `"champion"`, `"unique"`,
  `"giant"`, `"titan"`, `"elite"`.
- `prefer = ["Mangyang"]`: Namen von Monstern, die vor den anderen bekämpft werden.
- `area = { x = 6452.0, y = 786.0, radius = 50.0 }`: nur in diesem Kreis kämpfen und zu seiner Mitte
  zurückgehen, wenn er leer ist. `x` und `y` sind das X und Y der Minikarte; der Radius
  hat dieselbe Einheit. (`x` und `z` statt `x` und `y` geben die Mitte in den Einheiten der
  Karte an, zehn auf eine der Minikarte, wie in den Dokumenten von oBot.)
- `skills = [{ name = "Strike Smash" }, { id = 41, reuse_seconds = 4.0 }]`: Fähigkeiten gegen
  das Monster, die bevorzugte zuerst, mit ihrem Namen oder ihrer ID (das Protokoll
  nennt die deines Charakters). Gibst du den Namen an, wird die höchste erlernte Stufe der Fähigkeit verwendet.
  `reuse_seconds` gilt vor der Abklingzeit aus den Spieldateien. Ohne Fähigkeiten: der normale Angriff.
- `berserk = true`: Berserker, sobald die Anzeige in einem Kampf voll ist.
- `return_after_minutes = 60`: nach so vielen Minuten eine Return Scroll lesen und nicht weiter jagen.
  Tränke, Buffs und Haustiere laufen weiter.

**[loot]** -- aufheben, was fallen gelassen wird (Optionen, Auto-Pickup).

- `gold_only = true`: Gold aufheben und alle Gegenstände liegen lassen.
- `skip = [4]`: IDs von Gegenständen, die liegen bleiben.
- `leave = ["potions", "other"]`: Arten von Gegenständen, die liegen bleiben: `"equipment"` (Ausrüstung), `"potions"` (Tränke),
  `"return_scrolls"`, `"other"` (anderes). Gold wird immer aufgehoben.
- `degree_at_least = 8`: Ausrüstung unter diesem Grad liegen lassen.
- `seals = true` (der Standard): ein Siegel-Gegenstand wird aufgehoben, egal was `leave` und `degree_at_least`
  sagen.
- `by = "pet"`: nur das Sammeltier hebt auf, solange es da ist (mit `fetch = true` unter
  **[pets]**); der Charakter hebt nur auf, wenn es nicht da ist. Beim Standard, `"both"`, heben
  beide auf.

**[potions]** -- trinken und heilen (Auto-Trank).

- `health_below = 60`, `mana_below = 30`: ein HP- oder MP-Trank unter diesem Prozentwert.
- `vigor_health_below = 40`, `vigor_mana_below = 20`: ein Vigor-Trank, der beides auffüllt, unter
  diesem Prozentwert der HP oder der MP.
- `universal_pill = true`: eine Universal Pill bei Einfrieren, Erfrierung, Schock, Verbrennung, Vergiftung
  oder Zombie.
- `purification_pill = true`: eine Purification Pill gegen die anderen Zustände, die sie beendet, etwa
  Schlaf, Fesselung, Verlangsamung, Furcht und Blutung (nicht Betäubung). Danach wartet es 20 Sekunden, die
  Abklingzeit der Pille.
- `pet_health_below = 50`: ein HP-Trank für ein kämpfendes Haustier, ein Reittier oder ein Transporttier unter diesem
  Prozentwert seiner HP.
- `pet_hunger_below = 30`: ein Wachstums-Haustier füttern, wenn seine Hungeranzeige unter diesem Prozentwert steht.
- `pet_revival = true`: ein totes Haustier mit einem Wiederbelebungstrank zurückholen.

**[buffs]** -- Buffs auf dem Charakter halten (Auto-Fähigkeiten).

- `skills = ["Castle Shield", 113]`: die Fähigkeiten, deren Buff aktiv bleibt, mit Name oder ID wie bei
  **[hunt]**.

**[town]** -- in die Stadt gehen, wenn der Vorrat knapp oder das Inventar voll wird (Optionen, In die Stadt zurückkehren).

- `stock = [{ item = 4, at_least = 5, up_to = 50 }]`: Gegenstände auf Vorrat, mit ihrer ID. Sind es weniger als
  `at_least`, liest der Charakter eine Return Scroll und kauft in der Stadt bis `up_to`. Nimm die
  Return Scroll selbst in den Vorrat auf, sonst fehlt sie für die nächste Reise.
- `npc = "NPC_CH_POTION"`: der NPC, zu dem er vor dem Handeln geht, mit dem Schlüssel seiner Art. Ist er
  bald nach der Ankunft nicht zu sehen, handelt der Charakter dort, wo er steht.
- `sell = [900, 901]`: IDs von Gegenständen, die er bei jedem Besuch verkauft.
- `repair = true`: bei jedem Besuch alles reparieren lassen.
- `max_stacks = 40`: auch in die Stadt gehen, wenn das Inventar so viele Stapel enthält.
- Nach dem Stadtbesuch kehrt dein Charakter in das unter `area` festgelegte Jagdgebiet zurück.

**[revive]** -- ein toter Charakter bittet darum, an seinem Rückkehrpunkt aufzuerstehen (Auto-Jagd).

- `at_present_point = true`: stattdessen dort, wo er liegt.
- `scroll = true`: zuerst eine Resurrection Scroll lesen, einmal je Tod, wenn eine im Inventar ist.
- `wait_seconds = 30`: erst so viele Sekunden liegen bleiben, damit ein anderer Spieler ihn wiederbeleben kann.

**[party]** -- Gruppen (Optionen, Auto-Gruppe).

- `accept`: wessen Einladungen angenommen werden: `"nobody"` (niemandes, der Standard), `"friends"` (die von Freunden) oder
  `"everybody"` (alle). Die anderen werden abgelehnt.
- `friends = ["Ann"]`: die Spieler, die `accept = "friends"` meint, genau so geschrieben wie im
  Spiel.
- `invite = ["Bob"]`: Spieler, die eingeladen werden, wenn sie in der Nähe sind.
- `exp_share`, `item_share`, `anyone_invites` (`true` oder `false`): die Art der Gruppe, die der
  Charakter bildet.

**[pets]** -- Haustiere (Optionen, Auto-Trank).

- `call = [9001, 9002]`: die IDs der Gegenstände, deren Haustiere gerufen werden.
- `attack = true`: das kämpfende Haustier greift jedes Monster an, das der Charakter trifft.
- `fetch = true`: das Sammeltier holt, was in der Nähe des Charakters am Boden liegt.

## Was es hier nicht gibt

- **[server]** und **[bridge]** sind für das eigene Programm von oBot. Das Spiel ist angemeldet und spielt seinen
  eigenen Charakter: ein Profil mit einem der beiden wird abgelehnt.
- **[game]** wird nicht gebraucht: der Bot liest die Dateien des Spiels.
