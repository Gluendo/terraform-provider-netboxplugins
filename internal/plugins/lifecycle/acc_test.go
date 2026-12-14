package lifecycle_test

import (
	"fmt"
	"strconv"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/Gluendo/terraform-provider-netboxplugins/internal/acctest"
	"github.com/Gluendo/terraform-provider-netboxplugins/internal/plugins/lifecycle"
)

// config builds a server with a power supply module and a virtual machine,
// covered by a support contract, a licence and end-of-life dates on their
// types. Core objects come from the core provider (ADR-0004).
func config(n, cf, end string, quantity int) string {
	return acctest.CoreProviderBlock + fmt.Sprintf(`
resource "netbox_tag" "lc" {
  name = "%[1]s-tag"
}

resource "netbox_custom_field" "cost" {
  name         = "%[2]s"
  type         = "integer"
  object_types = ["netbox_lifecycle.supportcontract"]
}

resource "netbox_manufacturer" "vendor" {
  name = "%[1]s-manufacturer"
}

resource "netbox_site" "site" {
  name = "%[1]s-site"
}

resource "netbox_device_role" "server" {
  name      = "%[1]s-server"
  color_hex = "2196f3"
}

resource "netbox_device_type" "server" {
  manufacturer_id = netbox_manufacturer.vendor.id
  model           = "%[1]s-server"
}

resource "netbox_module_type" "psu" {
  manufacturer_id = netbox_manufacturer.vendor.id
  model           = "%[1]s-psu"
}

resource "netbox_device" "server" {
  name           = "%[1]s-server"
  device_type_id = netbox_device_type.server.id
  role_id        = netbox_device_role.server.id
  site_id        = netbox_site.site.id
}

resource "netbox_device_module_bay" "psu1" {
  device_id = netbox_device.server.id
  name      = "PSU1"
}

resource "netbox_module" "psu1" {
  device_id      = netbox_device.server.id
  module_bay_id  = netbox_device_module_bay.psu1.id
  module_type_id = netbox_module_type.psu.id
  status         = "active"
}

resource "netbox_cluster_type" "vm" {
  name = "%[1]s-cluster-type"
}

resource "netbox_cluster" "vm" {
  name            = "%[1]s-cluster"
  cluster_type_id = netbox_cluster_type.vm.id
}

resource "netbox_virtual_machine" "vm" {
  name       = "%[1]s-vm"
  cluster_id = netbox_cluster.vm.id
}

resource "netboxplugins_lifecycle_vendor" "reseller" {
  name        = "%[1]s-reseller"
  description = "acceptance test"
}

resource "netboxplugins_lifecycle_vendor" "other" {
  name = "%[1]s-other"
}

resource "netboxplugins_lifecycle_support_sku" "prosupport" {
  manufacturer = netbox_manufacturer.vendor.id
  sku          = "%[1]s-PS-5Y"
}

resource "netboxplugins_lifecycle_support_contract" "contract" {
  vendor        = netboxplugins_lifecycle_vendor.reseller.id
  contract_id   = "%[1]s-0001"
  start         = "2026-01-01"
  renewal       = "2030-10-01"
  end           = "%[3]s"
  tags          = [netbox_tag.lc.name]
  custom_fields = { (netbox_custom_field.cost.name) = "12000" }
}

resource "netboxplugins_lifecycle_support_contract_assignment" "device" {
  contract = netboxplugins_lifecycle_support_contract.contract.id
  sku      = netboxplugins_lifecycle_support_sku.prosupport.id
  device   = netbox_device.server.id
}

resource "netboxplugins_lifecycle_support_contract_assignment" "module" {
  contract = netboxplugins_lifecycle_support_contract.contract.id
  device   = netbox_device.server.id
  module   = netbox_module.psu1.id
  end      = "2028-06-30"
}

resource "netboxplugins_lifecycle_support_contract_assignment" "vm" {
  contract        = netboxplugins_lifecycle_support_contract.contract.id
  virtual_machine = netbox_virtual_machine.vm.id
}

resource "netboxplugins_lifecycle_license" "os" {
  manufacturer = netbox_manufacturer.vendor.id
  name         = "%[1]s-os"
}

resource "netboxplugins_lifecycle_license_assignment" "os" {
  vendor   = netboxplugins_lifecycle_vendor.reseller.id
  license  = netboxplugins_lifecycle_license.os.id
  device   = netbox_device.server.id
  quantity = %[4]d
}

resource "netboxplugins_lifecycle_hardware_lifecycle" "server" {
  assigned_object_type = "dcim.devicetype"
  assigned_object_id   = netbox_device_type.server.id
  end_of_sale          = "2029-01-31"
  end_of_support       = "%[3]s"
  notice               = "https://example.com/eol/server"
}

resource "netboxplugins_lifecycle_hardware_lifecycle" "psu" {
  assigned_object_type = "dcim.moduletype"
  assigned_object_id   = netbox_module_type.psu.id
  end_of_sale          = "2028-01-31"
}

data "netboxplugins_lifecycle_support_contract" "contract" {
  filters = { contract_id = netboxplugins_lifecycle_support_contract.contract.contract_id }
}
`, n, cf, end, quantity)
}

func TestAccLifecycle(t *testing.T) {
	n := acctest.Name("lc")
	cf := "acc_" + n[len(n)-8:]
	cfg := config(n, cf, "2031-12-31", 2)
	var contractID, deviceAssignmentID, otherVendorID, licenseAssignmentID, lifecycleID string
	capture := func(dst *string) func(string) error {
		return func(v string) error { *dst = v; return nil }
	}
	path := func(model, id string) string {
		n, _ := strconv.ParseInt(id, 10, 64)
		return lifecycle.Plugin.ObjectPath(lifecycle.Plugin.Model(model), n)
	}

	steps := []resource.TestStep{
		// Create; the framework then checks that the plan is empty.
		{
			Config: cfg,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttrWith("netboxplugins_lifecycle_support_contract.contract", "id", capture(&contractID)),
				resource.TestCheckResourceAttrWith("netboxplugins_lifecycle_support_contract_assignment.device", "id", capture(&deviceAssignmentID)),
				resource.TestCheckResourceAttrWith("netboxplugins_lifecycle_vendor.other", "id", capture(&otherVendorID)),
				resource.TestCheckResourceAttrWith("netboxplugins_lifecycle_license_assignment.os", "id", capture(&licenseAssignmentID)),
				resource.TestCheckResourceAttrWith("netboxplugins_lifecycle_hardware_lifecycle.server", "id", capture(&lifecycleID)),
				resource.TestCheckResourceAttr("netboxplugins_lifecycle_support_contract.contract", "end", "2031-12-31"),
				resource.TestCheckResourceAttr("netboxplugins_lifecycle_support_contract.contract", "tags.#", "1"),
				resource.TestCheckResourceAttr("netboxplugins_lifecycle_support_contract.contract", "custom_fields."+cf, "12000"),
				resource.TestCheckResourceAttrPair("netboxplugins_lifecycle_support_contract_assignment.device", "device", "netbox_device.server", "id"),
				resource.TestCheckResourceAttrPair("netboxplugins_lifecycle_support_contract_assignment.module", "module", "netbox_module.psu1", "id"),
				resource.TestCheckResourceAttr("netboxplugins_lifecycle_support_contract_assignment.module", "end", "2028-06-30"),
				resource.TestCheckResourceAttrPair("netboxplugins_lifecycle_support_contract_assignment.vm", "virtual_machine", "netbox_virtual_machine.vm", "id"),
				resource.TestCheckResourceAttr("netboxplugins_lifecycle_license_assignment.os", "quantity", "2"),
				resource.TestCheckResourceAttr("netboxplugins_lifecycle_hardware_lifecycle.server", "assigned_object_type", "dcim.devicetype"),
				resource.TestCheckResourceAttrPair("netboxplugins_lifecycle_hardware_lifecycle.psu", "assigned_object_id", "netbox_module_type.psu", "id"),
				resource.TestCheckResourceAttrPair("data.netboxplugins_lifecycle_support_contract.contract", "id", "netboxplugins_lifecycle_support_contract.contract", "id"),
				resource.TestCheckResourceAttr("data.netboxplugins_lifecycle_support_contract.contract", "end", "2031-12-31"),
			),
		},
	}
	for _, a := range []string{
		"netboxplugins_lifecycle_vendor.reseller",
		"netboxplugins_lifecycle_support_sku.prosupport",
		"netboxplugins_lifecycle_support_contract.contract",
		"netboxplugins_lifecycle_support_contract_assignment.device",
		"netboxplugins_lifecycle_support_contract_assignment.module",
		"netboxplugins_lifecycle_support_contract_assignment.vm",
		"netboxplugins_lifecycle_license.os",
		"netboxplugins_lifecycle_license_assignment.os",
		"netboxplugins_lifecycle_hardware_lifecycle.server",
		"netboxplugins_lifecycle_hardware_lifecycle.psu",
	} {
		steps = append(steps, resource.TestStep{Config: cfg, ResourceName: a, ImportState: true, ImportStateVerify: true})
	}
	// Changes made outside Terraform: reference, date, tags, custom field,
	// integer, and a reference cleared to null.
	steps = append(steps, acctest.DriftSteps(cfg, func() {
		other, _ := strconv.ParseInt(otherVendorID, 10, 64)
		acctest.Patch(t, path("support_contract", contractID), map[string]any{
			"vendor":        other,
			"end":           "2027-01-01",
			"tags":          []any{},
			"custom_fields": map[string]any{cf: 1},
		})
		acctest.Patch(t, path("support_contract_assignment", deviceAssignmentID), map[string]any{"sku": nil})
		acctest.Patch(t, path("license_assignment", licenseAssignmentID), map[string]any{"quantity": 9})
		acctest.Patch(t, path("hardware_lifecycle", lifecycleID), map[string]any{"end_of_support": "2027-01-01"})
	}, resource.ComposeAggregateTestCheckFunc(
		resource.TestCheckResourceAttrPair("netboxplugins_lifecycle_support_contract.contract", "vendor", "netboxplugins_lifecycle_vendor.reseller", "id"),
		resource.TestCheckResourceAttr("netboxplugins_lifecycle_support_contract.contract", "end", "2031-12-31"),
		resource.TestCheckResourceAttr("netboxplugins_lifecycle_support_contract.contract", "tags.#", "1"),
		resource.TestCheckResourceAttr("netboxplugins_lifecycle_support_contract.contract", "custom_fields."+cf, "12000"),
		resource.TestCheckResourceAttrPair("netboxplugins_lifecycle_support_contract_assignment.device", "sku", "netboxplugins_lifecycle_support_sku.prosupport", "id"),
		resource.TestCheckResourceAttr("netboxplugins_lifecycle_license_assignment.os", "quantity", "2"),
		resource.TestCheckResourceAttr("netboxplugins_lifecycle_hardware_lifecycle.server", "end_of_support", "2031-12-31"),
	))...)
	// Update in place: a renewal moves the end dates; more licences.
	steps = append(steps, resource.TestStep{
		Config: config(n, cf, "2033-12-31", 4),
		Check: resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttr("netboxplugins_lifecycle_support_contract.contract", "end", "2033-12-31"),
			resource.TestCheckResourceAttr("netboxplugins_lifecycle_hardware_lifecycle.server", "end_of_support", "2033-12-31"),
			resource.TestCheckResourceAttr("netboxplugins_lifecycle_license_assignment.os", "quantity", "4"),
			resource.TestCheckResourceAttrPair("netboxplugins_lifecycle_support_contract.contract", "id", "data.netboxplugins_lifecycle_support_contract.contract", "id"),
		),
	})

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.Factories(),
		ExternalProviders:        acctest.CoreProvider(),
		Steps:                    steps,
	})
}
