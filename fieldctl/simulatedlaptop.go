package fieldctl

import (
	"context"
	"crypto/ed25519"
	"github.com/DavidMasin/galaxia-fms/guard"
	"github.com/DavidMasin/galaxia-fms/join"
	"time"
)

// simulateLaptop is a pretend programmer's laptop on the simulated field, the one at 10.0.100.30 on its map. It asks to
// work on the robot, so that letting a computer in can be tried without one. Its key is a new one at each start.
func (controller *Controller) simulateLaptop(ctx context.Context) {
	public, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		return
	}
	const address, mac = "10.0.100.30", "8c:16:45:00:00:14"
	hello := join.Hello{Key: public, Name: "Simulated laptop", System: "windows", Mac: mac, Confirmed: true}
	for {
		hello.Count++
		hello.Nonce = guard.NewNonce()
		wait := 3 * time.Second
		if signed, err := controller.SaysToJoin(join.SignHello(key, hello), address); err == nil {
			if answer, err := join.OpenAnswer(signed, hello); err == nil {
				if answer.State == "" {
					wait = 0 // The first question only gets the field's word.
				}
				hello.Session, hello.Count = answer.Session, max(hello.Count, answer.Count)
				hello.Address = answer.Address
				hello.Robot = answer.Network == join.Open && answer.Address != ""
				// Taken off, it asks again after a while, so that it can be tried more than once.
				if hello.Again = answer.State == join.Out; hello.Again {
					wait = 20 * time.Second
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}
