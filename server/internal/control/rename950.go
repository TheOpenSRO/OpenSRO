package control

// Round 950 (OURS): PATCH /v1/characters/{name} with "name" renames a
// character (characters.write). docs/CONTROL_API.md, "Renaming a character",
// has the reference; the game's half is session/rename950.go.
//
// The API checks the form (a string, alone in its request but for
// request_id), resolves the character, keeps the request_id's first answer,
// audits (what=character rename) and publishes character_renamed {old, new,
// account}. The name rule, the taken test, the way out of the world and the
// one transaction that renames every copy of the name are the hook's.

import (
	"encoding/json"

	"github.com/TheOpenSRO/OpenSRO/server/internal/events"
)

// given reports whether a raw JSON field was sent with a value.
func given(raw json.RawMessage) bool { return len(raw) > 0 && string(raw) != "null" }

func (s *Server) renameCharacter(c *call, name, rid string) error {
	hook := s.writes().Character
	if hook == nil {
		return errUnavailable("the character writes")
	}
	ch, err := s.characterNamed(c, "name")
	if err != nil {
		// A retry of a rename that went through: the old name is gone, the
		// first answer stands (while this process remembers it).
		if s.replay(c, "character_patch", rid) {
			return nil
		}
		return err
	}
	canon := struct {
		ID   int64
		Name string
	}{ch.ID, name}
	target := "character " + ch.Name
	return s.once(c, "character_patch", rid, canon, func() (any, error) {
		res, err := hook(c.ctx, CharacterPatch{CharacterID: ch.ID, Name: ch.Name, Rename: true, NewName: name,
			By: c.by(), Claim: claimKey(c, "character_patch", rid)})
		if err != nil {
			return nil, s.writeFailed(c, "character rename", target, err)
		}
		out := map[string]any{"ok": true, "character": res.Name, "account": res.Account, "source": res.Source,
			"old_name": res.OldName, "new_name": res.Name, "disconnected": res.Disconnected,
			"values": res.Values, "changes": nonNilChanges(res.Changes)}
		if rid != "" {
			out["request_id"] = rid
		}
		if res.Duplicate {
			out["duplicate"] = true
			out["message"] = "request_id " + rid + " was applied before; nothing was changed"
			out["changes"] = []events.Change{}
			s.audit(c, "character rename", target, nil, out, "")
			return out, nil
		}
		s.audit(c, "character rename", target, nil, map[string]any{"from": res.OldName, "to": res.Name,
			"disconnected": res.Disconnected, "request_id": rid}, "")
		s.publish(events.Event{Kind: events.KindCharacterRenamed, Code: "api", Character: res.Name, Account: res.Account,
			Old: res.OldName, New: res.Name, By: c.by(), RequestID: rid})
		return out, nil
	})
}
