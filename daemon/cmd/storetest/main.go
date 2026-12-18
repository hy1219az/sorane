package main

import (
	"context"
	"fmt"
	"os"

	"linedaemon/internal/store"
)

func main() {
	c, err := store.New(store.Config{
		OCIConfigPath: "/home/user/workspace/custom-connectors/custom.oci/profiles/archive-os/config",
		Namespace:     "example-namespace",
		Bucket:        "example-bucket",
	})
	if err != nil {
		fmt.Println("new:", err)
		os.Exit(1)
	}
	ctx := context.Background()
	key := "line-daemon-stage1/selftest.txt"
	body := []byte("linedaemon store selftest\n")
	if err := c.Put(ctx, key, body, "text/plain"); err != nil {
		fmt.Println("put:", err)
		os.Exit(1)
	}
	got, err := c.Get(ctx, key)
	if err != nil {
		fmt.Println("get:", err)
		os.Exit(1)
	}
	fmt.Printf("roundtrip ok: %q sha=%s\n", string(got), store.SHA256Hex(got))
	ok, err := c.Head(ctx, key)
	fmt.Println("head:", ok, err)
}
