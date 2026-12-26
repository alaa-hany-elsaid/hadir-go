// go run ./examples/quickstart   (HADIR_KEY and HADIR_SECRET in the environment)
package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	hadirchat "github.com/alaa-hany-elsaid/hadir-go"
)

func main() {
	opts := []hadirchat.Option{}
	if u := os.Getenv("HADIR_BASE_URL"); u != "" {
		opts = append(opts, hadirchat.WithBaseURL(u))
	}
	c := hadirchat.New(os.Getenv("HADIR_KEY"), os.Getenv("HADIR_SECRET"), opts...)
	ctx := context.Background()
	ping, err := c.Commerce.CommercePing(ctx, "")
	check(err)
	fmt.Println(ping)
	answer, err := c.Commerce.PutOrder(ctx, "A-1001", hadirchat.OrderInput{
		Number: "A-1001", Status: "processing", Currency: "SAR",
		Customer: &hadirchat.CustomerInput{ID: "c-9", Name: "سارة العتيبي", Phone: "+966555000111"},
	}, "order-A-1001-v1")
	check(err)
	fmt.Println(answer)
}

func check(err error) {
	var he *hadirchat.Error
	if errors.As(err, &he) {
		fmt.Fprintf(os.Stderr, "%d %s: %s\n", he.Status, he.Code, he.Message)
		os.Exit(1)
	}
	if err != nil {
		panic(err)
	}
}
