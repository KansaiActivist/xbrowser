//go:build windows

package main

import (
	"encoding/json"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	discordPoll        = 5 * time.Second
	discordMinInterval = 15 * time.Second
	discordLargeImage  = "xbrowser"
)

var defaultDiscordClientID = ""

var appStart = time.Now()

var discord struct {
	mu        sync.Mutex
	enabled   bool
	showTitle bool
	clientID  string
	title     string
	state     string
	stop      chan struct{}
	done      chan struct{}
	nudge     chan struct{}
}

func validClientID(s string) bool {
	return s != "" && len(s) <= 32 && strings.Trim(s, "0123456789") == ""
}

func effectiveDiscordClientID() string {
	if id := strings.TrimSpace(cfg.DiscordClientID); validClientID(id) {
		return id
	}
	if validClientID(defaultDiscordClientID) {
		return defaultDiscordClientID
	}
	return ""
}

func discordApply() {
	id := effectiveDiscordClientID()
	discord.mu.Lock()
	defer discord.mu.Unlock()
	discord.enabled = cfg.DiscordRPC
	discord.showTitle = cfg.DiscordShowTitle
	discord.clientID = id
	discord.state = T("discord_state")
	want := discord.enabled && id != ""
	running := discord.stop != nil
	switch {
	case want && !running:
		prev := discord.done
		discord.stop = make(chan struct{})
		discord.nudge = make(chan struct{}, 1)
		discord.done = make(chan struct{})
		go discordWorker(discord.stop, discord.nudge, prev, discord.done)
	case !want && running:
		close(discord.stop)
		discord.stop, discord.nudge = nil, nil
	case want && running:
		select {
		case discord.nudge <- struct{}{}:
		default:
		}
	}
}

func discordStop() {
	discord.mu.Lock()
	defer discord.mu.Unlock()
	if discord.stop != nil {
		close(discord.stop)
		discord.stop, discord.nudge = nil, nil
	}
}

func discordSetTitle(t string) {
	discord.mu.Lock()
	changed := discord.title != t
	discord.title = t
	n := discord.nudge
	show := discord.showTitle
	discord.mu.Unlock()
	if changed && show && n != nil {
		select {
		case n <- struct{}{}:
		default:
		}
	}
}

func discordActivity() *activity {
	discord.mu.Lock()
	title, show, state := discord.title, discord.showTitle, discord.state
	discord.mu.Unlock()
	a := &activity{
		State:      state,
		Timestamps: &timestamps{Start: appStart.Unix()},
		Assets:     &assets{LargeImage: discordLargeImage, LargeText: "XBrowser"},
	}
	if show {
		if t := strings.TrimSpace(title); t != "" && t != "X" && len([]rune(t)) >= 2 {
			a.Details = clip(t)
		}
	}
	return a
}

func discordWorker(stop, nudge <-chan struct{}, prev <-chan struct{}, done chan<- struct{}) {
	defer close(done)
	defer guardPanic("discord")
	if prev != nil {
		select {
		case <-prev:
		case <-stop:
			return
		}
	}
	var cl *rpcClient
	var lastKey, lastID string
	var lastAt time.Time
	drop := func() {
		if cl != nil {
			cl.close()
			cl = nil
		}
		lastKey = ""
	}
	defer drop()
	tick := time.NewTicker(discordPoll)
	defer tick.Stop()
	pid := os.Getpid()
	for {
		select {
		case <-stop:
			return
		case <-nudge:
		case <-tick.C:
		}
		discord.mu.Lock()
		id := discord.clientID
		discord.mu.Unlock()
		if id == "" {
			drop()
			continue
		}
		if id != lastID {
			drop()
			lastID = id
		}
		act := discordActivity()
		b, _ := json.Marshal(act)
		key := string(b)
		if cl != nil && key == lastKey {
			continue
		}
		if cl != nil && time.Since(lastAt) < discordMinInterval {
			continue
		}
		if cl == nil {
			conn, err := dialDiscord()
			if err != nil {
				continue
			}
			cl = &rpcClient{conn: conn}
			if err := cl.handshake(id); err != nil {
				debugLog("Discord接続に失敗 err=%v", err)
				drop()
				continue
			}
		}
		if err := cl.setActivity(pid, act); err != nil {
			debugLog("Discord更新に失敗 err=%v", err)
			drop()
			continue
		}
		lastKey, lastAt = key, time.Now()
	}
}
