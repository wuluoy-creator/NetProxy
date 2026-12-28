//go:build android || (linux && netproxy_host_test)

package main

import (
	"context"
	"fmt"
	"os"
	"runtime"
)

func main() {
	if runtime.GOOS != "android" && (os.Getenv("NETPROXY_HOME") == "" || os.Getenv("NETPROXY_STATE_DIR") == "") {
		fmt.Fprintln(os.Stderr, "主机测试必须指定 NETPROXY_HOME 和 NETPROXY_STATE_DIR")
		os.Exit(1)
	}
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
