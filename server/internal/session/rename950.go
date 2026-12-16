package session

// Round 950: renaming a character -- the control API's PATCH
// /v1/characters/{name} with "name" (control/rename950.go, OURS), and the
// name change scroll's rename at character select (servicescroll.go, round
// 838) -- as one transaction over every copy of the name.
//
// READ, the original:
//
//   - The game server cannot rename a character in the world: CGObjPC's
//     vtable keeps slot 88, SetCharName, as IGObj::SetCharName
//     (s:0x57e4b0), which only logs "## Illegal ## IGObj::SetCharName
//     Entered!"; only the NPC classes (CGObjNPC::SetCharName s:0x4c3f20: the
//     monsters, NPCs and COS) have a setter. Its one rename is at character
//     select, before any world entry: the server unity's ChangeName box
//     (client panel 0x398, "ChangeName", shown when the server-unity flag is
//     set; its name check c:0x856da0 is creation's 2..12 bytes and the
//     AbuseFilter test, then 0x7007 action 4, c:0x857b40) and the shard
//     database's `_RenameCharNameByID`.
//   - `_RenameCharNameByID` (READ, the procedure): one transaction; a name in
//     `_CharNameList` is refused (-3); `_Char.CharName16`; the old name frozen
//     in `_CharNameList` for good (character/rename950.go); `_Friend.
//     FriendCharName` by the friend's id; `_GuildMember.CharName` by id;
//     `_Memo.FromCharName` by the old name; `_TrainingCampMember.CharName` by
//     id; the CreaterName of items in the character's COS bags that carry the
//     old name. It leaves `_BlockedWhisperers`, the logs and every other copy.
//
// So OpenSRO never renames a character in the world either. A character in
// the world, or an account at character select, on this process has its
// connection closed first, as a GM's kick closes it (the client shows its
// own "disconnected" box); the disconnect hooks then run as for any
// disconnect -- the trade cancelled, the stall closed, the party left, the
// character saved and taken out of the world -- and only once the account
// is let go (the login hook, which runs after the world's save) does the
// rename start. While it runs the character cannot be started (Start and
// OpEnterWorld refuse it, LobbyErrBusy). A character in the world on
// another process of a cluster is refused 409 in_world.
//
// The one transaction (renameEverywhere), with the request's ledger key:
// characters.name and the retired old name; guild_members.character_name;
// friendships.friend_name; letters.sender_name (by the old name);
// academy_members.char_name. A failure in any undoes all of it. Kept as
// they are (history, or keyed by something else): blocked_whisperers
// (READ: the procedure leaves them; the old name is retired, so no one else
// can ever be blocked by it), the items' creator strings (OpenSRO's creator
// is a specialty good's buyer's job alias, inventory.Instance.Creator, which
// a rename does not change -- the procedure's CreaterName update is not
// taken, OURS), device_bans.character, account_punishments.executor,
// mall_chest.from_text, the logs and the event feed.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/academy"
	"github.com/TheOpenSRO/OpenSRO/server/internal/character"
	"github.com/TheOpenSRO/OpenSRO/server/internal/control"
	"github.com/TheOpenSRO/OpenSRO/server/internal/events"
	"github.com/TheOpenSRO/OpenSRO/server/internal/friend"
	"github.com/TheOpenSRO/OpenSRO/server/internal/gateway"
	"github.com/TheOpenSRO/OpenSRO/server/internal/guild"
	"github.com/TheOpenSRO/OpenSRO/server/internal/txn"
	"github.com/TheOpenSRO/OpenSRO/server/internal/world"
)

// KickedRename is a kicked event's code for a connection a rename closed.
const KickedRename = "rename"

// renameLeaveWait bounds the wait for a closed connection's disconnect
// hooks (OURS; a disconnect takes milliseconds). A variable for the tests.
var renameLeaveWait = 10 * time.Second

// renaming holds the characters whose rename runs (characterID -> struct{}):
// one rename at a time, and no Start meanwhile.
var renaming sync.Map

// renameRunning reports whether characterID's rename runs now.
func renameRunning(characterID int64) bool {
	_, ok := renaming.Load(characterID)
	return ok
}

// renameStepHook is the tests' way into the transaction: called after each
// step with its name; an error fails the rename there (and undoes it).
var renameStepHook func(step string) error

// renameStores are the stores that keep a copy of a character's name. Any
// but chars may be nil.
type renameStores struct {
	chars   character.Store
	guilds  guild.Store
	friends friend.Store
	academy academy.Store
}

// renameStoresFor fills the stores the runtimes hold: the guilds' (guildOps),
// the friends' (friends, else the friend runtime's) and the academy's.
func renameStoresFor(chars character.Store, friends friend.Store) renameStores {
	st := renameStores{chars: chars, friends: friends}
	if g := guildOps.Load(); g != nil {
		st.guilds = g.guilds
	}
	if st.friends == nil {
		if f := friendRT.Load(); f != nil {
			st.friends = f.friends
		}
	}
	if a := academyRT.Load(); a != nil {
		st.academy = a.Store
	}
	return st
}

// renameEverywhere renames characterID from old to name in one transaction
// with claim (the request's ledger key, "" none) and also (the caller's own
// steps, nil none). Every copy is renamed or none is.
func renameEverywhere(ctx context.Context, st renameStores, characterID int64, old, name, claim string,
	also func(ctx context.Context) error) error {
	svc, ok := st.chars.(character.ServiceStore)
	if !ok {
		return errors.New("session: the character store keeps no renames")
	}
	step := func(name string) error {
		if h := renameStepHook; h != nil {
			return h(name)
		}
		return nil
	}
	return txn.For(st.chars).Run(ctx, func(ctx context.Context) error {
		if err := claimIn(ctx, claim); err != nil {
			return err
		}
		if err := svc.Rename(ctx, characterID, name); err != nil {
			return err
		}
		if err := step("characters"); err != nil {
			return err
		}
		if r, ok := st.guilds.(guild.MemberRenamer); ok {
			if err := r.RenameMember(ctx, characterID, name); err != nil {
				return err
			}
		}
		if err := step("guild_members"); err != nil {
			return err
		}
		if r, ok := st.friends.(friend.Renamer); ok {
			if err := r.RenameFriend(ctx, characterID, name); err != nil {
				return err
			}
			if err := step("friendships"); err != nil {
				return err
			}
			if _, err := r.RenameLetterSender(ctx, old, name); err != nil {
				return err
			}
		}
		if err := step("letters"); err != nil {
			return err
		}
		if st.academy != nil {
			if err := st.academy.SetName(ctx, characterID, name); err != nil && !errors.Is(err, academy.ErrNotInCamp) {
				return err
			}
		}
		if err := step("academy_members"); err != nil {
			return err
		}
		if also != nil {
			return also(ctx)
		}
		return nil
	})
}

// renameTold is what follows a committed rename in the running game: the
// academy's members in the world hear the member's new name (the shard's sub
// 9, academyRenamed), and the log.
func renameTold(ctx context.Context, characterID int64, old, name, how string) {
	academyRenamed(ctx, characterID, name)
	slog.Default().Info("character renamed", "character_id", characterID, "from", old, "to", name, "by", how)
}

// renameRuleText is a refused name's 400 text, naming creation's rule
// (LobbyNameCode).
func renameRuleText(code uint16) string {
	if code == LobbyErrNameLength {
		return "name: 2 to 12 characters (bytes), the character creation rule"
	}
	return "name: refused by the character creation rule: no space, no quote, none of the SQL words, " +
		"and none of the name filter's refused characters or banned words"
}

// rename is the control API's rename (control.CharacterPatch.Rename).
func (w *ctlWrites) rename(ctx context.Context, r control.CharacterPatch) (control.CharacterPatchResult, error) {
	out := control.CharacterPatchResult{CharacterID: r.CharacterID, Name: r.Name, OldName: r.Name, Source: "stored"}
	chars := w.d.GM.Chars
	if r.Claim != "" {
		if ok, err := txn.For(chars).Applied(ctx, r.Claim); err == nil && ok {
			out.Duplicate = true
			return w.characterValues(ctx, out, world.Entity{}, false)
		}
	}
	if code := LobbyNameCode(r.NewName); code != 0 {
		return out, control.BadRequest(renameRuleText(code))
	}
	if character.SameName(r.Name, r.NewName) {
		return out, control.RefusedAs("name_taken", r.NewName+" is "+r.Name+"'s own name (a rename to it is refused, case ignored)")
	}
	if lobby, ok := chars.(character.LobbyStore); ok {
		taken, err := lobby.NameTaken(ctx, r.NewName)
		if err != nil {
			return out, err
		}
		if taken {
			return out, control.RefusedAs("name_taken", r.NewName+" is taken (another character's name, or a name given up by a rename)")
		}
	}
	if _, busy := renaming.LoadOrStore(r.CharacterID, struct{}{}); busy {
		return out, control.RefusedAs("rename_running", r.Name+" is being renamed by another request")
	}
	defer renaming.Delete(r.CharacterID)
	c, err := chars.GetByID(ctx, r.CharacterID)
	if err != nil {
		return out, err
	}
	out.OldName = c.Name
	if w.d.GM.AccountLookup != nil {
		if a, err := w.d.GM.AccountLookup.AccountByID(ctx, c.AccountID); err == nil {
			out.Account = a.Username
		}
	}
	gone, err := w.takeOut(ctx, c, r.By)
	out.Disconnected = gone
	if err != nil {
		return out, err
	}
	err = renameEverywhere(ctx, renameStoresFor(chars, nil), c.ID, c.Name, r.NewName, r.Claim, nil)
	err = settle(ctx, txn.For(chars), r.Claim, err)
	switch {
	case errors.Is(err, txn.ErrAlreadyApplied):
		out.Duplicate = true
		return w.characterValues(ctx, out, world.Entity{}, false)
	case errors.Is(err, character.ErrNameTaken):
		return out, control.RefusedAs("name_taken", r.NewName+" was taken while this ran; nothing was renamed")
	case err != nil:
		return out, err
	}
	live := context.WithoutCancel(ctx)
	renameTold(live, c.ID, c.Name, r.NewName, r.By)
	after, err := w.characterValues(live, out, world.Entity{}, false)
	if err != nil {
		return after, err
	}
	after.Changes = []events.Change{{Field: "name", From: c.Name, To: after.Name}}
	return after, nil
}

// takeOut closes the connection of c's account on this process -- in the
// world, or at character select -- and waits until its disconnect hooks have
// saved the character and let the account go. It answers whether it closed
// one; 409 in_world when the character plays on another process or does not
// leave in time.
func (w *ctlWrites) takeOut(ctx context.Context, c *character.Character, by string) (bool, error) {
	if w.d.Hub != nil {
		if e, ok := reachOf(w.d.Hub, c.ID); ok && (e.Session == nil || e.Session.Remote()) {
			return false, control.RefusedAs("in_world", c.Name+" is in the world on another server process; nothing was renamed")
		}
	}
	var sess *gateway.Session
	name := ""
	if e, ok := w.inWorld(c.ID); ok {
		sess, name = e.Session, e.Name
	} else if s, ok := w.d.Online.Session(c.AccountID); ok {
		sess = s
	}
	if sess == nil {
		return false, nil
	}
	if sess.Remote() {
		return false, control.RefusedAs("in_world", c.Name+"'s account plays on another server process; nothing was renamed")
	}
	publishKicked(sess, w.d.Online, name, events.Cause{Code: KickedRename, By: by, Reason: "renamed to a new name"})
	_ = sess.Close()
	// The disconnect hooks -- the world's save among them, and the account's
	// release last -- have all returned when Gone closes.
	t := time.NewTimer(renameLeaveWait)
	defer t.Stop()
	select {
	case <-sess.Gone():
	case <-t.C:
		return true, control.RefusedAs("in_world", fmt.Sprintf("%s did not leave the world within %s; nothing was renamed", c.Name, renameLeaveWait))
	case <-ctx.Done():
		return true, ctx.Err()
	}
	if _, in := w.inWorld(c.ID); in {
		return true, control.RefusedAs("in_world", c.Name+" entered the world again on another connection; nothing was renamed")
	}
	return true, nil
}
