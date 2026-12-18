// Copyright (c) Mainflux
// SPDX-License-Identifier: Apache-2.0

package nats

import "time"

// CancelLostSubscriptions runs the check done on reconnect.
func (ps *pubsub) CancelLostSubscriptions() {
	ps.cancelLostSubscriptions()
}

// SetConnectionInactiveThreshold sets the threshold and returns a function that restores it.
func SetConnectionInactiveThreshold(threshold time.Duration) func() {
	previous := connectionInactiveThreshold
	connectionInactiveThreshold = threshold
	return func() { connectionInactiveThreshold = previous }
}
