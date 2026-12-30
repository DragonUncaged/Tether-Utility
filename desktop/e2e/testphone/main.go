// Command testphone plays the sharing phone, so that connecting can be tried
// without one. It is a test tool: unlike the app it lets clients reach private
// addresses too, and its credentials are whatever you give it.
//
//	go run ./e2e/testphone -listen 127.0.0.1:1080
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"

	"github.com/DragonUncaged/Tether-Utility/desktop/internal/socks5test"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:1080", "address to listen on")
	user := flag.String("user", socks5test.User, "username")
	pass := flag.String("pass", socks5test.Pass, "password")
	flag.Parse()

	s, err := socks5test.Listen(socks5test.Options{Addr: *listen, User: *user, Pass: *pass})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("listening on %s, username %s, password %s\n", *listen, *user, *pass)
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)
	<-stop
	s.Close()
}
