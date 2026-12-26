// Package discovery lets phones and computers on the field's network find this FMS without being told its address or
// having internet: it answers for a name such as galaxiafms.local, and lists the FMS as a service that an app can look
// for. It is multicast DNS and DNS-SD (RFC 6762 and 6763), which phones and computers call Bonjour or zeroconf.
package discovery

import (
	"context"
	"log"
	"net"
	"strings"
	"sync"
	"time"
)

const (
	// How often the computer's networks are looked at again, for a cable or a Wi-Fi that was joined later.
	networksInterval = 15 * time.Second
	// How long what is said may be remembered, in seconds, as RFC 6762 recommends.
	hostTtl    = 120
	serviceTtl = 4500
	// Those that do not speak multicast DNS may remember it for no longer than this.
	plainTtl = 10
	// How long a send may take before it is given up.
	sendTimeout = time.Second
)

var group = &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353}

// Service is what this computer tells the network about itself.
type Service struct {
	Host string // The name before .local.
	Type string // Such as _galaxia-fms._tcp.
	Port int
	// Describe returns the service's name for people, and what an app wants to know before it connects.
	Describe func() (name string, texts []string)
}

// responder answers for a service on one network of the computer.
type responder struct {
	service *Service
	conn    *net.UDPConn
	network net.IPNet // This computer's address on the network, and the network's size.
}

// Announce answers for the service on every network of the computer until the context ends. It never fails: an FMS that
// cannot be found by name still works by its address.
func (service *Service) Announce(ctx context.Context) {
	responders := map[string]*responder{}
	complained := map[string]bool{}
	var answering sync.WaitGroup
	refresh := func() {
		current := networks()
		for key, existing := range responders {
			if _, ok := current[key]; !ok {
				existing.conn.Close()
				delete(responders, key)
			}
		}
		for key, network := range current {
			if responders[key] != nil {
				continue
			}
			conn, err := net.ListenMulticastUDP("udp4", network.card, group)
			if err != nil {
				if !complained[key] {
					log.Printf("%s.local cannot be found on %s: %v", service.Host, key, err)
					complained[key] = true
				}
				continue
			}
			added := &responder{service: service, conn: conn, network: network.address}
			responders[key] = added
			answering.Go(added.answer)
			answering.Go(func() {
				// Said twice, as the first may be lost.
				added.say(1)
				select {
				case <-ctx.Done():
				case <-time.After(time.Second):
					added.say(1)
				}
			})
		}
	}
	ticker := time.NewTicker(networksInterval)
	defer ticker.Stop()
	for {
		refresh()
		select {
		case <-ctx.Done():
			for _, existing := range responders {
				existing.say(0)
				existing.conn.Close()
			}
			answering.Wait()
			return
		case <-ticker.C:
		}
	}
}

// network is one network this computer is on.
type network struct {
	card    *net.Interface
	address net.IPNet
}

// networks lists the networks to answer on: every IPv4 one that can reach everybody at once, but not the computer's own
// loopback.
func networks() map[string]network {
	found := map[string]network{}
	cards, err := net.Interfaces()
	if err != nil {
		return found
	}
	for i := range cards {
		card := &cards[i]
		const wanted = net.FlagUp | net.FlagMulticast
		if card.Flags&wanted != wanted || card.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 {
			continue
		}
		addresses, err := card.Addrs()
		if err != nil {
			continue
		}
		for _, address := range addresses {
			if ipNet, ok := address.(*net.IPNet); ok && ipNet.IP.To4() != nil {
				found[card.Name+" "+ipNet.String()] = network{card: card, address: *ipNet}
			}
		}
	}
	return found
}

// answer reads what is asked on the network and answers what is about this service, until the connection is closed.
func (r *responder) answer() {
	buffer := make([]byte, 9000)
	for {
		size, from, err := r.conn.ReadFromUDP(buffer)
		if err != nil {
			if strings.Contains(err.Error(), "message") {
				continue // Windows says this of a packet that is too long.
			}
			return
		}
		// Every network's connection may hear all of them; each answers for its own, with the address that is good
		// there.
		if !r.network.Contains(from.IP) || from.IP.Equal(r.network.IP) && from.Port == group.Port {
			continue
		}
		packet, unicast := r.service.reply(buffer[:size], r.network.IP, from.Port != group.Port)
		if packet == nil {
			continue
		}
		to := group
		if unicast {
			to = from
		}
		r.send(packet, to)
	}
}

func (r *responder) send(packet []byte, to *net.UDPAddr) {
	// It fails while a cable is out, which is no news.
	_ = r.conn.SetWriteDeadline(time.Now().Add(sendTimeout))
	_, _ = r.conn.WriteToUDP(packet, to)
}

// say tells the whole network about the service, or with a zero that it is going away.
func (r *responder) say(alive uint32) {
	records := r.service.records(r.network.IP)
	all := []record{records.listed, records.service, records.text, records.address}
	for i := range all {
		all[i].ttl *= alive
	}
	r.send(writeAnswer(0, nil, all, nil), group)
}

// serviceRecords are all there is to say about a service on one network.
type serviceRecords struct {
	types, listed, service, text, address, noOther record
}

func (service *Service) records(ip net.IP) serviceRecords {
	name, texts := service.Describe()
	host := []string{service.Host, "local"}
	kind := append(strings.Split(service.Type, "."), "local")
	instance := append([]string{shorten(name, maxLabel)}, kind...)
	return serviceRecords{
		types:   pointerRecord([]string{"_services", "_dns-sd", "_udp", "local"}, kind),
		listed:  pointerRecord(kind, instance),
		service: serviceRecord(instance, host, service.Port),
		text:    textRecord(instance, texts),
		address: addressRecord(host, ip),
		noOther: noOtherAddress(host),
	}
}

// reply works out the answer to a query, or nil if it asks nothing about this service, and whether it goes to the asker
// alone. plain is whether the asker does not speak multicast DNS.
func (service *Service) reply(query []byte, ip net.IP, plain bool) (packet []byte, unicast bool) {
	id, questions, err := readQuery(query)
	if err != nil || len(questions) == 0 {
		return nil, false
	}
	records := service.records(ip)
	var answers, extra []record
	unicast = true
	for _, asked := range questions {
		is := func(about record, kinds ...uint16) bool {
			if !strings.EqualFold(asked.name, strings.Join(about.name, ".")) {
				return false
			}
			for _, kind := range append(kinds, typeAny) {
				if asked.kind == kind {
					return true
				}
			}
			return false
		}
		before := len(answers)
		if is(records.types, typePtr) {
			answers = append(answers, records.types)
		}
		if is(records.listed, typePtr) {
			answers = append(answers, records.listed)
			extra = append(extra, records.service, records.text, records.address)
		}
		if is(records.service, typeSrv) {
			answers = append(answers, records.service)
			extra = append(extra, records.address)
		}
		if is(records.text, typeTxt) {
			answers = append(answers, records.text)
		}
		if is(records.address, typeA) {
			answers = append(answers, records.address)
			extra = append(extra, records.noOther)
		} else if is(records.noOther, typeAaaa) {
			answers = append(answers, records.noOther)
			extra = append(extra, records.address)
		}
		if len(answers) > before && !asked.unicast {
			unicast = false
		}
	}
	if len(answers) == 0 {
		return nil, false
	}
	if !plain {
		return writeAnswer(0, nil, answers, extra), unicast
	}
	for _, list := range [][]record{answers, extra} {
		for i := range list {
			list[i].ttl = plainTtl
		}
	}
	return writeAnswer(id, questions, answers, extra), true
}
