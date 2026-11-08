package rule

// EndpointRole identifies which rule endpoint a match contributes to.
type EndpointRole string

const (
	EndpointSource EndpointRole = "source"
	EndpointSink   EndpointRole = "sink"
)
