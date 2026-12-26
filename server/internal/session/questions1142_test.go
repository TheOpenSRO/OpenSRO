package session

import (
	"context"
	"testing"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/academy"
	"github.com/TheOpenSRO/OpenSRO/server/internal/party"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
)

// Bram has Dora's party invitation open when Aria asks him into her academy:
// she is told 2 and he is not asked, so his yes is Dora's. Both used to
// stand, and the academy's yes made the party.
func TestQuestions1142OneAtATime(t *testing.T) {
	f := startAcademy865(t)
	f.found(t)
	a, br, d := f.p["Aria"], f.p["Bram"], f.p["Dora"]
	f.send(t, d, party.OpCreate, party.EncodeCreate(party.JIDOf(br.id), 0))
	if q := nextOp(t, br.conn, br.r, party.OpInvitation).Data; q[0] != byte(party.InviteForm) {
		t.Fatalf("the party's question % x", q)
	}
	acWant(t, "a second question", f.ask(t, a, proto.OpAcademyInviteRequest, acU32(uint32(br.id)), proto.OpAcademyInviteAck),
		academy.EncodeFail(codeNotAsked))
	f.send(t, br, party.OpInvitation, party.EncodeAnswerYes())
	nextOp(t, d.conn, d.r, party.OpCreateAck)
	if c, err := f.store.CampOf(context.Background(), br.id); err == nil && c != nil {
		t.Fatalf("Bram is in camp %+v", c)
	}
	// Answered, he can be asked again.
	f.invite(t, "Bram")
}

// The other way round, and for every kind the package keeps.
func TestQuestions1142EveryKindIsTheOneQuestion(t *testing.T) {
	const id = 11420001
	open := func() bool { askMu.Lock(); defer askMu.Unlock(); return questionOpen(id) }
	idle := time.AfterFunc(time.Hour, func() {})
	defer idle.Stop()
	old := academyRT.Load()
	rt := &academyRuntime{invites: map[int64]*acInvite{}}
	academyRT.Store(rt)
	defer academyRT.Store(old)
	for name, put := range map[string]func(){
		"guild": func() {
			guildInvites.mu.Lock()
			guildInvites.m[id] = &guildInvite{target: id, timer: idle}
			guildInvites.mu.Unlock()
		},
		"union": func() {
			unionRequests.mu.Lock()
			unionRequests.m[id] = &unionRequest{target: id, timer: idle}
			unionRequests.mu.Unlock()
		},
		"war": func() {
			warRequests.mu.Lock()
			warRequests.m[id] = &warRequest{target: id, timer: idle}
			warRequests.mu.Unlock()
		},
		"academy": func() { rt.mu.Lock(); rt.invites[id] = &acInvite{target: id, timer: idle}; rt.mu.Unlock() },
		"quest world": func() {
			questWorlds.mu.Lock()
			if questWorlds.invites == nil {
				questWorlds.invites = map[int64]questInvite{}
			}
			questWorlds.invites[id] = questInvite{until: time.Now().Add(time.Minute)}
			questWorlds.mu.Unlock()
		},
	} {
		if open() {
			t.Fatalf("%s: a question before it is put", name)
		}
		put()
		if !open() {
			t.Errorf("%s: its question does not count", name)
		}
		forgetQuestions(id) // the leave
		if open() {
			t.Fatalf("%s: the question outlived the leave", name)
		}
	}
	reviewPutOffer(t, id, resurrectOffer{expires: time.Now().Add(time.Minute)})
	if !open() {
		t.Error("a resurrection's question does not count")
	}
	dropResurrectOffer(id)
}
