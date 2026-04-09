package navigation

import "testing"

func TestFindShortestRoute_PrefersMinimumDistance(t *testing.T) {
	g := NewGraph()
	for _, id := range []string{"a", "b", "c"} {
		AddNode(g, &Node{ID: id, Lat: 37.0, Lng: 127.0})
	}
	AddEdge(g, &Edge{ID: "ab", FromID: "a", ToID: "b", Distance: 100, Features: EdgeFeatures{}})
	AddEdge(g, &Edge{ID: "bc", FromID: "b", ToID: "c", Distance: 100, Features: EdgeFeatures{}})
	AddEdge(g, &Edge{ID: "ac", FromID: "a", ToID: "c", Distance: 150, Features: EdgeFeatures{HasStair: true}})

	res, err := FindShortestRoute(g, "a", "c")
	if err != nil {
		t.Fatal(err)
	}
	if res.TotalDistance != 150 {
		t.Fatalf("shortest distance: want 150 got %v", res.TotalDistance)
	}
	if len(res.Path) != 2 {
		t.Fatalf("path length: want 2 got %d nodes=%v", len(res.Path), nodeIDs(res.Path))
	}
}

func TestFindRoute_StairAvoidancePrefersDetour(t *testing.T) {
	g := NewGraph()
	for _, id := range []string{"a", "b", "c"} {
		AddNode(g, &Node{ID: id, Lat: 37.0, Lng: 127.0})
	}
	AddEdge(g, &Edge{ID: "ab", FromID: "a", ToID: "b", Distance: 100, Features: EdgeFeatures{}})
	AddEdge(g, &Edge{ID: "bc", FromID: "b", ToID: "c", Distance: 100, Features: EdgeFeatures{}})
	AddEdge(g, &Edge{ID: "ac", FromID: "a", ToID: "c", Distance: 150, Features: EdgeFeatures{HasStair: true}})

	res, err := FindRoute(g, "a", "c", UserWeights{StairAvoidance: 3})
	if err != nil {
		t.Fatal(err)
	}
	if res.TotalDistance != 200 {
		t.Fatalf("physical distance: want 200 (no stairs) got %v", res.TotalDistance)
	}
	if len(res.Path) != 3 {
		t.Fatalf("path: want a,b,c (%d nodes) got %v", len(res.Path), nodeIDs(res.Path))
	}
}

func TestFindShortestRoute_Unreachable(t *testing.T) {
	g := NewGraph()
	AddNode(g, &Node{ID: "a", Lat: 0, Lng: 0})
	AddNode(g, &Node{ID: "b", Lat: 0, Lng: 0})
	_, err := FindShortestRoute(g, "a", "b")
	if err == nil {
		t.Fatal("expected error for disconnected graph")
	}
}

func nodeIDs(nodes []*Node) []string {
	out := make([]string, len(nodes))
	for i, n := range nodes {
		out[i] = n.ID
	}
	return out
}
