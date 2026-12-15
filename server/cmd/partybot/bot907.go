package main

// Round 907 (OURS, docs/protocol/bot_hello.md): -bot-kind N declares the
// bot to the server as a client's bot does -- a bot hello (0x000C) with
// state 1, right after the device hello and before the login -- prints the
// answer (0x000D) it gets, or that none came by the time the login was
// answered, and stops when the server refuses it.
//
//	-bot-kind 0   send no hello (the default: an undeclared tool, as before)
//	-bot-kind 1   a program of its own with no game client (what partybot is)
//	-bot-kind 2   a program beside a running client
//	-bot-kind 3   the client's built-in bot
//
// 2 and 3 are for testing the server's policy: partybot is neither.
//
// With "/bots" among -gm-lines (a GM account), the console's answers are
// printed too.

import (
	"flag"
	"fmt"
	"strings"

	botdecl "github.com/TheOpenSRO/OpenSRO/server/internal/bot"
	"github.com/TheOpenSRO/OpenSRO/server/internal/proto"
	"github.com/TheOpenSRO/OpenSRO/server/internal/session"
)

// botKind is -bot-kind.
var botKind int

func init() {
	flag.IntVar(&botKind, "bot-kind", 0, "round 907: declare a bot of this kind in a bot hello (0x000C, state 1) right after the device hello and before the login: "+
		"1 a program with no game client, 2 a program beside a client, 3 the client's built-in bot; 0 sends none (the default). "+
		"The answer (0x000D) is printed; a refusal stops the bot")
}

// sendBotHello sends -bot-kind's hello, when one is set.
func (b *bot) sendBotHello() error {
	if botKind == 0 {
		return nil
	}
	k := botdecl.Kind(botKind)
	if botKind < 0 || botKind > 255 || !k.Valid() {
		return fmt.Errorf("-bot-kind %d: want 0 (none), 1, 2 or 3", botKind)
	}
	fmt.Printf("[%s] BOT hello sent: kind %d (%s), state 1\n", b.name, botKind, k)
	return b.send(session.OpBotHello, botdecl.EncodeHello(botdecl.Hello{Kind: k, On: true}))
}

// noteBotAnswer keeps and prints the server's answer to the hello.
func (b *bot) noteBotAnswer(p *proto.Packet) {
	if p.Opcode != session.OpBotAnswer {
		return
	}
	a, err := botdecl.DecodeAnswer(p.Data)
	if err != nil {
		fmt.Printf("[%s] BOT answer not understood (% x): %v\n", b.name, p.Data, err)
		return
	}
	b.botAnswer = &a
	fmt.Printf("[%s] BOT answer: verdict %d (%s), server policy %d (%s)\n", b.name, a.Verdict, a.Verdict.Text(), a.Policy, a.Policy)
}

// botRefused is the error that stops a refused bot, nil when it was not
// refused.
func (b *bot) botRefused() error {
	if botKind == 0 || b.botAnswer == nil || b.botAnswer.Verdict.Accepted() {
		return nil
	}
	return fmt.Errorf("%s: BOT REFUSED by the server: verdict %d (%s), server policy %s; stopping", b.name,
		b.botAnswer.Verdict, b.botAnswer.Verdict.Text(), b.botAnswer.Policy)
}

// botAnswerCheck runs once the login is answered: a hello that got no
// answer by then was sent to a server that predates the bot hello or could
// not read it.
func (b *bot) botAnswerCheck() {
	if botKind != 0 && b.botAnswer == nil {
		fmt.Printf("[%s] BOT no answer to the hello by the login's answer: the server predates the bot hello or could not read it\n", b.name)
	}
}

// noteBotsAnswer prints the GM console's answers when -gm-lines asks for
// /bots, so a run shows the server's list of declared bots.
func (b *bot) noteBotsAnswer(p *proto.Packet) {
	if p.Opcode != session.OpGMCommandResult || !strings.Contains(botGMLines, "/bots") {
		return
	}
	if r, err := session.DecodeGMCommandResult(p.Data); err == nil && r.Text != "" {
		fmt.Printf("[%s] GM answer: %s\n", b.name, r.Text)
	}
}
