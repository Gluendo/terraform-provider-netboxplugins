resource "netboxplugins_lifecycle_vendor" "reseller" {
  name = "Example Reseller"
}

resource "netboxplugins_lifecycle_support_contract" "servers" {
  vendor      = netboxplugins_lifecycle_vendor.reseller.id
  contract_id = "SC-2026-0042"
  start       = "2026-01-01"
  end         = "2030-12-31"
}

# One assignment per covered device.
resource "netboxplugins_lifecycle_support_contract_assignment" "servers" {
  for_each = toset(["srv-001", "srv-002"])

  contract = netboxplugins_lifecycle_support_contract.servers.id
  device   = data.netbox_device.servers[each.key].id
}

data "netbox_device" "servers" {
  for_each = toset(["srv-001", "srv-002"])
  name     = each.key
}
