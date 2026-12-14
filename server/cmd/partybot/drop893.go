package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/TheOpenSRO/OpenSRO/server/internal/session"
)

// Round 893 (-mode pickwatch): another player beside a dropper. The bot
// stands at -at (a relocation, so the server needs -trust-client-positions),
// prints every ground item it is told of for -wait, and with -pick walks up
// to each (3 units +x of it) and picks it up, printing the answer -- what a
// second player sees of a player's drop, and that it may take it at once.

func pickWatch(addr, name string, level int, o pickRun) error {
	b, err := connect(addr, strings.ToLower(name), name, level)
	if err != nil {
		return err
	}
	if o.at != "" {
		var x, y, z float32
		if _, err := fmt.Sscanf(o.at, "%f %f %f", &x, &y, &z); err != nil {
			return fmt.Errorf("-at %q: want \"x y z\": %v", o.at, err)
		}
		b.moveTo(x, y, z)
		fmt.Printf("%s [%s] relocated to %.1f, %.1f, %.1f\n", stamp(), b.name, x, y, z)
	}
	deadline := time.After(o.wait)
	for {
		select {
		case <-deadline:
			fmt.Printf("%s [%s] done watching\n", stamp(), b.name)
			return nil
		case p := <-b.ground:
			if p.Opcode != session.OpGroundItemSpawned {
				continue
			}
			s, err := session.DecodeGroundItemListResult(append([]byte{1, 0}, p.Data...))
			if err != nil || len(s.Items) != 1 {
				fmt.Printf("%s [%s] undecodable ground item: %v\n", stamp(), b.name, err)
				continue
			}
			it := s.Items[0]
			fmt.Printf("%s [%s] SEEN ground item %d: item %d x%d gold %v owner %d at %.1f, %.1f, %.1f\n", stamp(), b.name,
				it.ID, it.ItemID, it.Quantity, it.Gold, it.OwnerID, it.X, it.Y, it.Z)
			if !o.pick {
				continue
			}
			time.Sleep(1500 * time.Millisecond)
			b.moveTo(it.X+3, it.Y, it.Z)
			time.Sleep(200 * time.Millisecond)
			b.send(session.OpPickUp, (&session.PickUpRequest{CharacterName: b.name, GroundItemID: it.ID}).Encode())
			rp, err := b.awaitGround(session.OpPickUpResult, 3*time.Second)
			if err != nil {
				fmt.Printf("%s [%s] pick of %d: %v\n", stamp(), b.name, it.ID, err)
				continue
			}
			r, err := session.DecodePickUpResult(rp.Data)
			if err != nil {
				continue
			}
			fmt.Printf("%s [%s] PICK ground item %d: code %#x item %d x%d gold %v\n", stamp(), b.name, it.ID, r.Code, r.ItemID, r.Quantity, r.Gold)
		}
	}
}

func stamp() string { return time.Now().Format("15:04:05.000") }
