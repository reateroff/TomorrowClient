package xray

import (
	"slices"
	"testing"

	"TomorrowClient/internal/model"
)

func TestRouteMatchRussiaGeoTags(t *testing.T) {
	tests := []struct {
		kind   string
		input  string
		field  string
		output string
	}{
		{"geosite", "ru", "domain", "geosite:category-ru"},
		{"geosite", "GeoSite:RU", "domain", "geosite:category-ru"},
		{"geosite", "category-ru", "domain", "geosite:category-ru"},
		{"geosite", "ru@mobile", "domain", "geosite:category-ru@mobile"},
		{"geoip", "ru", "ip", "geoip:ru"},
	}
	for _, tt := range tests {
		t.Run(tt.kind+"/"+tt.input, func(t *testing.T) {
			field, values := routeMatch(model.RouteNode{Type: tt.kind, Values: []string{tt.input}})
			if field != tt.field || !slices.Equal(values, []string{tt.output}) {
				t.Fatalf("got %s %v, want %s [%s]", field, values, tt.field, tt.output)
			}
		})
	}
}
