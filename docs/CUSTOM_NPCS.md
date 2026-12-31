# NPCs of your own

A server can have NPCs that the original game does not: a trader with your prices, a guide who takes players
to a hunting ground, or someone who only says hello. You describe them in one JSON file. Players need no
download; a client from v0.1.200 or later shows them.

Start the server with `-custom-npcs /path/to/npcs.json`, or set `OPENSRO_CUSTOM_NPCS`. The file is read when the
server starts, so a change needs a restart. The log has a line `custom NPC` for each one, and says what is
wrong with one it left out. The server starts either way.

## An example

```json
{
  "npcs": [
    {
      "name": "Traveller Mira",
      "look": "NPC_CH_POTION",
      "at": {"region": "97/168", "x": 1070, "z": 950},
      "facing": 180,
      "greeting": "Potions for the road, or a quick way out of town?",
      "store": [
        {"label": "Buy supplies", "tabs": [
          {"label": "Potions", "goods": [
            "ITEM_ETC_HP_POTION_01",
            {"item": "ITEM_ETC_MP_POTION_01", "price": 40}
          ]},
          {"label": "Arrows", "rules": [{"prefix": "ITEM_ETC_AMMO_ARROW"}]}
        ]}
      ],
      "trips": [
        {
          "label": "To the fields in the south (500 gold)",
          "to": {"region": "96/168", "x": 960, "z": 960},
          "fee": 500,
          "min_level": 5,
          "confirm": "Go to the fields in the south for 500 gold?"
        }
      ]
    }
  ]
}
```

## The NPC

| Key | What it is |
|---|---|
| `name` | Shown over the head and in the windows. Up to 48 letters. |
| `look` | The code name of the NPC whose body it has, as in the server's NPC table (`npcs.csv`). |
| `at` | Where it stands, see below. |
| `facing` | Where it looks, in degrees: 0 north, 90 east, 180 south, 270 west. |
| `greeting` | What the talk window says. |
| `store` | Talk lines that open a store. |
| `trips` | Talk lines that take the player somewhere. |
| `free` | `true`: everything it sells costs nothing, unless a good has its own price. |
| `price_percent` | Changes the prices of the goods without one of their own: 80 is a fifth off, 200 is twice as much. |

It takes over none of the other NPC's quests, events or taxes, only its body. An NPC with neither store nor trips
just talks.

## Places

Stand where the NPC should be and type `/where` in the chat. `region` is the line `region`, and `x` and `z` are
the two numbers of the line `local`, each 0 to 1920. In `region`, one more in the first number is the next
region to the north, one more in the second the next to the east. The height is worked out from the walkable
ground. Give a height as `y` if there are several floors, or if the log says that no ground is known there. In a
dungeon, `region` is the dungeon's number and `y` is needed.

## The store

Each entry of `store` is a line in the talk window with up to four tabs. A tab lists `goods` by code name, in your
order, and after them everything its `rules` match. A good is a code name, or a code name with a price.

A rule has one or more of these; an item must fit all of them:

| Key | An item fits if |
|---|---|
| `prefix`, `suffix` | its code name begins or ends with this |
| `code` | its code name matches this regular expression |
| `type` | its four type numbers are these, `*` for any: `"3/3/1/*"` |
| `item_class` | its class is this number |
| `gender` | it is for 0 women, 1 men, 2 both |

Prices are for one piece and count only at this NPC. Without a price an item costs what it costs elsewhere. The log
warns you when something costs less here than other stores pay for it: players could buy and sell it for profit.

Some goods cost guild points, honor or coins as well. Here they keep that cost only while they have no price of
their own: with a `price`, `free` or `price_percent` they cost just the gold. `price_percent` leaves goods alone that
no gold buys.

## Trips

| Key | What it is |
|---|---|
| `label` | The line in the talk window. Put the price in it, so players know. |
| `to` | Where it leads, written as `at`. |
| `fee` | Gold it costs. |
| `min_level`, `max_level` | Who may go. Leave them out for everyone. |
| `confirm` | A question asked first. Leave it out to go at once. |

The rules of the town gates apply: nobody travels dead, while a return scroll works, or with a trade transport out.
The server's own teleport rules apply as well.
