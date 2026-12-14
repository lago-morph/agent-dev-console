package inbound

// The Endpoint types (docs/05 §3.8), the values of EndpointEntry.Type.
const (
	TypeOpen        = "open"
	TypeWebhook     = "webhook"
	TypeBearerToken = "bearer-token"
)

// The sides (docs/04 §3.17), the keys of RouteTable.Sides.
const (
	SideInternal = "internal"
	SideExternal = "external"
)
