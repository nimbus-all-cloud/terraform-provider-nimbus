package main

import (
	"context"
	"log"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"

	"github.com/nimbus-all-cloud/provider/internal/provider"
)

// Address is the pre-registry source address for this provider. It is
// documented as such until the provider is published to a Terraform
// registry.
const address = "github.com/nimbus-all-cloud/provider"

func main() {
	opts := providerserver.ServeOpts{
		Address: address,
	}

	if err := providerserver.Serve(context.Background(), provider.New(), opts); err != nil {
		log.Fatal(err)
	}
}
