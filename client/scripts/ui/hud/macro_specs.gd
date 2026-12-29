extends RefCounted
class_name MacroSpecs

## Round 922 (OURS): what the Macro window and its settings window show, and
## which key of the built-in bot's profile each control edits. The keys are
## oBot's (its docs/PROFILE.md; the Help window's Macro page lists them).
## Words the original macro has take their text from the player's
## textuisystem.txt (UIIT_STT_SRO_MACRO_*), with the English text as the
## fallback; the other words are OURS.
##
## Round 925 (OURS): laid out as the original macro's two windows (the user's
## picture of it): a small window of rows, each a section's name, its
## on / off switch and an Options button, and one settings window with a tab
## per section, its settings in framed groups under a heading. The original's
## own grouping is followed where its text keys show it: the pet's settings
## and the Summon Trigger under Auto-Potion
## (UIIT_STT_SRO_MACRO_AUTO_POTION_PET_*), the hunting range, berserk,
## Auto-Return and Auto-Resurrect under Auto-Hunt
## (UIIT_STT_SRO_MACRO_AUTO_HUNTING_*). Auto-Pickup and the return to town,
## also Auto-Hunt keys there, have tabs of their own here: with them the
## Auto-Hunt tab is taller than the least view (800x600). Auto-Party is a tab
## of the original's (the picture); its words are OURS, the archive has none.
##
## A page is a list of columns, a column a list of groups. A group is a
## Dictionary:
## - "key", "label": its heading's text key and fallback;
## - "path": a table, when the heading has a check box that adds or takes
##   away that whole table (the rows are then its keys);
## - "rows": its rows.
##
## A row is a Dictionary:
## - "kind":
##   - "check": a check box;
##   - "number": a whole number;
##   - "text": a word or a name;
##   - "names": names separated by commas, kept as a list;
##   - "ids": item ids separated by commas, kept as a list;
##   - "stock": "id:fewer than:buy up to" entries separated by commas;
##   - "members": one check box per choice, the chosen values a list (with
##     "flags", each choice a check box of its own at its own path);
##   - "radio": one choice; its value goes at the path;
##   - "area": the hunting range and its centre;
## - "key", "label": the text key and its fallback (the label alone when
##   there is no key); one beginning with "macro." is a name of Locale's;
## - "bare": no label of its own (the group's heading says what it is);
## - "path": the profile key, "table.key";
## - "unit": a unit shown after a number;
## - "choices": [[key, label, value], ...];
## - "default": what the key means when it is not there.

const TITLE_KEY := "UIIT_STT_SRO_MACRO_TITLE"
const TITLE_FALLBACK := "SRO Macro"
const SAVE_KEY := "UIIT_STT_SRO_MACRO_OPTION_SAVE"
const CANCEL_KEY := "UIIT_STT_SRO_MACRO_OPTION_CANCEL"
const OPTIONS_KEY := "UIIT_STT_SRO_MACRO_OPTION"
const OPTIONS_FALLBACK := "Options"

## The small window's rows: [which, name key, name, icon]. The icons are the
## Action window's (actionwnddata.txt): 1012's, the game's own auto potion;
## 1002 auto attack; 1005 auto select; 1007 party.
const SECTIONS := [
	["potion", "UIIT_STT_SRO_MACRO_AUTO_POTION", "Auto-Potion", "icon\\action\\icon_cha_recovery.ddj"],
	["skills", "UIIT_STT_SRO_MACRO_AUTO_SKILL", "Auto-Skills", "icon\\action\\icon_cha_auto_attack.ddj"],
	["hunt", "UIIT_STT_SRO_MACRO_AUTO_HUNTING", "Auto-Hunt", "icon\\action\\icon_cha_autotarget.ddj"],
	["party", "macro.auto_party", "Auto-Party", "icon\\action\\icon_cha_party.ddj"],
]

## What a row's Options button says under the mouse.
const OPTION_TIPS := {"potion": "UIIT_STT_SRO_MACRO_AUTO_POTION_OPTION", "skills": "UIIT_STT_SRO_MACRO_AUTO_SKILL_OPTION",
	"hunt": "UIIT_STT_SRO_MACRO_AUTO_HUNTING_OPTION"}

## The settings window's tabs: [tab, name key, name]. A row's Options opens
## the tab of the same name.
const TABS := [
	["potion", "UIIT_STT_SRO_MACRO_AUTO_POTION", "Auto-Potion"],
	["skills", "UIIT_STT_SRO_MACRO_AUTO_SKILL", "Auto-Skills"],
	["hunt", "UIIT_STT_SRO_MACRO_AUTO_HUNTING", "Auto-Hunt"],
	["pickup", "UIIT_STT_SRO_MACRO_AUTO_HUNTING_AUTO_PICKUP", "Auto-Pickup"],
	["town", "UIIT_STT_SRO_MACRO_AUTO_HUNTING_AUTO_REPAIR_TOWN", "Return to town"],
	["party", "macro.auto_party", "Auto-Party"],
]

## The sections a switch turns on and off by their table.
const SWITCHED := ["potion", "hunt", "party"]

## What a switch puts in when nothing was kept: the values of oBot's own
## example profile. Auto-Party has none: its settings are chosen first.
const SECTION_DEFAULTS := {
	"potion": {"health_below": 60, "mana_below": 30},
	"hunt": {"monsters": "any"},
}

## The hunting ranges, in metres. A metre is a tenth of the map's unit (the
## client shows a weapon's reach as its range / 10 m, ItemTooltipLines), and
## the minimap's X and Y count tenths of the map's unit too, so a range in
## metres is the area's radius in the minimap's units, which is how oBot
## reads a radius given with the minimap's X and Y.
const RANGES := [30, 50, 70, 100]

## The columns of a tab's page (the skills tab has none: MacroSkills).
static func page(tab: String) -> Array:
	match tab:
		"potion":
			return [
				[{"label": Locale.t("macro.character"), "rows": [
					{"kind": "number", "label": Locale.t("macro.hp_below"), "path": "potions.health_below", "unit": "% HP"},
					{"kind": "number", "label": Locale.t("macro.mp_below"), "path": "potions.mana_below", "unit": "% MP"},
					{"kind": "number", "label": Locale.t("macro.vigor_below"), "path": "potions.vigor_health_below", "unit": "% HP"},
					{"kind": "number", "label": Locale.t("macro.vigor_below"), "path": "potions.vigor_mana_below", "unit": "% MP"},
					{"kind": "check", "label": Locale.t("macro.universal_pill"), "path": "potions.universal_pill"},
					{"kind": "check", "label": Locale.t("macro.purification_pill"), "path": "potions.purification_pill"},
				]}],
				[{"label": Locale.t("macro.pet"), "rows": [
					{"kind": "number", "label": Locale.t("macro.hp_below"), "path": "potions.pet_health_below", "unit": "% HP"},
					{"kind": "number", "key": "UIIT_STT_SRO_MACRO_AUTO_POTION_PET_HUNGRY", "label": "Hunger", "path": "potions.pet_hunger_below", "unit": "%"},
					{"kind": "check", "key": "UIIT_STT_SRO_MACRO_AUTO_POTION_PET_REVIVAL", "label": "Resurrect", "path": "potions.pet_revival"},
				]},
				{"key": "UIIT_STT_SRO_MACRO_AUTO_POTION_PET_AUTO_RECALL", "label": "Summon Trigger", "path": "pets", "rows": [
					{"kind": "ids", "label": Locale.t("macro.call_out"), "path": "pets.call"},
					{"kind": "members", "label": Locale.t("macro.pets"), "flags": true, "path": "pets", "choices": [
						["", Locale.t("macro.attack"), "pets.attack"], ["", Locale.t("macro.fetch"), "pets.fetch"]]},
				]}],
			]
		"hunt":
			return [
				[{"label": Locale.t("macro.monsters"), "rows": [
					{"kind": "text", "label": Locale.t("macro.hunt"), "path": "hunt.monsters", "default": "any"},
					{"kind": "names", "label": Locale.t("macro.hunt_first"), "path": "hunt.prefer"},
					{"kind": "names", "label": Locale.t("macro.skip_names"), "path": "hunt.skip"},
					{"kind": "members", "label": Locale.t("macro.skip_ranks"), "path": "hunt.skip_ranks", "choices": [
						["", "Champion", "champion"], ["", "Unique", "unique"], ["", "Giant", "giant"], ["", "Titan", "titan"], ["", "Elite", "elite"]]},
					{"kind": "check", "key": "UIIT_STT_SRO_MACRO_AUTO_HUNTING_WHAN_OPTION", "label": "Configure Berserk Mode", "path": "hunt.berserk"},
					{"kind": "check", "label": Locale.t("macro.leave_taken"), "path": "hunt.leave_taken", "default": true},
				]}],
				[{"key": "UIIT_STT_SRO_MACRO_AUTO_HUNTING_AREA_OPTION", "label": "Configure Hunting Range", "rows": [
					{"kind": "area", "bare": true, "key": "UIIT_STT_SRO_MACRO_AUTO_HUNTING_AREA_OPTION", "label": "Configure Hunting Range", "path": "hunt.area"},
				]},
				{"key": "UIIT_STT_SRO_MACRO_AUTO_HUNTING_AUTO_RETURN", "label": "Configure Auto-Return", "rows": [
					{"kind": "radio", "bare": true, "key": "UIIT_STT_SRO_MACRO_AUTO_HUNTING_AUTO_RETURN", "label": "Configure Auto-Return", "path": "hunt.return_after_minutes", "choices": [
						["", Locale.t("bot.off"), null], ["UIIT_STT_SRO_MACRO_AUTO_HUNTING_AUTO_RETURN_1TIME", "In 1 hour", 60],
						["UIIT_STT_SRO_MACRO_AUTO_HUNTING_AUTO_RETURN_3TIME", "In 3 hours", 180],
						["UIIT_STT_SRO_MACRO_AUTO_HUNTING_AUTO_RETURN_5TIME", "In 5 hours", 300],
						["UIIT_STT_SRO_MACRO_AUTO_HUNTING_AUTO_RETURN_10TIME", "In 10 hours", 600]]},
				]},
				{"key": "UIIT_STT_SRO_MACRO_AUTO_HUNTING_AUTO_REVIVAL_OPTION", "label": "Configure Auto-Resurrect", "path": "revive", "rows": [
					{"kind": "check", "key": "UIIT_STT_SRO_MACRO_AUTO_HUNTING_AUTO_REVIVAL_USE_SCROLL", "label": "Use Resurrection Scroll", "path": "revive.scroll"},
					{"kind": "check", "label": Locale.t("macro.rise_there"), "path": "revive.at_present_point"},
					{"kind": "number", "key": "UIIT_STT_SRO_MACRO_AUTO_HUNTING_AUTO_REVIVAL_STANBY", "label": "Wait for resurrection", "path": "revive.wait_seconds", "unit": "s"},
				]}],
			]
		"pickup":
			return [
				[{"key": "UIIT_STT_SRO_MACRO_AUTO_HUNTING_AUTO_PICKUP", "label": "Auto-Pickup", "path": "loot", "rows": [
					{"kind": "check", "label": Locale.t("macro.gold_only"), "path": "loot.gold_only"},
					{"kind": "members", "label": Locale.t("macro.leave_lying"), "path": "loot.leave", "choices": [
						["", Locale.t("macro.equipment"), "equipment"], ["", Locale.t("macro.potions"), "potions"], ["", Locale.t("macro.return_scrolls"), "return_scrolls"], ["", Locale.t("macro.other"), "other"]]},
					{"kind": "ids", "label": Locale.t("macro.leave_ids"), "path": "loot.skip"},
					{"kind": "number", "label": Locale.t("macro.degree"), "path": "loot.degree_at_least"},
					{"kind": "check", "label": Locale.t("macro.seals"), "path": "loot.seals", "default": true},
					{"kind": "radio", "label": Locale.t("macro.who"), "path": "loot.by", "default": "both", "choices": [["", Locale.t("macro.both"), "both"], ["", Locale.t("macro.pet_alone"), "pet"]]},
				]}],
			]
		"town":
			return [
				[{"key": "UIIT_STT_SRO_MACRO_AUTO_HUNTING_AUTO_REPAIR_TOWN", "label": "Return to town", "path": "town", "rows": [
					{"kind": "text", "label": Locale.t("macro.npc"), "path": "town.npc"},
					{"kind": "check", "label": Locale.t("macro.repair"), "path": "town.repair"},
					{"kind": "ids", "label": Locale.t("macro.sell"), "path": "town.sell"},
					{"kind": "stock", "label": Locale.t("macro.stock"), "path": "town.stock"},
					{"kind": "number", "label": Locale.t("macro.stacks"), "path": "town.max_stacks"},
				]}],
			]
		"party":
			return [
				[{"label": Locale.t("macro.party"), "rows": [
					{"kind": "radio", "label": Locale.t("macro.accept"), "path": "party.accept", "default": "nobody", "choices": [
						["", Locale.t("macro.nobody"), "nobody"], ["", Locale.t("macro.friends"), "friends"], ["", Locale.t("macro.everybody"), "everybody"]]},
					{"kind": "names", "label": Locale.t("macro.friends"), "path": "party.friends"},
					{"kind": "names", "label": Locale.t("macro.invite"), "path": "party.invite"},
					{"kind": "members", "label": Locale.t("macro.party_forms"), "flags": true, "path": "party", "choices": [
						["", Locale.t("macro.shares_exp"), "party.exp_share"], ["", Locale.t("macro.shares_items"), "party.item_share"], ["", Locale.t("macro.anyone_invites"), "party.anyone_invites"]]},
				]}],
			]
	return []

## Every row of a tab's page, in order.
static func rows_of(tab: String) -> Array:
	var out: Array = []
	for column in page(tab):
		for group in column:
			out.append_array(group["rows"])
	return out

## The table a switched section edits.
static func table_of(which: String) -> String:
	return "potions" if which == "potion" else which

## A row's node name: its key's path ("MacroRow_potions_health_below").
static func row_node(row: Dictionary) -> String:
	return "MacroRow_" + String(row.get("path", "")).replace(".", "_")

## A group's heading check box (for a group that is a table).
static func group_node(group: Dictionary) -> String:
	return "MacroGroup_" + String(group.get("path", "")).replace(".", "_")

# --- the profile's keys ----------------------------------------------------------------

## The value at `path` ("table.key...") in `fields`, null when absent.
static func get_at(fields: Dictionary, path: String) -> Variant:
	var at: Variant = fields
	for part in path.split("."):
		if not (at is Dictionary) or not (at as Dictionary).has(part):
			return null
		at = at[part]
	return at

## Puts `value` at `path`, making the tables on the way; null takes the key
## away (and leaves the tables, which a profile may hold empty).
static func set_at(fields: Dictionary, path: String, value: Variant) -> void:
	var parts := path.split(".")
	var at: Dictionary = fields
	for i in parts.size() - 1:
		if not (at.get(parts[i]) is Dictionary):
			if value == null:
				return
			at[parts[i]] = {}
		at = at[parts[i]]
	if value == null:
		at.erase(parts[-1])
	else:
		at[parts[-1]] = value

## A number as a profile holds it: JSON reads every number as a fraction.
static func whole(v: Variant) -> Variant:
	if v is float and is_finite(v) and is_equal_approx(v, roundf(v)) and absf(v) < 9.0e15:
		return int(v)
	return v

## Every number in `v` as a profile holds it.
static func wholes(v: Variant) -> Variant:
	if v is Dictionary:
		var out := {}
		for k in v:
			out[k] = wholes(v[k])
		return out
	if v is Array:
		var out: Array = []
		for x in v:
			out.append(wholes(x))
		return out
	return whole(v)

## Whether two values are the same setting (5 and 5.0 are).
static func same(a: Variant, b: Variant) -> bool:
	if a == null or b == null:
		return a == null and b == null
	if (a is int or a is float) and (b is int or b is float):
		return is_equal_approx(float(a), float(b))
	return typeof(a) == typeof(b) and a == b

## The text a field shows for a value.
static func shown(kind: String, v: Variant) -> String:
	if v == null:
		return ""
	match kind:
		"names", "ids":
			var parts := PackedStringArray()
			if v is Array:
				for x in v:
					parts.append(str(whole(x)))
			return ", ".join(parts)
		"stock":
			var parts := PackedStringArray()
			if v is Array:
				for x in v:
					if x is Dictionary:
						parts.append("%s:%s:%s" % [str(whole(x.get("item"))), str(whole(x.get("at_least"))), str(whole(x.get("up_to")))])
			return ", ".join(parts)
	return str(whole(v))

## The value a field's text means: [true, value] (null for an empty field),
## or [false, why] for text that is not that kind's.
static func parsed(kind: String, text: String) -> Array:
	var t := text.strip_edges()
	match kind:
		"number":
			if t == "":
				return [true, null]
			if not t.is_valid_int() or int(t) < 0:
				return [false, Locale.t("macro.not_a_number", {"text": t})]
			return [true, int(t)]
		"names", "ids":
			var out: Array = []
			for p in t.split(","):
				var w := p.strip_edges()
				if w == "":
					continue
				if kind == "ids":
					if not w.is_valid_int():
						return [false, Locale.t("macro.not_an_id", {"text": w})]
					out.append(int(w))
				else:
					out.append(w)
			return [true, out if not out.is_empty() else null]
		"stock":
			var out: Array = []
			for p in t.split(","):
				var w := p.strip_edges()
				if w == "":
					continue
				var bits := w.split(":")
				if bits.size() != 3 or not (bits[0].strip_edges().is_valid_int() and bits[1].strip_edges().is_valid_int() and bits[2].strip_edges().is_valid_int()):
					return [false, Locale.t("macro.not_a_stock", {"text": w})]
				out.append({"item": int(bits[0]), "at_least": int(bits[1]), "up_to": int(bits[2])})
			return [true, out if not out.is_empty() else null]
	return [true, t if t != "" else null]

## Whether a small-window section is on in `fields`.
static func section_on(fields: Dictionary, which: String) -> bool:
	match which:
		"potion", "hunt", "party":
			return fields.get(table_of(which)) is Dictionary
		"skills":
			return not skill_list(fields, "attack").is_empty() or not skill_list(fields, "buffs").is_empty()
	return false

## The attack skills (hunt.skills) or the buffs (buffs.skills), [] when none.
static func skill_list(fields: Dictionary, which: String) -> Array:
	var v: Variant = get_at(fields, "hunt.skills" if which == "attack" else "buffs.skills")
	return (v as Array) if v is Array else []

## Turns a small-window section on or off in `fields`. Off keeps what it
## takes away in `stash`; on puts back what was kept, else the defaults.
## False when it could not be turned on: there is nothing to put back and no
## default (the skills and the party, which need choosing), or the attack
## skills need Auto-Hunt.
static func set_section(fields: Dictionary, which: String, on: bool, stash: Dictionary) -> bool:
	match which:
		"potion", "hunt", "party":
			var table := table_of(which)
			if on:
				var kept: Variant = stash.get(table)
				if kept is Dictionary:
					fields[table] = (kept as Dictionary).duplicate(true)
				elif SECTION_DEFAULTS.has(which):
					fields[table] = (SECTION_DEFAULTS[which] as Dictionary).duplicate(true)
				else:
					return false
				stash.erase(table)
			elif fields.has(table):
				stash[table] = (fields[table] as Dictionary).duplicate(true)
				fields.erase(table)
		"skills":
			if on:
				var kept: Dictionary = stash.get("skills", {})
				if kept.is_empty():
					return false
				if kept.has("attack"):
					if not (fields.get("hunt") is Dictionary):
						return false
					fields["hunt"]["skills"] = (kept["attack"] as Array).duplicate(true)
				if kept.has("buffs"):
					set_at(fields, "buffs.skills", (kept["buffs"] as Array).duplicate(true))
				stash.erase("skills")
			else:
				var kept := {}
				var attack := skill_list(fields, "attack")
				var buffs := skill_list(fields, "buffs")
				if not attack.is_empty():
					kept["attack"] = attack.duplicate(true)
					(fields["hunt"] as Dictionary).erase("skills")
				if not buffs.is_empty():
					kept["buffs"] = buffs.duplicate(true)
					(fields["buffs"] as Dictionary).erase("skills")
					if (fields["buffs"] as Dictionary).is_empty():
						fields.erase("buffs")
				if not kept.is_empty():
					stash["skills"] = kept
	return true

## Puts the skill lists in `fields`: the attack skills under [hunt] (made
## with the defaults when there is none and there are skills), the buffs
## under [buffs] (taken away with the last of them).
static func put_skills(fields: Dictionary, attack: Array, buffs: Array) -> void:
	if attack.is_empty():
		if fields.get("hunt") is Dictionary:
			(fields["hunt"] as Dictionary).erase("skills")
	else:
		if not (fields.get("hunt") is Dictionary):
			fields["hunt"] = (SECTION_DEFAULTS["hunt"] as Dictionary).duplicate(true)
		fields["hunt"]["skills"] = attack.duplicate(true)
	if buffs.is_empty():
		if fields.get("buffs") is Dictionary:
			(fields["buffs"] as Dictionary).erase("skills")
			if (fields["buffs"] as Dictionary).is_empty():
				fields.erase("buffs")
	else:
		set_at(fields, "buffs.skills", buffs.duplicate(true))

## A skill entry as the skills tab lists it: an attack entry is a table
## ({id} or {name}, and its reuse_seconds), a buff a bare id or name.
## Returns [id or -1, name or ""].
static func skill_ref(entry: Variant) -> Array:
	var v: Variant = entry
	if entry is Dictionary:
		v = entry.get("id") if entry.get("id") != null else entry.get("name")
	v = whole(v)
	if v is int:
		return [v, ""]
	return [-1, str(v) if v != null else ""]
