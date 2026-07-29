// terraform-provider-clickops: Infrastructure as Code, but the code drives a browser.
package main

import (
	"context"
	"flag"
	"log"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"

	"github.com/barleyj/terraform-provider-clickops/internal/provider"
)

func main() {
	var debug bool
	flag.BoolVar(&debug, "debug", false, "run the provider with debugger support")
	flag.Parse()

	err := providerserver.Serve(context.Background(), provider.New, providerserver.ServeOpts{
		Address: "local/example/clickops",
		Debug:   debug,
	})
	if err != nil {
		log.Fatal(err)
	}
}
