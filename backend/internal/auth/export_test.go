package auth

import "time"

// SetLoginIPClock: login er client IP limit er ghori (auth_test theke).
func SetLoginIPClock(h *AdminHandlers, now func() time.Time) { h.ipFails.SetClock(now) }
