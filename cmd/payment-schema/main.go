// Command payment-schema emits a channel configuration schema or the full catalog.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	sdk "github.com/lihongsheng/payment-sdk"
)

func main() {
	name := flag.String("channel", "", "channel name (default: all channels)")
	flag.Parse()
	options := sdk.ChannelOptions()
	var out any = options
	if *name != "" {
		out = nil
		for _, opt := range options {
			if strings.EqualFold(opt.Channel, *name) {
				out = opt.Schema
				break
			}
		}
		if out == nil {
			fmt.Fprintln(os.Stderr, "unknown channel:", *name)
			os.Exit(2)
		}
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(out); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
