# The client's own texts

One file for each language. `en.json` is the reference; a text another file lacks is shown in English.

- `language.name`: the language in its own words, as the login screen lists it.
- `language.game_text_column`: the column of the game's text tables that holds this language. Leave it out for a
  language the game does not have: the game's texts are then English, except those in `game_texts`.
- `texts`: TrueSRO's own texts, by name. `{words}` in braces are filled in by the client: keep them as they are, in any
  order.
- `game_texts`: replaces a text of the game, by its key in the game's tables, for example
  `"UIIT_STT_LEVEL_LV": "Level"`. Keep its `%d` and `%s` in their order.

- `server_texts`: sentences the server sends, by their English text; the server writes English and the client translates.
  A `{word}` stands for what the server fills in. Empty in `en.json`. A sentence that is not listed is shown as it came.

**A new language**: copy `en.json` to `<code>.json`, change `language` and translate. It is offered at login by itself.

**The help pages** are `docs/HELP_PLAYING.<code>.md` and `docs/HELP_BOT.<code>.md`; without them the English pages are
shown. After a change run `client/tools/bundle_docs.sh`; `help_pages_test.gd` compares them with the English ones.

**In code**: `Locale.t("pin.wrong", {"attempts": 3})`. A new text goes into every file; `locale_text_test.gd` finds what is
missing, unused or has lost a `{word}`. A `{reason}` is
looked up in `server_texts` by itself. `locale_server_texts_test.go` fails when the server no longer writes a listed
sentence.
