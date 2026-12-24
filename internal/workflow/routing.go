package workflow

// A registered route can end on another route's listener, including an
// intermediate hop or an external port translated by NAT. Collapse each
// known chain into its final endpoint. Only final endpoints can join two
// chains, so there is no need to index every port of every server or do DNS.
type endpoint struct {
	host string
	port int
}

type routeNode struct {
	to             []routeEdge
	visiting, done uint8
}
type routeEdge struct {
	target *routeNode
	proto  uint8
}

const (
	tcp = 1
	udp = 2
)

func (n *routeNode) cycle(protocol uint8) bool {
	if n.visiting&protocol != 0 {
		return true
	}
	if n.done&protocol != 0 {
		return false
	}
	n.visiting |= protocol
	for _, edge := range n.to {
		if edge.proto&protocol != 0 && edge.target.cycle(protocol) {
			return true
		}
	}
	n.visiting &^= protocol
	n.done |= protocol
	return false
}

func routeTarget(p Path) endpoint {
	last := p.Hops[len(p.Hops)-1]
	return endpoint{last.Host, last.Remote}
}

// CheckRouting considers the proposed bindings as a batch. Already-running
// writers include both their old and future listeners until publication.
// An unrelated pre-existing cycle never blocks a cleanup or a repair.
func (c Catalog) CheckRouting(changes []BindingChange, running map[string]Path) error {
	removed := make(map[string]bool, len(changes))
	var roots []Path
	for _, change := range changes {
		if change.Before != nil {
			removed[change.Before.ID] = true
		}
		if change.After != nil {
			if len(change.After.Hops) == 0 {
				return ErrConflict
			}
			roots = append(roots, *change.After)
		}
	}
	if len(roots) == 0 {
		return nil
	}
	all := func(fn func(Path)) {
		for id, path := range c.Paths {
			if !removed[id] && len(path.Hops) > 0 {
				fn(path)
			}
		}
		for _, path := range running {
			fn(path)
		}
		for _, path := range roots {
			fn(path)
		}
	}
	destinations := make(map[endpoint]*routeNode, len(c.Paths)+len(roots))
	all(func(path Path) {
		key := routeTarget(path)
		if destinations[key] == nil {
			destinations[key] = &routeNode{}
		}
	})
	all(func(path Path) {
		edge := routeEdge{target: destinations[routeTarget(path)]}
		if path.TCP {
			edge.proto |= tcp
		}
		if path.UDP {
			edge.proto |= udp
		}
		link := func(host string, port int) {
			node := destinations[endpoint{host, port}]
			if node != nil && (len(node.to) == 0 || node.to[len(node.to)-1] != edge) {
				node.to = append(node.to, edge)
			}
		}
		link(path.ClientHost, path.ClientPort)
		for i, h := range path.Hops {
			// The previous hop records the exact address used to reach
			// this listener, even when it has no business profile.
			if i > 0 {
				via := path.Hops[i-1]
				link(via.Host, via.Remote)
			}
			link(h.Listen, h.Port)
			for _, addr := range c.Profiles[h.Server].Addresses {
				link(addr.Host, h.Port)
				if len(addr.Mapping) > 0 {
					link(addr.Host, addr.Port(h.Port))
				}
			}
		}
	})
	for _, root := range roots {
		n := destinations[routeTarget(root)]
		if root.TCP && n.cycle(tcp) || root.UDP && n.cycle(udp) {
			return ErrLoop
		}
	}
	return nil
}
