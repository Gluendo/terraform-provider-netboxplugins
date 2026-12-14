data "netbox_device_type" "server" {
  model = "Example Server 1U"
}

resource "netboxplugins_lifecycle_hardware_lifecycle" "server" {
  assigned_object_type = "dcim.devicetype"
  assigned_object_id   = data.netbox_device_type.server.id
  end_of_sale          = "2024-05-31"
  end_of_support       = "2031-05-31"
}
