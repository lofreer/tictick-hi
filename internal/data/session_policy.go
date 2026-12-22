// Session lifetimes are server limits. Only explicit user activity can extend the idle deadline.
package data

import "time"

const (
	SessionAbsoluteLimit = 8 * time.Hour
	SessionIdleLimit     = 30 * time.Minute
	MaxOperatorSessions  = 3
)

func SessionDeadline(absolute, lastActive time.Time) time.Time {
	if idle := lastActive.Add(SessionIdleLimit); idle.Before(absolute) {
		return idle
	}
	return absolute
}
