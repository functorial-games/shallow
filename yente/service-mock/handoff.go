package main

import "strings"

const handoffRole = "demo"

func (g *Gateway) handoffReplyLocked(routeName, text string) string {
	const matchmaker = "Yente (mock matchmaker): "
	const match = "Rowan (fictional match): "
	text = strings.TrimSpace(text)
	switch text {
	case "/introduce":
		g.matchActive[routeName] = true
		return matchmaker + "I'd like you to meet Rowan. Your next message goes to Rowan. Type /back to talk to me again."
	case "/back":
		delete(g.matchActive, routeName)
		return matchmaker + "I'm here. Type /introduce whenever you'd like to talk to Rowan."
	}
	if !g.matchActive[routeName] {
		return matchmaker + "I have someone in mind. Type /introduce when you'd like to meet Rowan."
	}
	switch strings.ToLower(text) {
	case "hi", "hey", "hello":
		return match + "Hi, I'm Rowan. I just put the kettle on. How's your evening going?"
	default:
		return match + "I took the long way home today to stop at the bookshop. What did you get up to?"
	}
}
