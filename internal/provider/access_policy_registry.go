package provider

import (
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/resource"
)

func accessPolicyResources() []func() resource.Resource {
	resources := make([]func() resource.Resource, 0, len(accessPolicyDescriptors))
	for _, d := range accessPolicyDescriptors {
		resources = append(resources, accessPolicyResourceFactory(d))
	}
	return resources
}

func accessPolicyDataSources() []func() datasource.DataSource {
	return []func() datasource.DataSource{NewPotentialGranteesDataSource}
}
