// Package delivery decides how a message reaches each device.
//
// The core only knows devices and their transports (device_transports).
// It computes the notification level for a device here, and each
// transport turns that level into its own form (a Gotify priority, a Web
// Push Urgency header...). Adding a transport does not change this code.
//
// The persistent delivery queue (retries, ErrGone) comes with the first
// push transport (Web Push). The gotify_ws transport is live: it reads the
// event log through the real-time hub.
package delivery

import "github.com/nyrrell/heraut/internal/store"

// Level is how a device is notified of a message.
type Level string

const (
	// None means the device is not notified at all (mute).
	None   Level = ""
	Silent Level = "silent"
	Normal Level = "normal"
	Urgent Level = "urgent"
)

// LevelFor combines a message priority with the effective mode of the
// channel for a device:
//
//	mode \ priority   silent   normal   urgent
//	mute              -        -        -
//	silent            silent   silent   urgent   (decision D2)
//	normal            silent   normal   urgent
//
// An urgent message goes through a silent channel, never through a muted
// one.
func LevelFor(priority, mode string) Level {
	switch mode {
	case store.ModeMute:
		return None
	case store.ModeSilent:
		if priority == store.PriorityUrgent {
			return Urgent
		}
		return Silent
	}
	switch priority {
	case store.PrioritySilent:
		return Silent
	case store.PriorityUrgent:
		return Urgent
	}
	return Normal
}
