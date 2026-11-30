package config

import "testing"

func TestRouteByTalkgroupSystemScope(t *testing.T) {
	d := &DigitalConfig{Routes: []DigitalRoute{
		{Talkgroup: "1", ChannelID: "a", SystemID: "city"},
		{Talkgroup: "1", ChannelID: "b", SystemID: "county"},
		{Talkgroup: "4", ChannelID: "c"},
	}}
	if r := d.RouteByTalkgroup("TG1", "city"); r == nil || r.ChannelID != "a" {
		t.Fatalf("city TG1: %+v", r)
	}
	if r := d.RouteByTalkgroup("1", "county"); r == nil || r.ChannelID != "b" {
		t.Fatalf("county TG1: %+v", r)
	}
	if r := d.RouteByTalkgroup("1", "unknown"); r != nil {
		t.Fatalf("unknown system should not match scoped routes: %+v", r)
	}
	if r := d.RouteByTalkgroup("4", "city"); r == nil || r.ChannelID != "c" {
		t.Fatalf("unscoped fallback: %+v", r)
	}
	if r := d.RouteByTalkgroup("1", ""); r == nil {
		t.Fatal("empty frame system should match first route")
	}
}