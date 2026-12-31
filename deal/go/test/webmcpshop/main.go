// SPDX-License-Identifier: Apache-2.0

// Command webmcpshop runs the test shop of package shop, for actionstate#4376.
// It listens on loopback only and its money is simulated.
package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/action-state-group/actionstate/deal/go/test/webmcpshop/shop"
)

// listen refuses an address that another machine could reach, before it opens
// it.
func listen(address string) (net.Listener, error) {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
		return nil, errors.New("-addr is a loopback address: 127.0.0.1 or [::1], with a port")
	}
	return net.Listen("tcp", address)
}

func main() {
	address := flag.String("addr", "127.0.0.1:0", "the loopback address to listen on")
	cases := flag.String("cases", "", "what happens, comma separated: "+strings.Join(shop.Cases, ", "))
	flag.Parse()
	s, err := shop.New(*cases)
	if err != nil {
		log.Fatal(err)
	}
	l, err := listen(*address)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%s\n--host-resolver-rules=MAP shop-a.localhost:80 %s\n", shop.Origin, l.Addr())
	server := &http.Server{Handler: s, ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(server.Serve(l))
}
