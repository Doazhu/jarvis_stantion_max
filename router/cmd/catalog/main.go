package main

import (
	"context"
	"fmt"
	"io"
	"jarvis-router/internal/providers"
	"log"
	"os"
	"time"
)

func main() {
	log.SetOutput(io.Discard)
	c, err := providers.New("/data/jarvis/secrets.env", "russian_trusted_root_ca.pem")
	if err != nil {
		fmt.Println("preflight", err)
		os.Exit(1)
	}
	defer c.Close()
	fmt.Println("personal_scope=true ca_pin=ok")
	if !c.ValidBasic() {
		fmt.Println("oauth_basic_format=invalid generations=0")
		os.Exit(4)
	}
	if len(os.Args) > 1 && os.Args[1] == "-format" {
		fmt.Println("oauth_basic_format=ok")
		return
	}
	ok := true
	for _, s := range []string{"oauth", "api", "polza"} {
		ctx, cancel := context.WithTimeout(context.Background(), 7*time.Second)
		m := c.CheckTLS(ctx, s)
		cancel()
		fmt.Printf("tls=%s verified=%t status=%d issue=%s\n", s, m.Issue == "", m.HTTP, m.Issue)
		if m.Issue != "" {
			ok = false
		}
	}
	if !ok {
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	supplied, names, meta := c.Catalog(ctx, "00000000-0000-0000-0000-000000000000")
	fmt.Printf("catalog_http=%d issue=%s supplied_uuid=%t models=%v generations=0\n", meta.HTTP, meta.Issue, supplied, names)
	if meta.Issue != "" {
		os.Exit(3)
	}
}
