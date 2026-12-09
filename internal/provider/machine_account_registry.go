package provider

import (
	"github.com/hashicorp/terraform-plugin-framework/ephemeral"
	"github.com/hashicorp/terraform-plugin-framework/resource"
)

func machineAccountResources() []func() resource.Resource {
	return []func() resource.Resource{
		NewMachineAccountResource,
	}
}

func machineAccountEphemeralResources() []func() ephemeral.EphemeralResource {
	return []func() ephemeral.EphemeralResource{
		NewMachineAccountAccessTokenEphemeralResource,
	}
}
