// Command testphone plays the sharing phone, so that connecting can be tried
// without one. It is a test tool: unlike the app it lets clients reach private
// addresses too.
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
	login := flag.Bool("login", false, "want a username and password")
	flag.Parse()

	o := socks5test.Options{Addr: *listen, Mode: socks5test.ModeOpen}
	if *login {
		o.Mode = socks5test.ModeOK
	}
	s, err := socks5test.Listen(o)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("listening on", *listen)
	if *login {
		fmt.Println("username", socks5test.User+", password", socks5test.Pass)
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)
	<-stop
	s.Close()
}
